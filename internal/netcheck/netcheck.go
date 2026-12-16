// SPDX-License-Identifier: AGPL-3.0-only

// Package netcheck runs a product-depth ISP-path network test for operators.
// Callers prepare the path (disconnect, clear kill switch / Always-on) before
// Run; Preflight only requires a configured account.
package netcheck

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"
)

// SchemaVersion bumps when the Result JSON shape changes.
const SchemaVersion = 1

// Step names reported via OnStep.
const (
	StepMeta         = "meta"
	StepDNS          = "dns"
	StepControl      = "control"
	StepCarriers     = "carriers"
	StepDestinations = "destinations"
	StepThroughput   = "throughput"
	// StepFinish is emitted by shells after Run (seal + upload), not by Run itself.
	StepFinish = "finish"
)

// ErrPreflight is returned when the path is not clean enough to measure.
var ErrPreflight = errors.New("netcheck: path not clear")

// PathState is what the shell knows about VPN / kill-switch before Run.
type PathState struct {
	Configured  bool // invite / account present
	TunnelUp    bool // connecting or connected
	CapturePath bool // Always-on VPN or desktop kill switch active
}

// Preflight returns nil when an invite/account is present. Tunnel and capture
// path are cleared by the platform before Run (disconnect + kill-switch off).
func Preflight(s PathState) error {
	if !s.Configured {
		return fmt.Errorf("%w: not configured", ErrPreflight)
	}
	return nil
}

// StepUpdate is one progress event for the UI.
type StepUpdate struct {
	Name   string `json:"name"`
	Status string `json:"status"` // running|ok|fail|skip
	Detail string `json:"detail,omitempty"`
}

// Opts configures Run.
type Opts struct {
	AppVersion string
	Platform   string
	ControlURL string
	AccountKey string
	DeviceID   string

	// DialContext is used for TCP/UDP outbound. Nil uses a plain net.Dialer.
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)

	// CarrierProbe ranks DotVPN carriers on the ISP path. Nil skips the step.
	CarrierProbe func(ctx context.Context) ([]CarrierResult, error)

	// HTTPClient overrides the client used for HTTPS checks. Nil builds one
	// from DialContext.
	HTTPClient *http.Client

	// OnStep reports progress; may be nil.
	OnStep func(StepUpdate)

	// Path is checked again at the start of Run.
	Path PathState
}

// Result is the sealed JSON payload (schema_version + checks).
type Result struct {
	SchemaVersion int               `json:"schema_version"`
	Started       time.Time         `json:"started"`
	Finished      time.Time         `json:"finished"`
	DurationMS    int64             `json:"duration_ms"`
	Meta          Meta              `json:"meta"`
	DNS           []DNSResult       `json:"dns"`
	Control       ControlResult     `json:"control"`
	Carriers      []CarrierResult   `json:"carriers,omitempty"`
	Destinations  []DestResult      `json:"destinations"`
	Throughput    []ThroughputResult `json:"throughput"`
}

// Meta is OS / path context.
type Meta struct {
	AppVersion string `json:"app_version,omitempty"`
	Platform   string `json:"platform,omitempty"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	TZOffsetS  int    `json:"tz_offset_s"`
	PublicIP   string `json:"public_ip,omitempty"`
}

// DNSResult is one DNS probe.
type DNSResult struct {
	Name    string `json:"name"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	MS      int64  `json:"ms"`
	Detail  string `json:"detail,omitempty"`
	Answers []string `json:"answers,omitempty"`
}

// ControlResult is control-plane reachability.
type ControlResult struct {
	OK     bool   `json:"ok"`
	MS     int64  `json:"ms"`
	Status int    `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

// CarrierResult is one ladder rung.
type CarrierResult struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Carrier   string `json:"carrier"`
	Country   string `json:"country,omitempty"`
	LatencyMS int    `json:"latency_ms,omitempty"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	Full      bool   `json:"full,omitempty"`
}

// CarrierFromProbe maps a probe row (id, name, kind, country, latency, err, full)
// into CarrierResult. Used by desktop helper and mobile bindings.
func CarrierFromProbe(id, name, kind, country string, latencyMS int, err string, full bool) CarrierResult {
	if name == "" {
		name = kind
	}
	return CarrierResult{
		ID: id, Name: name, Carrier: kind, Country: country,
		LatencyMS: latencyMS, OK: err == "" && latencyMS > 0, Error: err, Full: full,
	}
}

