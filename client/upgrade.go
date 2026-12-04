// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"errors"
	"fmt"

	"github.com/payam-foundation/dotvpn-wire/discovery"
)

// ErrUpgradeRequired is matched by errors.Is when the signed client policy
// says this build is older than the minimum allowed version.
var ErrUpgradeRequired = errors.New("client: upgrade required")

// UpgradeRequiredError carries where to get the update.
type UpgradeRequiredError struct {
	Current, Min, URL string
}

func (e *UpgradeRequiredError) Error() string {
	return fmt.Sprintf("client: upgrade required: version %s is older than %s", e.Current, e.Min)
}

// Is makes errors.Is(err, ErrUpgradeRequired) true.
func (e *UpgradeRequiredError) Is(target error) bool { return target == ErrUpgradeRequired }

// Upgrade is the version verdict for this build.
type Upgrade struct {
	Verdict discovery.Verdict
	Latest  string
	URL     string
}

// SetPolicy installs the latest verified client policy; nil clears it.
func (e *Engine) SetPolicy(p *discovery.ClientPolicy) {
	e.mu.Lock()
	e.policy = p
	e.mu.Unlock()
}

// Upgrade judges this build against the current policy.
func (e *Engine) Upgrade() Upgrade {
	e.mu.Lock()
	p := e.policy
	e.mu.Unlock()
	if p == nil {
		return Upgrade{}
	}
	return Upgrade{
		Verdict: p.Check(e.cfg.Platform, e.cfg.Version),
		Latest:  p.Latest,
		URL:     p.URL(e.cfg.Platform),
	}
}

// UpgradeError is non-nil (an *UpgradeRequiredError) when connecting is
// forbidden until the app is updated.
func (e *Engine) UpgradeError() error {
	u := e.Upgrade()
	if u.Verdict != discovery.UpdateRequired {
		return nil
	}
	e.mu.Lock()
	min := ""
	if e.policy != nil {
		min = e.policy.Min
	}
	e.mu.Unlock()
	return &UpgradeRequiredError{Current: e.cfg.Version, Min: min, URL: u.URL}
}
