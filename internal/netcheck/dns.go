// SPDX-License-Identifier: AGPL-3.0-only

package netcheck

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// A minimal DNS A query for "example.com." (wire format).
var dnsQueryExampleA = mustDNSQuery("example.com.")

func mustDNSQuery(name string) []byte {
	b := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	for _, lab := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if len(lab) == 0 || len(lab) > 63 {
			panic("bad label")
		}
		b = append(b, byte(len(lab)))
		b = append(b, lab...)
	}
	b = append(b, 0, 0, 1, 0, 1) // A IN
	return b
}

type dnsJob struct {
	name, kind, target string
}

func runDNS(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), hc *http.Client) []DNSResult {
	jobs := []dnsJob{
		{name: "system", kind: "system", target: "example.com"},
		{name: "udp-cloudflare", kind: "udp", target: "1.1.1.1:53"},
		{name: "udp-google", kind: "udp", target: "8.8.8.8:53"},
		{name: "doh-cloudflare", kind: "doh", target: "https://1.1.1.1/dns-query"},
		{name: "doh-google", kind: "doh", target: "https://8.8.8.8/dns-query"},
		{name: "dot-cloudflare", kind: "dot", target: "1.1.1.1:853"},
	}
	out := make([]DNSResult, len(jobs))
	var mu sync.Mutex
	parallel(ctx, jobs, 4, func(ctx context.Context, j dnsJob) {
		idx := -1
		for i, x := range jobs {
			if x.name == j.name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
		r := probeDNS(ctx, dial, hc, j)
		mu.Lock()
		out[idx] = r
		mu.Unlock()
	})
	return out
}

func probeDNS(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), hc *http.Client, j dnsJob) DNSResult {
	t0 := time.Now()
	r := DNSResult{Name: j.name, Target: j.target}
	switch j.kind {
	case "system":
		ips, err := net.DefaultResolver.LookupHost(ctx, j.target)
		r.MS = time.Since(t0).Milliseconds()
		if err != nil {
			r.Detail = err.Error()
			return r
		}
		r.OK, r.Answers = true, ips
	case "udp":
		ans, err := dnsUDP(ctx, dial, j.target, dnsQueryExampleA)
		r.MS = time.Since(t0).Milliseconds()
		if err != nil {
			r.Detail = err.Error()
			return r
		}
		r.OK = true
		r.Detail = fmt.Sprintf("rcode=%d answers=%d", dnsRCode(ans), dnsAnswerCount(ans))
	case "doh":
		ans, err := dnsDoH(ctx, hc, j.target, dnsQueryExampleA)
		r.MS = time.Since(t0).Milliseconds()
		if err != nil {
			r.Detail = err.Error()
			return r
		}
		r.OK = true
		r.Detail = fmt.Sprintf("rcode=%d answers=%d", dnsRCode(ans), dnsAnswerCount(ans))
	case "dot":
		ans, err := dnsDoT(ctx, dial, j.target, dnsQueryExampleA)
		r.MS = time.Since(t0).Milliseconds()
		if err != nil {
			r.Detail = err.Error()
			return r
		}
		r.OK = true
		r.Detail = fmt.Sprintf("rcode=%d answers=%d", dnsRCode(ans), dnsAnswerCount(ans))
	}
	return r
}

func dnsUDP(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), addr string, q []byte) ([]byte, error) {
	c, err := dial(ctx, "udp", addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(q); err != nil {
		return nil, err
	}
	buf := make([]byte, 512)
	n, err := c.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func dnsDoH(ctx context.Context, hc *http.Client, endpoint string, q []byte) ([]byte, error) {
	u := endpoint + "?dns=" + base64.RawURLEncoding.EncodeToString(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-message")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4096))
}

func dnsDoT(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), addr string, q []byte) ([]byte, error) {
	raw, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(addr)
	c := tls.Client(raw, &tls.Config{ServerName: host, NextProtos: []string{"dot"}, MinVersion: tls.VersionTLS12})
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8 * time.Second))
	if err := c.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	framed := make([]byte, 2+len(q))
	binary.BigEndian.PutUint16(framed[:2], uint16(len(q)))
	copy(framed[2:], q)
	if _, err := c.Write(framed); err != nil {
		return nil, err
	}
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:]))
	if n <= 0 || n > 4096 {
		return nil, fmt.Errorf("bad length %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func dnsRCode(msg []byte) int {
	if len(msg) < 4 {
		return -1
	}
	return int(msg[3] & 0x0f)
}

func dnsAnswerCount(msg []byte) int {
	if len(msg) < 8 {
		return 0
	}
	return int(binary.BigEndian.Uint16(msg[6:8]))
}