// DestResult is one destination check.
type DestResult struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	Region     string `json:"region"` // ir|ext|any
	OK         bool   `json:"ok"`
	ConnectMS  int64  `json:"connect_ms,omitempty"`
	TLSMS      int64  `json:"tls_ms,omitempty"`
	FirstByteMS int64 `json:"first_byte_ms,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	StallAt    int64  `json:"stall_at,omitempty"` // bytes when read stalled; 0 = none
	Error      string `json:"error,omitempty"`
}

// ThroughputResult is a short download sample.
type ThroughputResult struct {
	Name     string  `json:"name"`
	Region   string  `json:"region"`
	OK       bool    `json:"ok"`
	Bytes    int64   `json:"bytes"`
	MS       int64   `json:"ms"`
	Mbps     float64 `json:"mbps,omitempty"`
	Error    string  `json:"error,omitempty"`
}

// Run executes the checklist. It returns ErrPreflight when Path fails.
func Run(ctx context.Context, o Opts) (Result, error) {
	if err := Preflight(o.Path); err != nil {
		return Result{}, err
	}
	started := time.Now().UTC()
	_, off := time.Now().Zone()
	res := Result{
		SchemaVersion: SchemaVersion,
		Started:       started,
		Meta: Meta{
			AppVersion: o.AppVersion,
			Platform:   o.Platform,
			OS:         runtime.GOOS,
			Arch:       runtime.GOARCH,
			TZOffsetS:  off,
		},
	}

	dial := o.DialContext
	if dial == nil {
		d := &net.Dialer{Timeout: 8 * time.Second}
		dial = d.DialContext
	}
	hc := o.HTTPClient
	if hc == nil {
		hc = &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				DialContext:           dial,
				Proxy:                 nil,
				ForceAttemptHTTP2:     true,
				TLSHandshakeTimeout:   8 * time.Second,
				ResponseHeaderTimeout: 8 * time.Second,
				DisableKeepAlives:     true,
			},
		}
	}

	step := func(name, status, detail string) {
		if o.OnStep != nil {
			o.OnStep(StepUpdate{Name: name, Status: status, Detail: detail})
		}
	}

	step(StepMeta, "running", "")
	if ip, err := lookupPublicIP(ctx, hc); err == nil {
		res.Meta.PublicIP = ip
	}
	step(StepMeta, "ok", res.Meta.PublicIP)

	step(StepDNS, "running", "")
	res.DNS = runDNS(ctx, dial, hc)
	if dnsOK(res.DNS) {
		step(StepDNS, "ok", "")
	} else {
		step(StepDNS, "fail", "some DNS checks failed")
	}

	step(StepControl, "running", "")
	res.Control = runControl(ctx, hc, o.ControlURL, o.AccountKey, o.DeviceID)
	if res.Control.OK {
		step(StepControl, "ok", fmt.Sprintf("%d", res.Control.Status))
	} else {
		step(StepControl, "fail", res.Control.Error)
	}

	if o.CarrierProbe != nil {
		step(StepCarriers, "running", "")
		cars, err := o.CarrierProbe(ctx)
		if err != nil {
			step(StepCarriers, "fail", err.Error())
			res.Carriers = []CarrierResult{{OK: false, Error: err.Error()}}
		} else {
			res.Carriers = cars
			ok := false
			for _, c := range cars {
				if c.OK {
					ok = true
					break
				}
			}
			if ok {
				step(StepCarriers, "ok", fmt.Sprintf("%d", len(cars)))
			} else {
				step(StepCarriers, "fail", "no carrier succeeded")
			}
		}
	} else {
		step(StepCarriers, "skip", "")
	}

	step(StepDestinations, "running", "")
	res.Destinations = runDestinations(ctx, hc)
	if destOK(res.Destinations) {
		step(StepDestinations, "ok", "")
	} else {
		step(StepDestinations, "fail", "some destinations failed")
	}

	step(StepThroughput, "running", "")
	res.Throughput = runThroughput(ctx, hc)
	if thrOK(res.Throughput) {
		step(StepThroughput, "ok", "")
	} else {
		step(StepThroughput, "fail", "throughput samples failed")
	}

	res.Finished = time.Now().UTC()
	res.DurationMS = res.Finished.Sub(started).Milliseconds()
	return res, ctx.Err()
}

func dnsOK(rows []DNSResult) bool {
	for _, r := range rows {
		if r.OK {
			return true
		}
	}
	return false
}

func destOK(rows []DestResult) bool {
	for _, r := range rows {
		if r.OK {
			return true
		}
	}
	return false
}

func thrOK(rows []ThroughputResult) bool {
	for _, r := range rows {
		if r.OK {
			return true
		}
	}
	return false
}

// parallel runs fn for each item with limited concurrency.
func parallel[T any](ctx context.Context, items []T, conc int, fn func(context.Context, T)) {
	if conc <= 0 {
		conc = 4
	}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(item T) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			fn(ctx, item)
		}(it)
	}
	wg.Wait()
}
