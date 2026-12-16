// SPDX-License-Identifier: AGPL-3.0-only

// Package mobile is the gomobile surface of the client (ADR-025). The Android
// VpnService owns the TUN device, routes, DNS and kill switch; this package
// runs the engine and the gVisor front on the descriptor it hands over.
//
// Only gomobile-safe types cross the boundary: string, int, bool, error and the
// Protector interface.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/payam-foundation/dotvpn-client/client"
	"github.com/payam-foundation/dotvpn-client/internal/app"
	"github.com/payam-foundation/dotvpn-client/internal/config"
	"github.com/payam-foundation/dotvpn-client/internal/diag"
	"github.com/payam-foundation/dotvpn-client/internal/report"
	"github.com/payam-foundation/dotvpn-client/internal/router"
	inttun "github.com/payam-foundation/dotvpn-client/internal/tun"
	"github.com/payam-foundation/dotvpn-wire/discovery"
	"github.com/payam-foundation/dotvpn-wire/invite"
	"github.com/payam-foundation/dotvpn-wire/transport"
	"github.com/payam-foundation/dotvpn-wire/transport/reverse"
)

// appVersion is set by the Android shell via SetAppVersion.
var appVersion = "dev"

var mobileRing = diag.NewRing("android", appVersion)

// SetAppVersion records the shell version for diagnostics bundles.
func SetAppVersion(v string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	appVersion = v
	mobileRing.SetVersion(v)
}

// NormalizeConfig runs defaults/migrations (mints device_id) and returns YAML.
func NormalizeConfig(cfg string) (string, error) {
	c, err := config.Parse([]byte(cfg))
	if err != nil {
		return "", err
	}
	_ = c.Migrate()
	b, err := config.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Protector exempts a socket from the VPN (VpnService.protect). Every socket
// the client opens itself goes through it first, or it would loop into the
// tunnel.
type Protector interface {
	Protect(fd int) bool
}

// ImportInvite turns a dv:// invite into a client config (YAML) with the
// full tunnel enabled. The app stores it and passes it to Start.
func ImportInvite(uri string) (string, error) {
	i, err := invite.DecodeInvite(uri)
	if err != nil {
		return "", err
	}
	c := &config.Config{}
	c.Defaults()
	c.Apply(i)
	c.Tun.SetEnabled(true)
	b, err := config.Marshal(c)
	return string(b), err
}

// Endpoints lists the carriers in cfg, one label per line, for the server list
// screen. Servers learned later from the control plane are not included.
func Endpoints(cfg string) (string, error) {
	c, err := config.Parse([]byte(cfg))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, ep := range c.Endpoints {
		b.WriteString(ep.Label())
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// ProbeServers dials each ladder rung once (non-recurring) and returns JSON
// [{"id","name","carrier","country","latencyMs","error","full","cooldownMs"}]. p must protect sockets when a
// tunnel is up; a no-op protector is fine while the VPN is off.
func ProbeServers(cfgYAML, dataDir string, p Protector) (string, error) {
	if p == nil {
		return "", errors.New("mobile: protector required")
	}
	rememberDataDir(dataDir)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	mu.Lock()
	eng := (*client.Engine)(nil)
	if cur != nil {
		eng = cur.eng
	}
	mu.Unlock()
	if eng != nil {
		eng.ProbeAll(ctx)
		return marshalProbeHealth(eng.Health())
	}

	c, err := config.Parse([]byte(cfgYAML))
	if err != nil {
		return "", err
	}
	_ = c.Migrate()
	dns := ensureDNSPort(c.Tun.DNS)
	bypass := inttun.NewProtectedBypass(dns, p.Protect)
	opts := transport.Options{Control: bypass.Control, Resolver: bypass.Resolver(), DNS: dns}
	if !c.Tun.DoH {
		opts.DoH = []transport.DoHServer{}
	}
	ctl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		DialContext: bypass.DialContext, Proxy: nil, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 10 * time.Second,
	}}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	tmp, err := app.NewEngine(ctx, app.Params{Config: c, Dir: dataDir, Opts: opts, HTTP: ctl, Platform: "android", Version: appVersion, Log: log})
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	tmp.ProbeAll(ctx)
	return marshalProbeHealth(tmp.Health())
}

func marshalProbeHealth(hs []client.Health) (string, error) {
	type row struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Carrier    string `json:"carrier"`
		Country    string `json:"country,omitempty"`
		LatencyMS  int    `json:"latencyMs"`
		Error      string `json:"error"`
		Full       bool   `json:"full,omitempty"`
		CooldownMS int    `json:"cooldownMs,omitempty"`
	}
	out := make([]row, 0, len(hs))
	for _, x := range hs {
		name := x.Endpoint.Name
		if name == "" {
			name = string(x.Endpoint.Kind)
		}
		r := row{
			ID: x.ID, Name: name, Carrier: string(x.Endpoint.Kind), Country: x.Endpoint.Params["cc"],
			LatencyMS: int(x.Latency.Milliseconds()), Error: x.Err, Full: x.Full,
		}
		if !x.Cooldown.IsZero() {
			r.CooldownMS = int(time.Until(x.Cooldown).Milliseconds())
		}
		out = append(out, r)
	}
	b, err := json.Marshal(out)
	return string(b), err
}

