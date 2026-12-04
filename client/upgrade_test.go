package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/payam-foundation/dotvpn-wire/discovery"
	"github.com/payam-foundation/dotvpn-wire/transport"
)

func TestUpgradeGate(t *testing.T) {
	pol := &discovery.ClientPolicy{Min: "1.2.0", Latest: "1.4.0", URLs: map[string]string{"": "https://x.test/dl", "android": "https://x.test/apk"}}
	cases := []struct {
		version string
		want    discovery.Verdict
	}{
		{"1.1.9", discovery.UpdateRequired},
		{"1.3.0", discovery.UpdateAvailable},
		{"1.4.0", discovery.OK},
		{"dev", discovery.OK},
	}
	for _, c := range cases {
		e := NewEngine(EngineConfig{Platform: "android", Version: c.version, Endpoints: []transport.Endpoint{{Kind: transport.KindH2, Addr: "127.0.0.1:1"}}})
		e.SetPolicy(pol)
		u := e.Upgrade()
		if u.Verdict != c.want {
			t.Fatalf("%s: verdict %v, want %v", c.version, u.Verdict, c.want)
		}
		err := e.Connect(context.Background())
		if c.want == discovery.UpdateRequired {
			var ue *UpgradeRequiredError
			if !errors.Is(err, ErrUpgradeRequired) || !errors.As(err, &ue) || ue.URL != "https://x.test/apk" {
				t.Fatalf("connect err = %v", err)
			}
		} else if errors.Is(err, ErrUpgradeRequired) {
			t.Fatalf("%s must not be gated", c.version)
		}
	}
}

func TestKeepStopsOnUpgradeRequired(t *testing.T) {
	e := NewEngine(EngineConfig{Version: "0.1.0", Endpoints: []transport.Endpoint{{Kind: transport.KindH2, Addr: "127.0.0.1:1"}}})
	e.SetPolicy(&discovery.ClientPolicy{Min: "1.0.0"})
	fails := 0
	done := make(chan struct{})
	go func() {
		e.Keep(context.Background(), Hooks{OnFail: func(err error, _ time.Duration) {
			if errors.Is(err, ErrUpgradeRequired) {
				fails++
			}
		}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Keep kept retrying")
	}
	if fails != 1 {
		t.Fatalf("fails = %d", fails)
	}
}
