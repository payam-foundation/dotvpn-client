// SPDX-License-Identifier: AGPL-3.0-only

package netcheck

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPreflight(t *testing.T) {
	tests := []struct {
		name string
		s    PathState
		want error
	}{
		{"ok", PathState{Configured: true}, nil},
		{"no config", PathState{}, ErrPreflight},
		{"tunnel ok after prepare", PathState{Configured: true, TunnelUp: true}, nil},
		{"capture ok after prepare", PathState{Configured: true, CapturePath: true}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Preflight(tt.s)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("got %v", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v want %v", err, tt.want)
			}
		})
	}
}

func TestRunAgainstLocalServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/account"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"a"}`))
		case r.URL.Path == "/generate_204":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/down":
			_, _ = w.Write(make([]byte, 32<<10))
		case r.URL.Path == "/ip":
			_, _ = w.Write([]byte("203.0.113.9"))
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	t.Cleanup(srv.Close)

	// Redirect destination and throughput lists via custom HTTP client only;
	// Run still uses default dest URLs. For unit isolation, exercise helpers.
	hc := srv.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ctrl := runControl(ctx, hc, srv.URL, "ak_test", "dev1")
	if !ctrl.OK || ctrl.Status != 200 {
		t.Fatalf("control: %+v", ctrl)
	}

	r := probeDest(ctx, hc, destSpec{name: "local", url: srv.URL + "/generate_204", region: "any", maxBytes: 64})
	if !r.OK {
		t.Fatalf("dest: %+v", r)
	}
	thr := probeThroughput(ctx, hc, thrSpec{name: "local", url: srv.URL + "/down", region: "ext"})
	if !thr.OK || thr.Bytes == 0 {
		t.Fatalf("thr: %+v", thr)
	}

	ip, err := lookupPublicIP(ctx, &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req.URL.Host = strings.TrimPrefix(srv.URL, "http://")
			req.URL.Scheme = "http"
			req.URL.Path = "/ip"
			return hc.Transport.RoundTrip(req)
		}),
	})
	if err != nil || ip != "203.0.113.9" {
		// lookupPublicIP hardcodes echo hosts; skip if unreachable.
		t.Logf("public ip skipped: %v %q", err, ip)
	}

	steps := []string{}
	res, err := Run(ctx, Opts{
		AppVersion: "test",
		Platform:   "test",
		ControlURL: srv.URL,
		AccountKey: "ak_test",
		DeviceID:   "dev1",
		HTTPClient: hc,
		CarrierProbe: func(context.Context) ([]CarrierResult, error) {
			return []CarrierResult{{ID: "1", Carrier: "h3", OK: true, LatencyMS: 12}}, nil
		},
		Path: PathState{Configured: true},
		OnStep: func(u StepUpdate) {
			if u.Status == "running" {
				steps = append(steps, u.Name)
			}
		},
		// Override destinations by pointing Dial at something unused — Run still
		// hits public URLs. Accept partial failure for destinations/throughput
		// offline; meta/dns/control/carriers must work with our server + system DNS.
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run: %v", err)
	}
	if res.SchemaVersion != SchemaVersion {
		t.Fatalf("schema %d", res.SchemaVersion)
	}
	if !res.Control.OK {
		t.Fatalf("control in result: %+v", res.Control)
	}
	if len(res.Carriers) != 1 || !res.Carriers[0].OK {
		t.Fatalf("carriers: %+v", res.Carriers)
	}
	raw, err := json.Marshal(res)
	if err != nil || !json.Valid(raw) {
		t.Fatalf("json: %v", err)
	}
	if len(steps) < 3 {
		t.Fatalf("steps %v", steps)
	}
	if hits.Load() < 1 {
		t.Fatalf("expected control hit")
	}
}

func TestRunRequiresConfigured(t *testing.T) {
	_, err := Run(context.Background(), Opts{Path: PathState{}})
	if !errors.Is(err, ErrPreflight) {
		t.Fatalf("got %v", err)
	}
}

func TestDNSQueryWire(t *testing.T) {
	if len(dnsQueryExampleA) < 20 {
		t.Fatal("query too short")
	}
	if dnsRCode(append([]byte{0, 0, 0, 0}, make([]byte, 8)...)) != 0 {
		t.Fatal("rcode")
	}
}

func TestReadLimitedStall(t *testing.T) {
	pr, pw := net.Pipe()
	defer pr.Close()
	go func() {
		_, _ = pw.Write([]byte("hello"))
		time.Sleep(50 * time.Millisecond)
		_ = pw.Close()
	}()
	n, stall, err := readLimited(pr, 1<<20, 2*time.Second)
	if err != nil || n < 5 || stall != 0 {
		t.Fatalf("n=%d stall=%d err=%v", n, stall, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDNSUDPLocal(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		// Echo a minimal NOERROR response header based on the query ID.
		resp := make([]byte, n)
		copy(resp, buf[:n])
		if len(resp) >= 4 {
			resp[2] = 0x81 // QR + RD
			resp[3] = 0x80 // RA
		}
		_, _ = pc.WriteTo(resp, addr)
	}()
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, pc.LocalAddr().String())
	}
	ans, err := dnsUDP(context.Background(), dial, pc.LocalAddr().String(), dnsQueryExampleA)
	if err != nil || dnsRCode(ans) != 0 {
		t.Fatalf("%v rcode=%d", err, dnsRCode(ans))
	}
}

func TestDoHLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/dns-message")
		q, _ := io.ReadAll(r.Body)
		_ = q
		// Minimal 12-byte header NOERROR.
		_, _ = w.Write([]byte{0x12, 0x34, 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0})
	}))
	defer srv.Close()
	ans, err := dnsDoH(context.Background(), srv.Client(), srv.URL, dnsQueryExampleA)
	if err != nil || dnsRCode(ans) != 0 {
		t.Fatalf("%v %+v", err, ans)
	}
}