type session struct {
	cancel context.CancelFunc
	done   chan struct{}
	eng    *client.Engine
	// Set by Attach, guarded by mu.
	tunDone chan struct{}
	tunErr  error
	run     func(tun.Device) error
}

var (
	mu  sync.Mutex
	cur *session
	// booting cancels a start still building its engine.
	booting context.CancelFunc
	status  = "off"
	// lastUpgrade keeps the policy verdict after the session ends, so the
	// blocker stays up once the tunnel is down.
	lastUpgrade client.Upgrade
)

// newDevice wraps the VpnService descriptor; tests replace it.
var newDevice = deviceFromFD

// Start boots the engine and keeps it connecting. It does not touch the OS:
// the app calls Attach with the TUN descriptor once Status reports connected,
// so the system VPN (key icon, catch-all route) only appears when traffic can
// actually flow. cfg is the YAML from ImportInvite; dataDir is app-private
// storage for state.json and the server list cache. Status reports the carrier
// once connected.
func Start(cfg string, dataDir string, p Protector) error {
	rememberDataDir(dataDir)
	return start(cfg, dataDir, p)
}

// Attach starts moving packets on tunFd (the descriptor from
// VpnService.Builder.establish, ownership passes to Go). It fails when no
// session is running or one is already attached; Stop or a failed Attach end
// the session either way.
func Attach(tunFd int) error {
	dev, err := newDevice(tunFd)
	if err != nil {
		return err
	}
	if err := attach(dev); err != nil {
		_ = dev.Close()
		return err
	}
	return nil
}

