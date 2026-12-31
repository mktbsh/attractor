package main

import (
	"encoding/json"
	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/experiment"
)

func TestRoleJudgmentIsUnambiguousAndFailureDominant(t *testing.T) {
	c := experiment.Contract{Checks: []experiment.Check{{ID: "first", Required: true}, {ID: "second", Required: true}, {ID: "supplemental", Required: false}}}
	trial := experiment.Trial{Commit: "candidate"}
	for _, tc := range []struct {
		name, a, b, want string
		duplicate        bool
	}{
		{"both pass", "pass", "pass", "pass", false},
		{"missing required", "pass", "unknown", "unknown", false},
		{"known failure despite later missing", "fail", "unknown", "fail", false},
		{"known failure despite earlier missing", "unknown", "fail", "fail", false},
		{"ambiguous assignment", "pass", "pass", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := experiment.TrialSummary{Trial: trial, Checks: []experiment.Recorded{{Check: "first", Status: counterfactual.Status(tc.a)}, {Check: "second", Status: counterfactual.Status(tc.b)}, {Check: "supplemental", Status: "fail"}}}
			r := experiment.Summary{Trials: []experiment.TrialSummary{ts}}
			if tc.duplicate {
				r.Trials = append(r.Trials, ts)
			}
			got, _, ok := judgment(c, r, trial.Commit)
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("got %q %t want %q", got, ok, tc.want)
			}
		})
	}
}

func TestImportedBuilderCannotRepeatBase(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	base := strings.Repeat("a", 40)
	zero := strings.Repeat("b", 64)
	st := roleState{PlanID: evidence.Digest(zero), Open: roleOpen{Stage: 3, Previous: evidence.Digest(strings.Repeat("c", 64))}, Plan: rp.Plan{
		Schema: 1, Task: "task", Scope: "contract:" + zero, Base: base, Experiment: zero, Knowledge: []string{},
	}}
	for _, role := range []rp.Role{"navigator", "theorist", "foresight", "builder", "verifier", "adversary"} {
		st.Plan.Assignments = append(st.Plan.Assignments, rp.Assignment{Role: role, Principal: "principal-" + string(role), Context: "context-" + string(role), Budget: rp.Budget{Calls: 1, Tokens: 100, Seconds: 1}})
	}
	open, e := s.Put(evidence.Node{Schema: 1, Kind: "fixture-open", Payload: json.RawMessage("null")})
	if e != nil {
		t.Fatal(e)
	}
	st.OpenID = open
	v, e := expectedView(st, "builder")
	if e != nil {
		t.Fatal(e)
	}
	vid, e := rolePut(s, "role-view", []evidence.Digest{open}, v)
	if e != nil {
		t.Fatal(e)
	}
	sub := rp.Submission{View: string(vid), Role: "builder", Principal: "principal-builder", Context: "context-builder", Reads: []string{}, State: "submitted", Kind: "artifact", Statement: "imported forged candidate", Commit: base}
	sid, e := rolePut(s, "role-submission", []evidence.Digest{vid}, sub)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = readRoleSubmission(s, st, sid); e == nil || !strings.Contains(e.Error(), "strict descendant") {
		t.Fatalf("base repeat accepted offline: %v", e)
	}
}
