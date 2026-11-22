// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/payam-foundation/dotvpn-wire/transport"
	wireprobe "github.com/payam-foundation/dotvpn-wire/transport/probe"
)

// DefaultProbeTarget answers GET /generate_204 on almost every network.
const DefaultProbeTarget = wireprobe.DefaultTarget

// Ranked is one probed candidate and what it cost.
type Ranked struct {
	Endpoint  transport.Endpoint
	Handshake time.Duration // dial to established session
	FirstByte time.Duration // data-plane request to response (0 without a target)
}

// Total is the ranking key.
func (r Ranked) Total() time.Duration { return r.Handshake + r.FirstByte }

// expandCandidates turns an endpoint with Params["ips"] into one endpoint per
// candidate address. The TLS name stays the original server name, so SNI and
// the certificate check are unchanged. Without "ips" it returns ep alone.
func expandCandidates(ep transport.Endpoint) []transport.Endpoint {
	addrs := transport.CandidateAddrs(ep)
	if len(addrs) == 1 && addrs[0] == ep.Addr {
		return []transport.Endpoint{ep}
	}
	out := make([]transport.Endpoint, 0, len(addrs))
	for _, a := range addrs {
		c := ep
		c.Addr, c.Host = a, ep.ServerName()
		c.Params = make(map[string]string, len(ep.Params))
		for k, v := range ep.Params {
			if k != "ips" {
				c.Params[k] = v
			}
		}
		out = append(out, c)
	}
	return out
}

// Probe dials every endpoint, at most conc at a time, verifies the data plane
// against target (skipped when empty) and returns the working ones, fastest
// first. Sessions are closed again; callers dial the winners themselves.
//
// ponytail: a probed session is thrown away and redialled by the race, one
// extra handshake per multi-IP endpoint per connect. Hand the live session
// over if that cost shows up.
func Probe(ctx context.Context, eps []transport.Endpoint, dialers map[transport.Kind]transport.Dialer, tok transport.TokenSource, target string, conc int) []Ranked {
	out, _ := probe(ctx, eps, dialers, tok, target, conc)
	return out
}

// probe is Probe plus the failure of each endpoint that did not make the
// ranking, keyed by key(ep), so callers can tell a full node from a dead one.
func probe(ctx context.Context, eps []transport.Endpoint, dialers map[transport.Kind]transport.Dialer, tok transport.TokenSource, target string, conc int) ([]Ranked, map[string]error) {
	if conc <= 0 {
		conc = 4
	}
	var (
		mu   sync.Mutex
		out  []Ranked
		errs = map[string]error{}
		wg   sync.WaitGroup
		sem  = make(chan struct{}, conc)
	)
	for _, ep := range eps {
		d, ok := dialers[ep.Kind]
		if !ok {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			t0 := time.Now()
			fail := func(err error) {
				mu.Lock()
				errs[key(ep)] = err
				mu.Unlock()
			}
			s, err := d.Dial(pctx, ep, tok)
			if err != nil {
				fail(err)
				return
			}
			defer s.Close()
			r := Ranked{Endpoint: ep, Handshake: time.Since(t0)}
			if target != "" {
				fb, err := wireprobe.VerifyDataPlane(pctx, s, target)
				if err != nil {
					fail(err)
					return
				}
				r.FirstByte = fb
			}
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total() < out[j].Total() })
	return out, errs
}