func start(cfg, dataDir string, p Protector) error {
	if p == nil {
		return errors.New("mobile: protector required")
	}
	// mu is not held while the engine boots: the first control refresh can
	// block for a long time (control down), and Status/Stop must stay callable.
	ctx, cancel := context.WithCancel(context.Background())
	mu.Lock()
	if cur != nil || booting != nil {
		mu.Unlock()
		cancel()
		return errors.New("mobile: already started")
	}
	booting, status = cancel, "connecting"
	mu.Unlock()
	ok := false
	defer func() {
		if ok {
			return
		}
		cancel()
		mu.Lock()
		booting, status = nil, "off"
		mu.Unlock()
	}()
	c, err := config.Parse([]byte(cfg))
	if err != nil {
		return fmt.Errorf("mobile: config: %w", err)
	}
	_ = c.Migrate() // mint device_id; Android should persist via NormalizeConfig
	// Warn and above only: logcat is readable by other tools on rooted or
	// debug devices, and Info lines name endpoints.
	log := report.Tee(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if c.Tun.KillSwitch {
		log.Warn("guard ignored on mobile; use system Always-on block")
	}
	mobileRing.Note(diag.Event{Code: diag.CodeStart})
	dns := ensureDNSPort(c.Tun.DNS)
	bypass := inttun.NewProtectedBypass(dns, p.Protect)
	opts := transport.Options{Control: bypass.Control, Resolver: bypass.Resolver(), DNS: dns}
	// Nil DoH means transport defaults; empty non-nil disables DoH (plain DNS only).
	if !c.Tun.DoH {
		opts.DoH = []transport.DoHServer{}
	}
	ctl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		DialContext: bypass.DialContext, Proxy: nil, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 10 * time.Second,
	}}
	eng, err := app.NewEngine(ctx, app.Params{Config: c, Dir: dataDir, Opts: opts, HTTP: ctl, Platform: "android", Version: appVersion, Log: log})
	if err != nil {
		return err
	}
	rt, err := router.New(router.Config{
		DirectDomains: c.Routing.DirectDomains, DirectCIDRs: c.Routing.DirectCIDRs,
		GeoIP: c.Routing.GeoIP, GeoSite: c.Routing.GeoSite,
		DirectGeoIP: c.Routing.DirectGeoIP, DirectGeoSite: c.Routing.DirectGeoSite,
	})
	if err != nil {
		_ = eng.Close()
		return err
	}
	s := &session{cancel: cancel, done: make(chan struct{}), eng: eng}
	s.run = func(dev tun.Device) error {
		return inttun.Run(ctx, inttun.Config{
			MTU: c.Tun.MTU, Tunnel: eng.DialContext, Packet: eng.DialPacket,
			Bypass: bypass, Router: rt, Device: dev, Log: log,
		})
	}
	mu.Lock()
	if ctx.Err() != nil { // Stop landed while booting
		mu.Unlock()
		_ = eng.Close()
		return errors.New("mobile: stopped")
	}
	cur, booting, status, lastUpgrade = s, nil, "connecting", client.Upgrade{}
	ok = true
	mu.Unlock()
	go func() {
		defer close(s.done)
		<-ctx.Done()
		mu.Lock()
		tunDone := s.tunDone
		mu.Unlock()
		if tunDone != nil {
			<-tunDone // the descriptor is closed before Stop returns
		}
		_ = eng.Close()
		mu.Lock()
		if cur == s {
			cur = nil
			status = "off"
			if s.tunErr != nil {
				status = "error: " + s.tunErr.Error()
			}
		}
		mu.Unlock()
	}()
	go eng.Keep(ctx, client.Hooks{
		OnFail: func(err error, _ time.Duration) {
			if errors.Is(err, client.ErrUpgradeRequired) {
				// Reconnecting cannot help: remember the verdict for Update
				// and take the tunnel down so the shell can show the blocker.
				mu.Lock()
				lastUpgrade = eng.Upgrade()
				mu.Unlock()
				mobileRing.Note(diag.Event{Code: diag.CodeConnectFail, Detail: "upgrade"})
				cancel()
				return
			}
			mobileRing.Note(diag.Event{Code: diag.CodeConnectFail, Detail: "retry"})
		},
		OnUp: func(i client.Info) {
			mobileRing.Note(diag.Event{Code: diag.CodeConnectOK, EndpointID: client.EndpointID(i.Endpoint)})
		},
	})
	return nil
}

func attach(dev tun.Device) error {
	mu.Lock()
	defer mu.Unlock()
	s := cur
	if s == nil || s.tunDone != nil {
		return errors.New("mobile: not started or already attached")
	}
	done := make(chan struct{})
	s.tunDone = done
	go func() {
		err := s.run(dev)
		mu.Lock()
		s.tunErr = err
		mu.Unlock()
		close(done)
		s.cancel() // a dead tunnel ends the session
	}()
	return nil
}

// ensureDNSPort appends :53 when dns is a bare IP or hostname.
func ensureDNSPort(dns string) string {
	dns = strings.TrimSpace(dns)
	if dns == "" {
		return "1.1.1.1:53"
	}
	if _, _, err := net.SplitHostPort(dns); err == nil {
		return dns
	}
	return dns + ":53"
}

// Stop ends the tunnel and waits for it to close the descriptor.
func Stop() {
	mu.Lock()
	s := cur
	if booting != nil {
		booting()
	}
	mu.Unlock()
	if s == nil {
		return
	}
	mobileRing.Note(diag.Event{Code: diag.CodeStop})
	s.cancel()
	<-s.done
}

// NetworkChanged tells the running engine the physical network changed (Wi-Fi
// to cellular, a new Wi-Fi). It reconnects within about a second instead of
// waiting for the dead session to be noticed. Call it from the platform's
// network callback; it is a no-op while off.
func NetworkChanged() { NetworkChangedTo("") }

