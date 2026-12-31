package experiment

import (
	"context"
	"errors"
	"strings"

	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/harness"
)

// CheckObservation is the bounded boolean outcome of an attempt to apply one
// frozen executable check. It intentionally does not assign an experimental
// world, arm, or proof of lineage. Both trial and single-artifact evaluation
// use the same checker protocol and required-value semantics.
type CheckObservation struct {
	Check       string                `json:"check"`
	Status      counterfactual.Status `json:"status"`
	Reason      string                `json:"reason,omitempty"`
	ValueSHA256 string                `json:"value_sha256,omitempty"`
	Facts       []harness.Fact        `json:"facts,omitempty"`
	Executed    bool                  `json:"executed"`
}

// ObserveCheck applies the original frozen checker protocol to a committed
// snapshot. Executed records an evaluator attempt, not necessarily a spawned
// process (snapshot/setup can fail).
func ObserveCheck(ctx context.Context, g harness.Git, commit, path string, c Check, oracle func(context.Context, harness.Git, string, harness.Check) harness.Observation) CheckObservation {
	o := oracle(ctx, g, commit, harness.Check{ID: c.ID, Path: path, Equals: payload(c.Expected)})
	r := CheckObservation{Check: c.ID, Status: counterfactual.Status(o.Status), Reason: o.Reason, ValueSHA256: o.ValueSHA256, Facts: o.Facts, Executed: true}
	if r.Status == counterfactual.Fail && r.ValueSHA256 != digestExpected(!c.Expected) {
		r.Status = counterfactual.Unknown
		r.Reason = "nonboolean-outcome"
		r.ValueSHA256 = ""
	}
	return r
}

func (r Recorded) Outcome() CheckObservation {
	return CheckObservation{r.Check, r.Status, r.Reason, r.ValueSHA256, r.Facts, r.Executed}
}

// Validate checks structural claims against the frozen check, not the
// authenticity of the original execution. Historic trial observations keep
// their existing verification semantics.
func (o CheckObservation) Validate(c Check) error {
	if o.Check != c.ID {
		return errors.New("observation check differs from assignment")
	}
	seen := map[string]bool{}
	if len(o.Facts) > 32 {
		return errors.New("too many observation facts")
	}
	for _, fact := range o.Facts {
		if !idRE.MatchString(fact.ID) || seen[fact.ID] || !textOK(fact.Value, 256) {
			return errors.New("invalid observation fact")
		}
		seen[fact.ID] = true
	}
	if !o.Executed && (o.ValueSHA256 != "" || len(o.Facts) > 0) {
		return errors.New("unexecuted observation has measured claims")
	}
	switch o.Status {
	case counterfactual.Pass, counterfactual.Fail:
		if (o.Status == counterfactual.Pass && o.Reason != "") || (o.Status == counterfactual.Fail && strings.TrimSpace(o.Reason) == "") {
			return errors.New("verdict reason inconsistent")
		}
		if !o.Executed || !shaRE.MatchString(o.ValueSHA256) {
			return errors.New("invalid measured observation")
		}
		if o.ValueSHA256 != digestExpected(c.Expected) && o.ValueSHA256 != digestExpected(!c.Expected) {
			return errors.New("nonboolean measured value")
		}
		if (o.Status == counterfactual.Pass) != (o.ValueSHA256 == digestExpected(c.Expected)) {
			return errors.New("verdict differs from frozen expectation")
		}
	case counterfactual.Unknown:
		if strings.TrimSpace(o.Reason) == "" {
			return errors.New("unknown without reason")
		}
	default:
		return errors.New("invalid observation status")
	}
	return nil
}
