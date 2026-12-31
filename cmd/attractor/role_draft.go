package main

import (
	"errors"
	"reflect"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// Draft copies only frozen assignment fields from the exact verified view.
// It is a deliberately unsubmitable typed JSON form, not a declaration of
// outcome, read disclosure, cost, judgment or actor identity.
func roleSubmissionDraft(s evidence.Store, id evidence.Digest) (rp.Submission, error) {
	var draft rp.Submission
	var v rp.View
	n, e := roleGet(s, id, "role-view", &v)
	if e != nil {
		return draft, e
	}
	if len(n.Parents) != 1 {
		return draft, errors.New("draft view must have exact open parent")
	}
	st, e := loadRoleOpen(s, n.Parents[0], 1)
	if e != nil {
		return draft, e
	}
	expected, e := expectedView(st, v.Assignment.Role)
	if e != nil {
		return draft, e
	}
	if !reflect.DeepEqual(v, expected) {
		return draft, errors.New("draft view does not match selected immutable stage")
	}
	kinds := map[rp.Role]string{"navigator": "frame", "theorist": "hypothesis", "foresight": "scenario", "builder": "artifact", "verifier": "observation", "adversary": "challenge"}
	draft = rp.Submission{View: string(id), Role: v.Assignment.Role, Principal: v.Assignment.Principal, Context: v.Assignment.Context, State: "draft", Kind: kinds[v.Assignment.Role]}
	if draft.Role == "verifier" || draft.Role == "adversary" {
		if b, ok := st.Submissions["builder"]; ok && eligible(st.Assessments["builder"]) {
			draft.Commit = b.Commit
		}
	}
	return draft, nil
}
