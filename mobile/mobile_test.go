// SPDX-License-Identifier: AGPL-3.0-only

package mobile

import (
	"encoding/json"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/payam-foundation/dotvpn-client/client"
	"github.com/payam-foundation/dotvpn-client/internal/config"
	"github.com/payam-foundation/dotvpn-wire/discovery"
	"github.com/payam-foundation/dotvpn-wire/invite"
	"github.com/payam-foundation/dotvpn-wire/transport"
)

type fakeProtector struct{ n atomic.Int32 }

func (f *fakeProtector) Protect(int) bool { f.n.Add(1); return true }

func TestImportInvite(t *testing.T) {
	uri := invite.Invite{
		Endpoints:  []transport.Endpoint{{Kind: transport.KindH2, Addr: "127.0.0.1:1", Host: "x.example"}},
		TrustedKey: []string{"k"}, Token: "tok",
	}.Encode()
	y, err := ImportInvite(uri)
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Tun.TunnelOn() || c.Token != "tok" || len(c.Endpoints) != 1 {
		t.Fatalf("config = %+v", c)
	}
	if l, err := Endpoints(y); err != nil || strings.TrimSpace(l) == "" {
		t.Errorf("Endpoints = %q, %v", l, err)
	}
	for _, bad := range []string{"", "dv://!!", "https://x"} {
		if _, err := ImportInvite(bad); err == nil {
			t.Errorf("ImportInvite(%q) accepted", bad)
		}
	}
}

// Start dials the carrier through the Protector, reports progress in Status,
// refuses a second Start and tears down on Stop.
func TestStartStop(t *testing.T) {
	y, err := ImportInvite(invite.Invite{
		Endpoints:  []transport.Endpoint{{Kind: transport.KindH2, Addr: "127.0.0.1:1", Host: "x.example"}},
		TrustedKey: []string{"k"}, Token: "tok",
	}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	c.StateFile, c.ProbeTarget = "off", "off"
	b, _ := config.Marshal(c)
	y = string(b)
	dev, _, err := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr("198.18.0.1")}, nil, 1380)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProtector{}
	if err := attach(dev); err == nil {
		t.Error("attach before start accepted")
	}
	if err := start(y, t.TempDir(), p); err != nil {
		t.Fatal(err)
	}
	if s := Status(); s != "connecting" {
		t.Errorf("status = %q", s)
	}
	if err := start(y, t.TempDir(), p); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second start: %v", err)
	}
	if err := attach(dev); err != nil {
		t.Fatal(err)
	}
	if err := attach(dev); err == nil {
		t.Error("second attach accepted")
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.n.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if p.n.Load() == 0 {
		t.Error("engine socket never went through Protect")
	}
	Stop()
	Stop() // idempotent
	if s := Status(); s != "off" {
		t.Errorf("status after stop = %q", s)
	}
}

func TestStartRejects(t *testing.T) {
	if err := Attach(3); err == nil {
		t.Error("device outside Android accepted")
	}
	if err := start("tun: [", t.TempDir(), &fakeProtector{}); err == nil {
		t.Error("bad config accepted")
	}
	if err := start("", t.TempDir(), nil); err == nil {
		t.Error("nil protector accepted")
	}
}

func TestProbeHealthCarriesCountry(t *testing.T) {
	raw, err := marshalProbeHealth([]client.Health{{
		ID: "a", Endpoint: transport.Endpoint{Kind: transport.KindH2, Name: "Berlin", Params: map[string]string{"cc": "DE"}},
	}})
	if err != nil || !strings.Contains(raw, `"country":"DE"`) {
		t.Fatalf("probe json = %s, %v", raw, err)
	}
}

func TestBuildReport(t *testing.T) {
	dir := t.TempDir()
	r, err := BuildReport(`{"sdk":"34"}`, 30, "note", false, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ID) != 8 || len(r.Blob) == 0 || r.Armor == "" || r.Address != "report@dotvpn.org" {
		t.Fatalf("bad report: %+v", r)
	}
	p, err := BuildReport("not json", 0, "", true, dir)
	if err != nil || len(p.Blob) != 0 || p.Preview == "" {
		t.Fatalf("preview: %+v %v", p, err)
	}
}

func TestUpdateReportsRememberedVerdict(t *testing.T) {
	mu.Lock()
	lastUpgrade = client.Upgrade{Verdict: discovery.UpdateRequired, Latest: "2.0.0", URL: "https://x.test/apk"}
	mu.Unlock()
	t.Cleanup(func() { mu.Lock(); lastUpgrade = client.Upgrade{}; mu.Unlock() })
	var got struct {
		Required, Available bool
		URL, Latest         string
	}
	if err := json.Unmarshal([]byte(Update()), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Required || got.Available || got.URL != "https://x.test/apk" || got.Latest != "2.0.0" {
		t.Fatalf("Update = %+v", got)
	}
}
