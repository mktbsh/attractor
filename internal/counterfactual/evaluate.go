// Package counterfactual compares observed outcomes with a predeclared four-arm
// pattern. A supported verdict describes those observations, not a causal claim.
// The caller owns the roster, allocation, independence and validity of each
// manipulation and the evidence behind the supplied trial statuses.
package counterfactual

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Arm string

const (
	Baseline  Arm = "baseline"
	Treatment Arm = "treatment"
	Sham      Arm = "sham"
	Revert    Arm = "revert"
)

type Status string

const (
	Pass    Status = "pass"
	Fail    Status = "fail"
	Unknown Status = "unknown"
)

// World is one planned world; absent trials are missing observations, not failures.
type World struct {
	ID     string
	Trials map[Arm]Status
}

type Verdict struct {
	Status string         `json:"status"`
	Worlds []WorldVerdict `json:"worlds"`
}

type WorldVerdict struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

const (
	supported    = "supported"
	refuted      = "refuted"
	inconclusive = "inconclusive"

	maxWorlds  = 256
	maxIDBytes = 128
)

// Evaluate retains every planned world, sorting rows by ID without mutating
// the input. Supply 2..256 unique, nonblank UTF-8 IDs of at most 128 bytes,
// without leading/trailing whitespace or control characters. Missing arms and
// explicitly unknown outcomes are valid. Extra arms and invalid statuses are
// errors even if the verdict would otherwise already be refuted.
//
// A missing/unknown baseline is inconclusive irrespective of the other arms.
// Otherwise a passing baseline, failing treatment, passing sham, or passing
// revert refutes the pattern, even if another comparison arm is unobserved.
// Support requires all four observations: fail, pass, fail, fail respectively.
// The cohort is refuted by any refuted world and supported only if every world
// supports the pattern; anything else is inconclusive.
func Evaluate(worlds []World) (Verdict, error) {
	if len(worlds) < 2 || len(worlds) > maxWorlds {
		return Verdict{}, fmt.Errorf("expected 2..%d planned worlds", maxWorlds)
	}
	v := Verdict{Status: supported, Worlds: make([]WorldVerdict, 0, len(worlds))}
	seen := make(map[string]struct{}, len(worlds))
	for i, w := range worlds {
		if w.ID == "" || len(w.ID) > maxIDBytes || !utf8.ValidString(w.ID) ||
			strings.TrimSpace(w.ID) != w.ID || strings.IndexFunc(w.ID, unicode.IsControl) >= 0 {
			return Verdict{}, fmt.Errorf("invalid world ID at index %d", i)
		}
		if _, exists := seen[w.ID]; exists {
			return Verdict{}, fmt.Errorf("duplicate world ID %q", w.ID)
		}
		seen[w.ID] = struct{}{}
		status, err := classify(w.Trials)
		if err != nil {
			return Verdict{}, fmt.Errorf("world %q: %w", w.ID, err)
		}
		v.Worlds = append(v.Worlds, WorldVerdict{ID: w.ID, Status: status})
		if status == refuted || (status == inconclusive && v.Status == supported) {
			v.Status = status
		}
	}
	slices.SortFunc(v.Worlds, func(a, b WorldVerdict) int { return strings.Compare(a.ID, b.ID) })
	return v, nil
}

func classify(trials map[Arm]Status) (string, error) {
	arms := [...]Arm{Baseline, Treatment, Sham, Revert}
	if len(trials) > len(arms) {
		return "", errors.New("unexpected trial arm")
	}
	observed := 0
	for _, arm := range arms {
		if s, ok := trials[arm]; ok {
			observed++
			switch s {
			case Pass, Fail, Unknown:
			default:
				return "", fmt.Errorf("invalid status for %s", arm)
			}
		}
	}
	if observed != len(trials) {
		return "", errors.New("unexpected trial arm")
	}

	switch trials[Baseline] {
	case "", Unknown: // Empty here denotes a missing key; explicit empty was rejected.
		return inconclusive, nil
	case Pass:
		return refuted, nil
	}
	if trials[Treatment] == Fail || trials[Sham] == Pass || trials[Revert] == Pass {
		return refuted, nil
	}
	if trials[Treatment] == Pass && trials[Sham] == Fail && trials[Revert] == Fail {
		return supported, nil
	}
	return inconclusive, nil
}
