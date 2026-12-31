package harness

import (
	"context"
	"errors"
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
	failed := false
	for _, l := range r.Lines {
		if l.Strategy == s.Intervention.Control {
			for _, o := range l.Checks {
				if o.Status == "fail" {
					failed = true
				}
			}
		}
	}
	if !failed {
		return "", errors.New("intervention needs an observed failing control")
	}
	p := r.Plan
	p.Slots = append(append([]Slot(nil), p.Slots...), s)
	p.Prior = &Prior{Receipt: strings.TrimSuffix(filepath.Base(source), ".json"), Fixed: Bindings{}}
	for _, l := range r.Lines {
		p.Prior.Fixed[l.Strategy] = l.Commit
	}
	return sealFrozen(dir, p)
}

type Prior struct {
	Receipt string   `json:"receipt_sha256"`
	Fixed   Bindings `json:"fixed_bindings"`
}
