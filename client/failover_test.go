// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/payam-foundation/dotvpn-wire/transport"
	wireprobe "github.com/payam-foundation/dotvpn-wire/transport/probe"
)

// fullSession authenticates but refuses every stream, as a node at capacity does.
type fullSession struct{ httpSession }

func (fullSession) OpenStream(context.Context, string) (net.Conn, error) {
	return nil, transport.ErrFull
}

type busySession struct{ httpSession }

func (busySession) OpenStream(context.Context, string) (net.Conn, error) {
	return nil, transport.ErrBusy
}

// A full node must fail the data-plane probe; a per-user cap must not.
func TestVerifyDataPlaneFullVersusBusy(t *testing.T) {
	if _, err := wireprobe.VerifyDataPlane(context.Background(), fullSession{}, DefaultProbeTarget); err == nil {
		t.Fatal("ErrFull passed the probe")
	}
	if _, err := wireprobe.VerifyDataPlane(context.Background(), busySession{}, DefaultProbeTarget); err != nil {
		t.Fatalf("ErrBusy failed the probe: %v", err)
	}
}

// The first server answers "full": the race moves on to the second, and the
// first is cooled for at least a minute and reported as full.
func TestFullServerIsSkippedAndCooled(t *testing.T) {
	d := dialerFunc(func(_ context.Context, ep transport.Endpoint) (transport.Session, error) {
		if ep.Addr == "a:443" {
			return fullSession{}, nil
		}
		return httpSession{"204 No Content"}, nil
	})
	eps := []transport.Endpoint{{Kind: transport.KindH2, Addr: "a:443"}, {Kind: transport.KindH2, Addr: "b:443"}}
	e := NewEngine(EngineConfig{
		Endpoints: eps, Dialers: map[transport.Kind]transport.Dialer{transport.KindH2: d},
		Token: func() string { return "t" }, Stagger: time.Millisecond, ProbeTarget: DefaultProbeTarget,
	})
	defer func() { _ = e.Close() }()
	c, err := e.DialContext(context.Background(), "tcp", "x:1")
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	if got := e.Status(); got != eps[1].Label() {
		t.Fatalf("status = %q, want the second server", got)
	}
	for _, h := range e.Health() {
		if h.Endpoint.Addr != "a:443" {
			continue
		}
		if !h.Full {
			t.Error("full server not marked Full")
		}
		if time.Until(h.Cooldown) < fullCooldown-time.Second {
			t.Errorf("cooldown = %v, want at least %v", time.Until(h.Cooldown), fullCooldown)
		}
	}
}

// Fresh endpoints rank by latency discounted by control weight, so a nearly
// full but fast node does not beat a slightly slower idle one.
func TestOrderRanksByWeight(t *testing.T) {
	mk := func(addr, w string) transport.Endpoint {
		return transport.Endpoint{Kind: transport.KindH2, Addr: addr, Params: map[string]string{transport.ParamWeight: w}}
	}
	busy, idle := mk("busy:443", "10"), mk("idle:443", "100")
	e := NewEngine(EngineConfig{
		Endpoints: []transport.Endpoint{busy, idle},
		Dialers:   map[transport.Kind]transport.Dialer{transport.KindH2: dialerFunc(nil)},
	})
	defer func() { _ = e.Close() }()
	now := time.Now()
	e.health[key(busy)] = epHealth{latency: 50 * time.Millisecond, at: now}
	e.health[key(idle)] = epHealth{latency: 200 * time.Millisecond, at: now}
	if got := e.order([]transport.Endpoint{busy, idle}, true); got[0].Addr != "idle:443" {
		t.Fatalf("order = %v, want idle first", got)
	}
	e.health[key(busy)] = epHealth{latency: 50 * time.Millisecond, at: now}
	e.health[key(idle)] = epHealth{latency: 60 * time.Millisecond, at: now}
	if got := e.order([]transport.Endpoint{busy, idle}, true); got[0].Addr != "idle:443" {
		t.Fatalf("order = %v, weight must beat a small latency edge", got)
	}
}

// A list that no longer carries the remembered endpoint (control closed it)
// drops its sticky first place.
func TestSetEndpointsClearsClosedPreference(t *testing.T) {
	a, b := transport.Endpoint{Kind: transport.KindH2, Addr: "a:443"}, transport.Endpoint{Kind: transport.KindH2, Addr: "b:443"}
	st := &MemStore{}
	_ = st.Save(State{Key: key(a), At: time.Now()})
	e := NewEngine(EngineConfig{Endpoints: []transport.Endpoint{a, b}, Store: st})
	defer func() { _ = e.Close() }()
	e.SetEndpoints([]transport.Endpoint{a, b})
	if e.prefer != key(a) {
		t.Fatal("preference lost while still listed")
	}
	e.SetEndpoints([]transport.Endpoint{b})
	if e.prefer != "" || e.fast {
		t.Fatalf("prefer = %q fast = %v, want cleared", e.prefer, e.fast)
	}
}

// Keep re-fetches the list before reconnecting after a dropped session.
func TestKeepRefreshesAfterDrop(t *testing.T) {
	refreshed := make(chan struct{}, 4)
	sess := &fakeSession{alive: true}
	d := dialerFunc(func(context.Context, transport.Endpoint) (transport.Session, error) {
		s := *sess
		sess = &fakeSession{alive: true}
		return &s, nil
	})
	e := NewEngine(EngineConfig{
		Endpoints: []transport.Endpoint{{Kind: transport.KindH2, Addr: "a:443"}},
		Dialers:   map[transport.Kind]transport.Dialer{transport.KindH2: d},
		Token:     func() string { return "t" },
		Refresh:   func(context.Context) { refreshed <- struct{}{} },
	})
	defer func() { _ = e.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	up := make(chan struct{}, 4)
	go e.Keep(ctx, Hooks{OnUp: func(Info) { up <- struct{}{} }})
	<-up
	select {
	case <-refreshed:
		t.Fatal("refreshed before any drop")
	default:
	}
	e.mu.Lock()
	_ = e.sess.Close()
	e.mu.Unlock()
	e.notify()
	select {
	case <-refreshed:
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh after the session dropped")
	}
}
