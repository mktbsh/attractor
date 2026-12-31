package concept

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
)

func must[T any](t *testing.T, value T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func save(t *testing.T, s evidence.Store, k string, parents []evidence.Digest, v any) evidence.Digest {
	t.Helper()
	id, err := put(s, k, parents, v)
	return must(t, id, err)
}

// A typed, structurally valid result with *zero* executed observations. All
// claims in this local unit fixture are unknown: approval may still record an
// explicit editorial decision, but cannot manufacture support or evidence.
func unknownResult(t *testing.T, s evidence.Store) evidence.Digest {
	t.Helper()
	c := experiment.Contract{Schema: 1, Task: "fixture", Base: strings.Repeat("0", 40),
		Oracle: experiment.Oracle{Checker: strings.Repeat("1", 64), Environment: strings.Repeat("2", 64), Mode: "trusted-local"},
		Budget: experiment.Budget{TimeoutSeconds: 1, MaxExecutions: 8}, Checks: []experiment.Check{{ID: "latency", Required: true, Expected: true, Description: "fixture check"}},
		Worlds:     []experiment.World{{ID: "a", Strategy: "a", Baseline: strings.Repeat("3", 40)}, {ID: "b", Strategy: "b", Baseline: strings.Repeat("4", 40)}},
		Hypothesis: experiment.Hypothesis{ID: "hyp", Variable: "var", Outcome: "latency", From: strings.Repeat("5", 64), To: strings.Repeat("6", 64), ControlPath: "p", ShamPath: "q", Claim: "fixture", Refutation: "fixture"}}
	cid, err := experiment.Seal(s, c)
	must(t, cid, err)
	var b experiment.Binding
	for _, w := range c.Worlds {
		for _, arm := range []counterfactual.Arm{counterfactual.Baseline, counterfactual.Treatment, counterfactual.Sham, counterfactual.Revert} {
			tr := experiment.Trial{World: w.ID, Arm: arm}
			if arm == counterfactual.Baseline {
				tr.Commit = w.Baseline
			}
			b.Trials = append(b.Trials, tr)
		}
	}
	rid := save(t, s, "request", []evidence.Digest{cid}, experiment.Request{Attempt: strings.Repeat("7", 32), Contract: cid, Binding: b})
	ex := save(t, s, "execution", []evidence.Digest{rid}, experiment.Execution{Source: "operator-authorized-executable", Oracle: c.Oracle, Started: "2020-01-01T00:00:00Z", Finished: "2020-01-01T00:00:00Z"})
	rr := experiment.Result{Request: rid, Execution: ex}
	for _, tr := range b.Trials {
		o := experiment.Recorded{Proof: experiment.TrialProof{Trial: tr, Reason: "unavailable"}, Check: "latency", Reason: "unavailable", Status: counterfactual.Unknown}
		rr.Observations = append(rr.Observations, save(t, s, "observation", []evidence.Digest{rid}, o))
	}
	return save(t, s, "result", append([]evidence.Digest{rid, ex}, rr.Observations...), rr)
}

func setupProposal(t *testing.T) (evidence.Store, Proposal, evidence.Digest, evidence.Digest) {
	t.Helper()
	s := evidence.Store{Dir: t.TempDir()}
	p := Proposal{Concept: sample(), Evidence: unknownResult(t, s), Rationale: "hypothesis for this scope"}
	result, e := experiment.Replay(s, p.Evidence)
	if e != nil {
		t.Fatal(e)
	}
	p.Concept.Scope = "contract:" + string(result.Contract)
	pid, err := Propose(s, p)
	must(t, pid, err)
	a, err := Approve(s, pid, "reviewer", true)
	must(t, a, err)
	return s, p, pid, a
}

func TestImmutableForkedRegistry(t *testing.T) {
	s, p, first, active := setupProposal(t)
	oldConcept := p.Concept
	if _, err := Approve(s, first, "reviewer", false); err == nil {
		t.Fatal("nonexplicit approval")
	}
	if _, err := Approve(s, first, " ", true); err == nil {
		t.Fatal("blank operator approval")
	}
	if _, err := Resolve(s, first); err == nil {
		t.Fatal("proposal activated implicitly")
	}
	if _, err := Resolve(s, p.Evidence); err == nil {
		t.Fatal("result resolved as concept")
	}
	check := func(id evidence.Digest, want Concept) {
		t.Helper()
		c, err := Resolve(s, id)
		if err != nil || !reflect.DeepEqual(want, c) {
			t.Fatal(id, c, err)
		}
	}
	p.Previous = active
	p.Concept.Version++
	var branches []evidence.Digest
	for _, definition := range []string{"revised definition A", "revised definition B"} {
		p.Concept.Definition = definition
		pid, err := Propose(s, p)
		must(t, pid, err)
		a, err := Approve(s, pid, "reviewer", true)
		must(t, a, err)
		branches = append(branches, a)
		check(a, p.Concept)
	}
	if branches[0] == branches[1] {
		t.Fatal("branches collapsed")
	}
	p.Concept.Definition = "revised definition A"
	check(branches[0], p.Concept)
	check(active, oldConcept)
}

func TestRejectFalseLineage(t *testing.T) {
	s, p, first, active := setupProposal(t)
	ref := func(pid evidence.Digest) evidence.Digest {
		return save(t, s, approvalKind, []evidence.Digest{pid}, Approval{Proposal: pid, Operator: "r", Decision: approved})
	}
	for name, change := range map[string]func(*Proposal){
		"v1-with-previous":     func(p *Proposal) { p.Previous = active },
		"orphan-v2":            func(p *Proposal) { p.Concept.Version = 2 },
		"version-skip":         func(p *Proposal) { p.Previous = active; p.Concept.Version = 3 },
		"other-id":             func(p *Proposal) { p.Previous = active; p.Concept.Version = 2; p.Concept.ID = "other" },
		"proposal-as-previous": func(p *Proposal) { p.Previous = first; p.Concept.Version = 2 },
		"not-result":           func(p *Proposal) { p.Evidence = first },
		"invalid-result":       func(p *Proposal) { p.Evidence = save(t, s, "result", nil, map[string]any{}) },
		"unknown-evidence":     func(p *Proposal) { p.Evidence = evidence.Digest(strings.Repeat("f", 64)) },
	} {
		t.Run(name, func(t *testing.T) {
			altered := p
			change(&altered)
			if _, err := Propose(s, altered); err == nil {
				t.Fatal("accepted bad lineage")
			}
			if name == "unknown-evidence" {
				return
			} // Store rejects dangling parents on write.
			forged := save(t, s, proposalKind, parents(altered), altered)
			if _, err := Approve(s, forged, "r", true); err == nil {
				t.Fatal("approved bad lineage")
			}
			if _, err := Resolve(s, ref(forged)); err == nil {
				t.Fatal("resolved bad lineage")
			}
		})
	}
	p.Previous = active
	p.Concept.Version = 2
	noPrev := save(t, s, proposalKind, []evidence.Digest{p.Evidence}, p)
	wrongOrder := save(t, s, proposalKind, []evidence.Digest{p.Evidence, active}, p)
	ancestor := ref(noPrev)
	p.Previous = ancestor
	p.Concept.Version = 3
	grandchild := ref(save(t, s, proposalKind, parents(p), p))
	for _, bad := range []evidence.Digest{
		ancestor, grandchild, ref(wrongOrder), save(t, s, approvalKind, []evidence.Digest{p.Evidence}, Approval{first, "r", approved}),
		save(t, s, approvalKind, []evidence.Digest{first, p.Evidence}, Approval{first, "r", approved}),
		save(t, s, approvalKind, []evidence.Digest{first}, Approval{first, "r", "pending"}),
		save(t, s, approvalKind, []evidence.Digest{first}, Approval{first, " ", approved}),
	} {
		if _, err := Resolve(s, bad); err == nil {
			t.Fatal("resolved inconsistent approval", bad)
		}
	}
}

func TestRejectNoncanonicalTypedRecordsAndTampering(t *testing.T) {
	s, p, first, active := setupProposal(t)
	n, err := s.Get(first)
	must(t, n, err)
	for _, altered := range []string{
		strings.Replace(string(n.Payload), "\"scope\":", "\"Scope\":", 1),
		strings.Replace(string(n.Payload), "\"op\":", "\"extra\":0,\"op\":", 1),
		strings.Replace(string(n.Payload), "\"rationale\":", "\"previous\":null,\"rationale\":", 1),
	} {
		fake, err := s.Put(evidence.Node{Schema: 1, Kind: proposalKind, Parents: n.Parents, Payload: json.RawMessage(altered)})
		must(t, fake, err)
		if _, err := Approve(s, fake, "r", true); err == nil {
			t.Fatal("accepted altered payload", altered)
		}
	}
	if err := os.WriteFile(filepath.Join(s.Dir, string(p.Evidence)+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(s, active); err == nil {
		t.Fatal("corrupt ancestor accepted")
	}
	if _, err := Approve(s, first, "r", true); err == nil {
		t.Fatal("corrupt ancestor approved")
	}
}

func TestRegistryRejectsWrongEvidenceScope(t *testing.T) {
	s, p, _, _ := setupProposal(t)
	p.Concept.Scope = "contract:" + strings.Repeat("a", 64)
	if _, e := Propose(s, p); e == nil {
		t.Fatal("unrelated scope proposed")
	}
	forged := save(t, s, proposalKind, parents(p), p)
	if _, e := Approve(s, forged, "reviewer", true); e == nil {
		t.Fatal("unrelated scope approved")
	}
}
