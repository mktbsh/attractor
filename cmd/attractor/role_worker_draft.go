package main

import (
	"errors"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// workerCandidate contains only the allowed text. It is not a role
// submission: labels, reads, usage and claims of verification cannot be
// supplied by this protocol. All fields, including role-specific blanks,
// are explicit to avoid interpreting absent or null fields as declarations.
type workerCandidate struct {
	Schema    int             `json:"schema"`
	View      evidence.Digest `json:"view"`
	Role      rp.Role         `json:"role"`
	Statement string          `json:"statement"`
	Falsifier string          `json:"falsifier"`
	Horizon   string          `json:"horizon"`
}

// workerSubmissionDraft takes only a previously verified receipt and its
// exact stored output. Never interprets worker text as instructions, writes
// evidence, or silently approves a submission. The result is the existing
// typed draft form, unsubmitable until explicit operator completion.
func workerSubmissionDraft(s evidence.Store, receipt workerReceipt, body []byte) (rp.Submission, error) {
	var empty rp.Submission
	if receipt.Status != "completed" {
		return empty, errors.New("worker candidate unavailable; inspect failure receipt")
	}
	var candidate workerCandidate
	if e := roleDecode(body, &candidate); e != nil {
		// Do not include raw worker text or unknown field names in diagnostics.
		return empty, errors.New("worker output is not an exact typed candidate")
	}
	if candidate.Schema != 1 || candidate.View != receipt.View {
		return empty, errors.New("worker candidate is not bound to the receipt view")
	}
	draft, e := roleSubmissionDraft(s, receipt.View)
	if e != nil {
		return empty, e
	}
	if candidate.Role != draft.Role {
		return empty, errors.New("worker candidate role differs from the frozen view")
	}
	switch draft.Role {
	case "navigator", "theorist", "foresight":
	default:
		return empty, errors.New("only text-role candidates can become drafts")
	}
	draft.Statement = candidate.Statement
	draft.Falsifier = candidate.Falsifier
	draft.Horizon = candidate.Horizon
	// Reuse declaration shape rules without making a declaration, invoking
	// Assess, or populating any other field from the worker payload.
	shape := draft
	shape.State = "submitted"
	if e = shape.ValidateOutput(); e != nil {
		return empty, errors.New("worker candidate has missing or forbidden role text")
	}
	if draft.Role == "foresight" {
		var view rp.View
		n, e := roleGet(s, receipt.View, "role-view", &view)
		if e != nil {
			return empty, e
		}
		st, e := loadRoleOpen(s, n.Parents[0], 1)
		if e != nil {
			return empty, e
		}
		if _, _, e = falsifier(st.Contract, draft.Falsifier); e != nil {
			return empty, errors.New("worker scenario falsifier is outside the frozen contract")
		}
	}
	return draft, nil
}
