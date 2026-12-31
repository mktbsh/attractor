package harness

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Extend freezes a follow-up intervention after reading the control experiment.
// All previous checks, concepts, slots and commit bindings are preserved.
func Extend(ctx context.Context, g Git, source, spec, dir string) (string, error) {
	r, e := Verify(ctx, g, source)
	if e != nil {
		return "", e
	}
	var s Slot
	if _, e = Load(spec, &s); e != nil {
		return "", e
	}
	if s.Intervention == nil {
		return "", errors.New("extension slot must declare intervention")
	}
	if !failedControl(r, s.Intervention.Control) {
		return "", errors.New("intervention needs an observed failing control")
	}
	p := r.Plan
	p.Slots = append(append([]Slot(nil), p.Slots...), s)
	p.Prior = &Prior{Receipt: strings.TrimSuffix(filepath.Base(source), ".json"), Fixed: Bindings{}, Previous: r.Plan.Prior}
	for _, l := range r.Lines {
		p.Prior.Fixed[l.Strategy] = l.Commit
	}
	return sealFrozen(dir, p)
}

type Prior struct {
	Receipt  string   `json:"receipt_sha256"`
	Fixed    Bindings `json:"fixed_bindings"`
	Previous *Prior   `json:"previous,omitempty"`
}

func failedControl(r Report, id string) bool {
	for _, l := range r.Lines {
		if l.Strategy == id {
			for _, o := range l.Checks {
				if o.Status == "fail" {
					return true
				}
			}
		}
	}
	return false
}

// A follow-up contains only one appended intervention, with the entire prior
// link carried forward. Derive the previous plan rather than accepting a
// second, independently editable copy of its contract.
func (p Plan) previous() (Plan, error) {
	if p.Prior == nil {
		return Plan{}, errors.New("no previous experiment")
	}
	link := p.Prior
	n := len(p.Slots) - 1
	if n < 1 || n >= 32 || len(link.Receipt) != 64 || !oidRE.MatchString(link.Receipt) || len(link.Fixed) != n || p.Slots[n].Intervention == nil {
		return Plan{}, errors.New("invalid prior experiment")
	}
	for _, s := range p.Slots[:n] {
		v, ok := link.Fixed[s.Strategy]
		if !ok || (!oidRE.MatchString(v) && !noResult(v)) {
			return Plan{}, errors.New("invalid prior binding")
		}
	}
	if _, ok := link.Fixed[p.Slots[n].Intervention.Control]; !ok {
		return Plan{}, errors.New("prior experiment does not contain control")
	}
	previous := p
	previous.Slots = p.Slots[:n]
	previous.Prior = link.Previous
	return previous, nil
}

// Reproduce every ancestor receipt from immutable Git objects and verify its
// content hash. The chain length decreases by one slot per recursion. This
// proves reproducible linkage, not when or by whom a receipt was recorded.
func verifyPrior(ctx context.Context, g Git, p Plan) error {
	if p.Prior == nil {
		return nil
	}
	previous, e := p.previous()
	if e != nil {
		return e
	}
	r, e := Run(ctx, g, previous, p.Prior.Fixed)
	if e != nil {
		return fmt.Errorf("prior experiment: %w", e)
	}
	b, e := Encode(r)
	if e != nil {
		return e
	}
	if digest(b) != p.Prior.Receipt {
		return errors.New("prior receipt does not match reconstructed evidence")
	}
	if !failedControl(r, p.Slots[len(p.Slots)-1].Intervention.Control) {
		return errors.New("prior control did not have an observed failure")
	}
	return nil
}
