// SPDX-License-Identifier: AGPL-3.0-only

package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/payam-foundation/dotvpn-client/internal/app"
	"github.com/payam-foundation/dotvpn-client/internal/config"
	"github.com/payam-foundation/dotvpn-client/internal/netcheck"
	"github.com/payam-foundation/dotvpn-client/internal/report"
	"github.com/payam-foundation/dotvpn-client/internal/reportqueue"
	inttun "github.com/payam-foundation/dotvpn-client/internal/tun"
	"github.com/payam-foundation/dotvpn-wire/transport"
)

var (
	dataDirMu    sync.Mutex
	mobileDataDir string
)

func rememberDataDir(d string) {
	d = strings.TrimSpace(d)
	if d == "" {
		return
	}
	dataDirMu.Lock()
	mobileDataDir = d
	dataDirMu.Unlock()
}

func currentDataDir() string {
	dataDirMu.Lock()
	defer dataDirMu.Unlock()
	return mobileDataDir
}

// NetcheckPreflightJSON returns {"ok":true} or {"ok":false,"error":"..."}.
// tunnelUp / capturePath are informational; the shell disconnects before Run.
func NetcheckPreflightJSON(configured, tunnelUp, capturePath bool) string {
	err := netcheck.Preflight(netcheck.PathState{Configured: configured})
	out := map[string]any{"ok": err == nil, "tunnelUp": tunnelUp, "capturePath": capturePath}
	if err != nil {
		out["error"] = err.Error()
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// NetcheckStepListener receives progress lines as JSON objects.
type NetcheckStepListener interface {
	OnStep(json string)
}

// RunNetcheck runs the ISP-path suite, seals a netcheck report, enqueues it,
// and returns Report JSON (same shape as BuildReport). The Android shell must
// disconnect the tunnel first.
func RunNetcheck(cfgYAML, dataDir string, note string, steps NetcheckStepListener) (*Report, error) {
	rememberDataDir(dataDir)
	c, err := config.Parse([]byte(cfgYAML))
	if err != nil {
		return nil, err
	}
	_ = c.Migrate()
	path := netcheck.PathState{
		Configured: c.Account != "" && len(c.Control) > 0,
	}
	if err := netcheck.Preflight(path); err != nil {
		return nil, err
	}
	if tunnelActive() {
		return nil, errors.New("netcheck: disconnect DotVPN first")
	}

	// Plain dialer: VPN is off, so no Protector is required.
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	hc := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext: dialer.DialContext, Proxy: nil, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 8 * time.Second,
			DisableKeepAlives: true,
		},
	}

	base, key, _ := controlCreds(c)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var onStep func(netcheck.StepUpdate)
	if steps != nil {
		onStep = func(u netcheck.StepUpdate) {
			b, _ := json.Marshal(u)
			steps.OnStep(string(b))
		}
	}

	res, err := netcheck.Run(ctx, netcheck.Opts{
		AppVersion: appVersion, Platform: "android",
		ControlURL: base, AccountKey: key, DeviceID: c.DeviceID,
		DialContext: dialer.DialContext, HTTPClient: hc,
		CarrierProbe: func(ctx context.Context) ([]netcheck.CarrierResult, error) {
			return probeCarriers(ctx, c, dataDir)
		},
		OnStep: onStep, Path: path,
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return nil, err
	}
	ncJSON, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}

	if onStep != nil {
		onStep(netcheck.StepUpdate{Name: netcheck.StepFinish, Status: "running"})
	}
	mobileRing.SetVersion(appVersion)
	mobileRing.SetState(coarseState(Status()))
	built, err := report.Build(report.Options{
		Kind: report.KindNetcheck, NetcheckJSON: string(ncJSON),
		Note: note, Events: mobileRing.Snapshot(),
		Meta: map[string]string{"source": "netcheck"},
	})
	if err != nil {
		return nil, err
	}
	queued := true
	if err := enqueueReport(dataDir, built); err != nil {
		slog.Default().Warn("netcheck queue", "err", err)
		queued = false
	}
	// Short attempt only: control may be unreachable on the ISP path with VPN off.
	uploaded := false
	if queued {
		_, _ = flushQueueTimeout(dataDir, c, 10*time.Second)
		if q, err := reportqueue.Open(dataDir); err == nil {
			uploaded = !q.Has(built.ID)
		}
	}
	if onStep != nil {
		// Finish is ok when sealed+queued; upload is best-effort on ISP path.
		status := "ok"
		if !queued {
			status = "fail"
		}
		onStep(netcheck.StepUpdate{Name: netcheck.StepFinish, Status: status})
	}
	return &Report{
		ID: built.ID, Address: report.Address, Blob: built.Blob, Armor: built.Armor,
		Preview: built.Preview, Uploaded: uploaded,
	}, nil
}

// FlushReportQueue uploads queued sealed reports. Safe to call often.
func FlushReportQueue(cfgYAML, dataDir string) (int, error) {
	rememberDataDir(dataDir)
	c, err := config.Parse([]byte(cfgYAML))
	if err != nil {
		return 0, err
	}
	return flushQueue(dataDir, c)
}

func tunnelActive() bool {
	s := Status()
	return s == "connecting" || strings.HasPrefix(s, "connected")
}

func enqueueReport(dataDir string, r report.Result) error {
	if len(r.Blob) == 0 {
		return nil
	}
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("reportqueue: empty dataDir")
	}
	q, err := reportqueue.Open(dataDir)
	if err != nil {
		return err
	}
	kind := r.Kind
	if kind == "" {
		kind = report.KindReport
	}
	return q.Enqueue(r.ID, kind, r.Blob)
}

func flushQueue(dataDir string, c *config.Config) (int, error) {
	return flushQueueTimeout(dataDir, c, 60*time.Second)
}

func flushQueueTimeout(dataDir string, c *config.Config, d time.Duration) (int, error) {
	if dataDir == "" || c == nil {
		return 0, nil
	}
	if d <= 0 {
		d = 60 * time.Second
	}
	base, key, err := controlCreds(c)
	if err != nil {
		return 0, nil
	}
	q, err := reportqueue.Open(dataDir)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	httpTO := d
	if httpTO > 12*time.Second {
		httpTO = 12 * time.Second
	}
	return q.Flush(ctx, reportqueue.UploadPOST{
		BaseURL: base, AccountKey: key, DeviceID: c.DeviceID,
		Client: &http.Client{Timeout: httpTO},
	})
}

func probeCarriers(ctx context.Context, c *config.Config, dataDir string) ([]netcheck.CarrierResult, error) {
	dns := ensureDNSPort(c.Tun.DNS)
	bypass := inttun.NewProtectedBypass(dns, func(int) bool { return true })
	opts := transport.Options{Control: bypass.Control, Resolver: bypass.Resolver(), DNS: dns}
	if !c.Tun.DoH {
		opts.DoH = []transport.DoHServer{}
	}
	ctl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		DialContext: bypass.DialContext, Proxy: nil, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 10 * time.Second,
	}}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	eng, err := app.NewEngine(ctx, app.Params{Config: c, Dir: dataDir, Opts: opts, HTTP: ctl, Platform: "android", Version: appVersion, Log: log})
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