// NetworkChangedTo is NetworkChanged with an opaque id of the new network (for
// example the Android network handle). The engine remembers which carrier won
// on each id and tries it first when that network returns.
func NetworkChangedTo(id string) {
	mu.Lock()
	s := cur
	mu.Unlock()
	if s != nil {
		s.eng.NetworkChangedTo(id)
	}
}

// Status is "off", "connecting", "error: <reason>", or when connected:
//
//	connected <kind>|<viaName>|<viaTier>|<relayID>|<sinceUnixMs>|<latencyMs>
//
// via* fields are empty unless the active carrier is reverse/dns. since and
// latency are 0 when unknown.
func Status() string {
	mu.Lock()
	defer mu.Unlock()
	if cur != nil {
		if info := cur.eng.Info(); info.Connected {
			return formatConnected(info)
		}
	}
	return status
}

// Update returns the client version verdict as JSON:
//
//	{"required":bool,"available":bool,"url":"...","latest":"..."}
//
// required means connecting is refused until the app is updated; available is
// a soft notice. url is where to get the update, empty when the policy has none.
func Update() string {
	mu.Lock()
	u := lastUpgrade
	if cur != nil {
		u = cur.eng.Upgrade()
		lastUpgrade = u
	}
	mu.Unlock()
	b, _ := json.Marshal(map[string]any{
		"required":  u.Verdict == discovery.UpdateRequired,
		"available": u.Verdict == discovery.UpdateAvailable,
		"url":       u.URL,
		"latest":    u.Latest,
	})
	return string(b)
}

func formatConnected(info client.Info) string {
	ep := info.Endpoint
	kind := string(ep.Kind)
	via, tier, rid := "", "", ""
	// An l4 relay is dialled as a plain h2 endpoint; its mode param still marks the relay hop.
	if ep.Kind == reverse.KindReverse || ep.Kind == reverse.KindDNS || ep.Params["mode"] == "l4" {
		via = ep.Name
		if via == "" {
			via = kind
		}
		tier = ep.Params["tier"]
		rid = ep.Params["relay_id"]
	}
	var since int64
	if !info.Since.IsZero() {
		since = info.Since.UnixMilli()
	}
	return fmt.Sprintf("connected %s|%s|%s|%s|%d|%d", kind, via, tier, rid, since, info.Latency.Milliseconds())
}

// Report is a built report for the Android shell. Blob is the sealed file,
// Armor its pasteable text form, Preview what the blob contains.
type Report struct {
	ID       string
	Address  string
	Blob     []byte
	Armor    string
	Preview  string
	Uploaded bool // true when the sealed report reached control
}

// BuildReport seals the recent scrubbed logs. metaJSON is a flat string map
// of device facts (SDK, model, network type) from the shell; bad JSON is
// ignored. dataDir is the app files dir for the local report queue.
// With previewOnly only ID and Preview are filled.
func BuildReport(metaJSON string, windowMin int, note string, previewOnly bool, dataDir string) (*Report, error) {
	rememberDataDir(dataDir)
	var meta map[string]string
	_ = json.Unmarshal([]byte(metaJSON), &meta)
	w := time.Duration(windowMin) * time.Minute
	if w <= 0 || w > report.RingMaxAge {
		w = report.RingMaxAge
	}
	mobileRing.SetVersion(appVersion)
	mobileRing.SetState(coarseState(Status()))
	r, err := report.Build(report.Options{
		Window: w, Note: note, Meta: meta, Logs: report.Logs,
		Events: mobileRing.Snapshot(), PreviewOnly: previewOnly,
	})
	if err != nil {
		return nil, err
	}
	if !previewOnly {
		if err := enqueueReport(dataDir, r); err != nil {
			slog.Default().Warn("report queue", "err", err)
		}
	}
	return &Report{ID: r.ID, Address: report.Address, Blob: r.Blob, Armor: r.Armor, Preview: r.Preview}, nil
}

// coarseState strips carrier names and error text from Status() for L0.
func coarseState(s string) string {
	switch {
	case s == "off" || s == "connecting":
		return s
	case strings.HasPrefix(s, "connected"):
		return "connected"
	case strings.HasPrefix(s, "error:"):
		return "error"
	default:
		return "unknown"
	}
}
