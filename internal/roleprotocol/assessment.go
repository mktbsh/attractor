package roleprotocol

import (
	"errors"
	"fmt"
	"slices"
)

func (u Usage) status(b Budget) (string, error) {
	if (u.Calls != nil && *u.Calls < 0) || (u.Tokens != nil && *u.Tokens < 0) || (u.Seconds != nil && *u.Seconds < 0) {
		return "", errors.New("usage cannot be negative")
	}
	// One disclosed overage is definitive, even when a different dimension
	// is unknown. Never replace a missing dimension with zero or the cap.
	if (u.Calls != nil && *u.Calls > b.Calls) || (u.Tokens != nil && *u.Tokens > b.Tokens) || (u.Seconds != nil && *u.Seconds > b.Seconds) {
		return "over-budget", nil
	}
	if u.Calls == nil || u.Tokens == nil || u.Seconds == nil {
		return "unknown", nil
	}
	return "within-declared-limit", nil
}

// ValidateOutput checks only the role-specific declaration shape. It does
// not check identity, read boundaries, usage, evidence or authorization.
func (s Submission) ValidateOutput() error {
	switch s.State {
	case "unavailable", "contaminated":
		if s.Kind != "" || s.Commit != "" || s.Evidence != "" || s.Judgment != "" || s.Falsifier != "" || s.Horizon != "" ||
			(s.Statement != "" && !text(s.Statement)) {
			return errors.New("non-submitted slot may contain a reason but no output")
		}
		return nil
	case "submitted":
	default:
		return errors.New("invalid submission state")
	}

	row, ok := lookup(s.Role)
	if !ok || s.Kind != row.kind || !text(s.Statement) {
		return errors.New("invalid submission kind or statement")
	}
	if s.Role == "foresight" || s.Role == "theorist" {
		if !text(s.Falsifier) {
			return errors.New("requires a falsifier")
		}
	} else if s.Falsifier != "" {
		return errors.New("unexpected falsifier")
	}
	if s.Role == "foresight" {
		if !text(s.Horizon) {
			return errors.New("requires a forecast horizon")
		}
	} else if s.Horizon != "" {
		return errors.New("unexpected forecast horizon")
	}
	if s.Role == "builder" || s.Role == "verifier" || s.Role == "adversary" {
		if !hexID(s.Commit, 40, 64) {
			return errors.New("requires a full commit ID")
		}
	} else if s.Commit != "" {
		return errors.New("unexpected commit")
	}
	switch s.Role {
	case "verifier":
		if !hexID(s.Evidence, 64) {
			return errors.New("verifier requires an evidence digest")
		}
	case "builder":
		// An explicit optional controller receipt. The role CLI separately
		// verifies its exact view, candidate, structured grant and Git diff.
		if s.Evidence != "" && !hexID(s.Evidence, 64) {
			return errors.New("builder evidence must be a complete receipt digest")
		}
	default:
		if s.Evidence != "" {
			return errors.New("unexpected evidence")
		}
	}
	if s.Role == "verifier" || s.Role == "adversary" {
		if s.Judgment != "pass" && s.Judgment != "fail" && s.Judgment != "unknown" {
			return errors.New("invalid review judgment")
		}
	} else if s.Judgment != "" {
		return errors.New("role cannot issue a judgment")
	}
	return nil
}

// readBoundary checks syntax independently of disclosure: a malformed digest
// is not evidence that a particular outside record was read.
func readBoundary(reads, allowed []string) (string, error) {
	if reads == nil {
		return "unknown-reads", nil
	}
	reason := ""
	for i, d := range reads {
		if !hexID(d, 64) {
			return "", fmt.Errorf("invalid read digest at index %d", i)
		}
		if !slices.Contains(allowed, d) {
			reason = "read-outside-view"
		}
	}
	return reason, nil
}

// Assess checks a declaration against a caller-verified frozen view. The caller
// supplies the immutable store digest, and independently verifies the view's
// parents and any output/evidence bindings. Submitted is not a pass decision.
func Assess(v View, viewDigest string, s Submission) (Assessment, error) {
	if err := v.validate(); err != nil {
		return Assessment{}, err
	}
	if !hexID(viewDigest, 64) || s.View != viewDigest || s.Role != v.Assignment.Role {
		return Assessment{}, errors.New("submission is not bound to this view and role")
	}
	if err := s.ValidateOutput(); err != nil {
		return Assessment{}, err
	}
	budget, err := s.Usage.status(v.Assignment.Budget)
	if err != nil {
		return Assessment{}, err
	}
	readReason, err := readBoundary(s.Reads, v.Allowed)
	if err != nil {
		return Assessment{}, err
	}

	result := Assessment{Role: s.Role, State: s.State, Budget: budget}
	switch {
	case s.Principal != v.Assignment.Principal || s.Context != v.Assignment.Context:
		result.State, result.Reason = "contaminated", "assignment-label-mismatch"
	case readReason != "":
		result.State, result.Reason = "contaminated", readReason
	case budget == "over-budget":
		result.State, result.Reason = "contaminated", "declared-limit-exceeded"
	default:
		result.Reason = "declared-" + s.State
	}
	return result, nil
}
