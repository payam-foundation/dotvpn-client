// SPDX-License-Identifier: AGPL-3.0-only

package netcheck

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

var ipEchoURLs = []string{
	"https://checkip.amazonaws.com",
	"https://ifconfig.me/ip",
}

func lookupPublicIP(ctx context.Context, hc *http.Client) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var last error
	for _, u := range ipEchoURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			last = err
			continue
		}
		resp, err := hc.Do(req)
		if err != nil {
			last = err
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		_ = resp.Body.Close()
		if err != nil {
			last = err
			continue
		}
		ip := strings.TrimSpace(string(raw))
		if net.ParseIP(ip) != nil {
			return ip, nil
		}
	}
	if last != nil {
		return "", last
	}
	return "", fmt.Errorf("no public ip")
}

type destSpec struct {
	name, url, region string
	maxBytes          int64
}

func defaultDests() []destSpec {
	return []destSpec{
		{name: "generate_204", url: "http://connectivitycheck.gstatic.com/generate_204", region: "any", maxBytes: 64},
		{name: "ir-digikala", url: "https://www.digikala.com/", region: "ir", maxBytes: 64 << 10},
		{name: "ext-cloudflare", url: "https://www.cloudflare.com/cdn-cgi/trace", region: "ext", maxBytes: 8 << 10},
		{name: "ext-wikipedia", url: "https://www.wikipedia.org/", region: "ext", maxBytes: 64 << 10},
	}
}

func runDestinations(ctx context.Context, hc *http.Client) []DestResult {
	specs := defaultDests()
	out := make([]DestResult, len(specs))
	var mu sync.Mutex
	parallel(ctx, specs, 4, func(ctx context.Context, s destSpec) {
		r := probeDest(ctx, hc, s)
		for i, x := range specs {
			if x.name == s.name {
				mu.Lock()
				out[i] = r
				mu.Unlock()
				return
			}
		}
	})
	return out
}

func probeDest(ctx context.Context, hc *http.Client, s destSpec) DestResult {
	r := DestResult{Name: s.name, URL: s.url, Region: s.region}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	var connectMS, tlsMS, firstByteMS int64
	var connected, tlsDone, gotHeaders time.Time
	trace := &httptrace.ClientTrace{
		ConnectStart: func(_, _ string) { connected = time.Now() },
		ConnectDone: func(_, _ string, err error) {
			if err == nil && !connected.IsZero() {
				connectMS = time.Since(connected).Milliseconds()
			}
		},
		TLSHandshakeStart: func() { tlsDone = time.Now() },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil && !tlsDone.IsZero() {
				tlsMS = time.Since(tlsDone).Milliseconds()
			}
		},
		GotFirstResponseByte: func() {
			if !gotHeaders.IsZero() {
				return
			}
			gotHeaders = time.Now()
		},
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, s.url, nil)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	req.Header.Set("User-Agent", "dotvpn-netcheck/1")
	resp, err := hc.Do(req)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer resp.Body.Close()
	if !gotHeaders.IsZero() {
		firstByteMS = gotHeaders.Sub(start).Milliseconds()
	}
	r.ConnectMS, r.TLSMS, r.FirstByteMS = connectMS, tlsMS, firstByteMS

	n, stall, err := readLimited(resp.Body, s.maxBytes, 3*time.Second)
	r.Bytes = n
	if stall > 0 {
		r.StallAt = stall
	}
	if err != nil && err != io.EOF {
		r.Error = err.Error()
		return r
	}
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNoContent {
		r.Error = fmt.Sprintf("http %d", resp.StatusCode)
		return r
	}
	r.OK = true
	return r
}

// readLimited reads up to max bytes. If no bytes arrive for idle, returns
// bytes read so far and stallAt = bytes when the stall began.
func readLimited(r io.Reader, max int64, idle time.Duration) (n int64, stallAt int64, err error) {
	buf := make([]byte, 8<<10)
	for n < max {
		_ = setReadDeadline(r, time.Now().Add(idle))
		nn, e := r.Read(buf)
		if nn > 0 {
			n += int64(nn)
		}
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				return n, n, nil
			}
			if e == io.EOF {
				return n, 0, nil
			}
			return n, 0, e
		}
	}
	return n, 0, nil
}

type deadlineReader interface {
	SetReadDeadline(time.Time) error
}

func setReadDeadline(r io.Reader, t time.Time) error {
	if d, ok := r.(deadlineReader); ok {
		return d.SetReadDeadline(t)
	}
	return nil
}

type thrSpec struct {
	name, url, region string
}

func defaultThroughput() []thrSpec {
	return []thrSpec{
		// Bounded samples: Cloudflare and a domestic CDN-ish host.
		{name: "ext-cf-100k", url: "https://speed.cloudflare.com/__down?bytes=102400", region: "ext"},
		{name: "ir-arvan", url: "https://www.arvancloud.ir/", region: "ir"},
	}
}

func runThroughput(ctx context.Context, hc *http.Client) []ThroughputResult {
	specs := defaultThroughput()
	out := make([]ThroughputResult, len(specs))
	var mu sync.Mutex
	parallel(ctx, specs, 2, func(ctx context.Context, s thrSpec) {
		r := probeThroughput(ctx, hc, s)
		for i, x := range specs {
			if x.name == s.name {
				mu.Lock()
				out[i] = r
				mu.Unlock()
				return
			}
		}
	})
	return out
}

func probeThroughput(ctx context.Context, hc *http.Client, s thrSpec) ThroughputResult {
	r := ThroughputResult{Name: s.name, Region: s.region}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	req.Header.Set("User-Agent", "dotvpn-netcheck/1")
	t0 := time.Now()
	resp, err := hc.Do(req)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer resp.Body.Close()
	// Cap body and stall so a blocked CDN cannot pin the whole suite.
	n, _, err := readLimited(resp.Body, 256<<10, 2*time.Second)
	r.Bytes = n
	r.MS = time.Since(t0).Milliseconds()
	if err != nil && err != io.EOF {
		r.Error = err.Error()
		return r
	}
	if resp.StatusCode >= 400 {
		r.Error = fmt.Sprintf("http %d", resp.StatusCode)
		return r
	}
	r.OK = n > 0
	if r.MS > 0 {
		r.Mbps = float64(n*8) / float64(r.MS) / 1000
	}
	return r
}

func runControl(ctx context.Context, hc *http.Client, base, key, deviceID string) ControlResult {
	r := ControlResult{}
	if base == "" || key == "" {
		r.Error = "not configured"
		return r
	}
	u := strings.TrimRight(base, "/") + "/v1/account"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if deviceID != "" {
		req.Header.Set("X-Device-Id", deviceID)
	}
	t0 := time.Now()
	resp, err := hc.Do(req)
	r.MS = time.Since(t0).Milliseconds()
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	r.Status = resp.StatusCode
	// Any HTTP response means the control plane is reachable on this path.
	r.OK = true
	return r
}
