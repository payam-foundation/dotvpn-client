// SPDX-License-Identifier: AGPL-3.0-only

package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/payam-foundation/dotvpn-client/internal/app"
	"github.com/payam-foundation/dotvpn-client/internal/config"
	"github.com/payam-foundation/dotvpn-client/internal/ipc"
	"github.com/payam-foundation/dotvpn-client/internal/netcheck"
	"github.com/payam-foundation/dotvpn-client/internal/report"
	"github.com/payam-foundation/dotvpn-client/internal/reportqueue"
	"github.com/payam-foundation/dotvpn-wire/transport"
)

func (h *Helper) dataDir() string {
	return filepath.Dir(h.path)
}

// netcheckReady is true when control upload credentials exist (account + URL).
func (h *Helper) netcheckReady() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, err := h.load()
	return err == nil && c.Account != "" && len(c.Control) > 0
}

// NetcheckPreflight reports whether a network test can start (account + control).
// Tunnel / kill switch are cleared automatically in RunNetcheck.
func (h *Helper) NetcheckPreflight() ipc.NetcheckPreflightResult {
	st := h.sess.Snapshot()
	tunnelUp := st.State == ipc.StateConnected || st.State == ipc.StateConnecting || st.State == ipc.StateSwitching
	capture := st.Running && st.KillSwitch
	configured := h.netcheckReady()
	err := netcheck.Preflight(netcheck.PathState{Configured: configured})
	r := ipc.NetcheckPreflightResult{
		OK: err == nil, TunnelUp: tunnelUp, CapturePath: capture, Configured: configured,
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

// RunNetcheck disconnects and clears the kill switch if needed, runs the
// product probe on the ISP path, then restores kill-switch preference.
func (h *Helper) RunNetcheck(p ipc.RunNetcheckParams) (ipc.ReportResult, error) {
	pre := h.NetcheckPreflight()
	if !pre.OK {
		return ipc.ReportResult{}, ipc.Coded(ipc.CodeBusy, errors.New(pre.Error))
	}
	restore, err := h.prepareNetcheckPath()
	if err != nil {
		return ipc.ReportResult{}, err
	}
	defer restore()

	h.mu.Lock()
	c, err := h.load()
	h.mu.Unlock()
	if err != nil {
		return ipc.ReportResult{}, err
	}

	dialer := &net.Dialer{Timeout: 8 * time.Second}
	hc := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext: dialer.DialContext, Proxy: nil, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 8 * time.Second,
			DisableKeepAlives: true,
		},
	}
	base, key := "", ""
	if len(c.Control) > 0 {
		base, key = c.Control[0].URL, c.Account
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	path := netcheck.PathState{Configured: true, TunnelUp: false, CapturePath: false}
	res, err := netcheck.Run(ctx, netcheck.Opts{
		AppVersion: AppVersion, Platform: "desktop",
		ControlURL: base, AccountKey: key, DeviceID: c.DeviceID,
		DialContext: dialer.DialContext, HTTPClient: hc,
		CarrierProbe: func(ctx context.Context) ([]netcheck.CarrierResult, error) {
			return h.probeCarriers(ctx, c)
		},
		Path: path,
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return ipc.ReportResult{}, err
	}
	ncJSON, err := json.Marshal(res)
	if err != nil {
		return ipc.ReportResult{}, err
	}
	h.ring.SetState(string(h.sess.Snapshot().State))
	built, err := report.Build(report.Options{
		Kind: report.KindNetcheck, NetcheckJSON: string(ncJSON),
		Note: p.Note, Events: h.ring.Snapshot(),
		Meta: map[string]string{"source": "netcheck"},
	})
	if err != nil {
		return ipc.ReportResult{}, err
	}
	queued := h.enqueue(built) == nil
	// Short attempt: with the tunnel down, control may be unreachable.
	uploaded := false
	if queued {
		_, _ = h.flushReportsTimeout(10 * time.Second)
		if q, err := reportqueue.Open(h.dataDir()); err == nil {
			uploaded = !q.Has(built.ID)
		}
	}
	return ipc.ReportResult{
		ID: built.ID, Kind: built.Kind, Blob: built.Blob, Preview: built.Preview,
		Queued: queued, Uploaded: uploaded,
	}, nil
}

// prepareNetcheckPath disconnects the tunnel and turns off the kill switch so
// probes use the ISP path. restore puts the kill-switch preference back.
func (h *Helper) prepareNetcheckPath() (restore func(), err error) {
	prev := h.Settings()
	restoreKS := prev.KillSwitch
	restore = func() {
		if !restoreKS {
			return
		}
		cur := h.Settings()
		if cur.KillSwitch {
			return
		}
		cur.KillSwitch = true
		if err := h.SetSettings(cur); err != nil {
			h.log.Warn("netcheck restore kill switch", "err", err)
		}
	}

	st := h.sess.Snapshot()
	if st.State == ipc.StateConnected || st.State == ipc.StateConnecting || st.State == ipc.StateSwitching {
		h.Disconnect()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			s := h.sess.Snapshot()
			if s.State == ipc.StateOff || s.State == ipc.StateFailed {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	st = h.sess.Snapshot()
	if st.State == ipc.StateConnected || st.State == ipc.StateConnecting || st.State == ipc.StateSwitching {
		return restore, ipc.Coded(ipc.CodeBusy, errors.New("netcheck: still connected; disconnect first"))
	}

	if prev.KillSwitch {
		off := prev
		off.KillSwitch = false
		if err := h.SetSettings(off); err != nil {
			return restore, err
		}
		if err := h.Unblock(); err != nil {
			return restore, fmt.Errorf("netcheck: clear kill switch: %w", err)
		}
	}
	return restore, nil
}

// FlushReports uploads the local report queue.
func (h *Helper) FlushReports() (int, error) {
	return h.flushReports()
}

func (h *Helper) enqueue(r report.Result) error {
	q, err := reportqueue.Open(h.dataDir())
	if err != nil {
		return err
	}
	kind := r.Kind
	if kind == "" {
		kind = report.KindReport
	}
	return q.Enqueue(r.ID, kind, r.Blob)
}

func (h *Helper) flushReports() (int, error) {
	return h.flushReportsTimeout(60 * time.Second)
}

func (h *Helper) flushReportsTimeout(d time.Duration) (int, error) {
	h.mu.Lock()
	c, err := h.load()
	h.mu.Unlock()
	if err != nil || c.Account == "" || len(c.Control) == 0 {
		return 0, nil
	}
	if d <= 0 {
		d = 60 * time.Second
	}
	q, err := reportqueue.Open(h.dataDir())
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	httpTO := d
	if httpTO > 12*time.Second {
		httpTO = 12 * time.Second
	}
	n, err := q.Flush(ctx, reportqueue.UploadPOST{
		BaseURL: c.Control[0].URL, AccountKey: c.Account, DeviceID: c.DeviceID,
		Client: &http.Client{Timeout: httpTO},
	})
	if err != nil {
		h.log.Debug("report flush", "sent", n, "err", err)
	}
	return n, err
}

func (h *Helper) probeCarriers(ctx context.Context, c *config.Config) ([]netcheck.CarrierResult, error) {
	opts := transport.Options{}
	ctl := &http.Client{Timeout: 15 * time.Second}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	eng, err := app.NewEngine(ctx, app.Params{
		Config: c, Dir: h.dataDir(), Opts: opts, HTTP: ctl,
		Platform: "desktop", Version: AppVersion, Log: log,
	})
	if err != nil {
		return nil, err
	}
	defer eng.Close()
	eng.ProbeAll(ctx)
	hs := eng.Health()
	out := make([]netcheck.CarrierResult, 0, len(hs))
	for _, x := range hs {
		out = append(out, netcheck.CarrierFromProbe(
			x.ID, x.Endpoint.Name, string(x.Endpoint.Kind), x.Endpoint.Params["cc"],
			int(x.Latency.Milliseconds()), x.Err, x.Full,
		))
	}
	return out, nil
}
