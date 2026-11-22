// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/payam-foundation/dotvpn-wire/transport"
)

func TestRacePolicyDefaults(t *testing.T) {
	p := RacePolicy{}.withDefaults(0)
	if p.DirectStagger != 300*time.Millisecond || p.DirectBudget != 2500*time.Millisecond || p.RelayStagger != 750*time.Millisecond || p.RelayConc != 2 {
		t.Fatalf("defaults = %+v", p)
	}
	if got := (RacePolicy{DirectStagger: time.Second}).withDefaults(5 * time.Millisecond).DirectStagger; got != 5*time.Millisecond {
		t.Fatalf("Stagger must override DirectStagger, got %v", got)
	}
}

// A slow first rung does not hold up the race: the second starts after the
// stagger and wins, and the slow loser is cancelled.
func TestRaceHonoursStagger(t *testing.T) {
	var cancelled atomic.Bool
	d := dialerFunc(func(ctx context.Context, ep transport.Endpoint) (transport.Session, error) {
		if ep.Addr == "slow:443" {
			select {
			case <-ctx.Done():
				cancelled.Store(true)
				return nil, ctx.Err()
			case <-time.After(5 * time.Second):
				return nil, errors.New("too slow")
			}
		}
		return &fakeSession{alive: true}, nil
	})
	e := NewEngine(EngineConfig{
		Endpoints: []transport.Endpoint{{Kind: transport.KindH2, Addr: "slow:443"}, {Kind: transport.KindH2, Addr: "fast:443"}},
		Dialers:   map[transport.Kind]transport.Dialer{transport.KindH2: d},
		Token:     func() string { return "t" },
		Race:      RacePolicy{DirectStagger: 20 * time.Millisecond},
	})
	defer e.Close()
	start := time.Now()
	c, err := e.DialContext(context.Background(), "tcp", "x:1")
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	if el := time.Since(start); el > time.Second {
		t.Fatalf("race took %v", el)
	}
	if !strings.HasSuffix(e.Status(), "fast:443") {
		t.Fatalf("status = %q", e.Status())
	}
	time.Sleep(50 * time.Millisecond)
	if !cancelled.Load() {
		t.Fatal("loser was not cancelled")
	}
}

// The endpoint that won on a network is tried alone first when that network
// returns, instead of re-racing the ladder.
func TestWinnerMemoryPerNetwork(t *testing.T) {
	var seen []string
	d := dialerFunc(func(_ context.Context, ep transport.Endpoint) (transport.Session, error) {
		seen = append(seen, ep.Addr)
		return &fakeSession{alive: true}, nil
	})
	eps := []transport.Endpoint{{Kind: transport.KindH2, Addr: "a:443"}, {Kind: transport.KindH2, Addr: "b:443"}}
	e := NewEngine(EngineConfig{
		Endpoints: eps, Dialers: map[transport.Kind]transport.Dialer{transport.KindH2: d},
		Token: func() string { return "t" }, Race: RacePolicy{DirectStagger: time.Hour},
	})
	defer e.Close()
	e.mu.Lock()
	e.netID = "wifi"
	e.winners = map[string]string{"cell": key(eps[1])}
	e.mu.Unlock()
	if _, err := e.DialContext(context.Background(), "tcp", "x:1"); err != nil {
		t.Fatal(err)
	}
	if e.winners["wifi"] != key(eps[0]) {
		t.Fatalf("winners = %v", e.winners)
	}
	seen = nil
	roam := func() {
		e.NetworkChangedTo("cell")
		deadline := time.Now().Add(3 * time.Second)
		for {
			e.mu.Lock()
			ok := e.netID == "cell" && e.sess == nil
			e.mu.Unlock()
			if ok {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("roam not applied")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	roam()
	if _, err := e.DialContext(context.Background(), "tcp", "x:1"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != "b:443" {
		t.Fatalf("first dial on returning network = %v, want only b:443", seen)
	}
}
