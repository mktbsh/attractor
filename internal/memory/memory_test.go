package memory

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/concept"
	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
)

func save(t *testing.T, s evidence.Store, kind string, parents []evidence.Digest, payload any) evidence.Digest {
	t.Helper()
	id, err := put(s, kind, parents, payload)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Synthetic typed receipts, never real execution. Most fixtures have no
// measured values; the refuted case records one passing baseline.
func result(t *testing.T, s evidence.Store, task string, refuted bool) (evidence.Digest, string) {
	t.Helper()
	c := experiment.Contract{Schema: 1, Task: task, Base: strings.Repeat("0", 40),
		Oracle: experiment.Oracle{Checker: strings.Repeat("1", 64), Environment: strings.Repeat("2", 64), Mode: "trusted-local"},
		Budget: experiment.Budget{TimeoutSeconds: 1, MaxExecutions: 8}, Checks: []experiment.Check{{ID: "check", Required: true, Expected: true, Description: "fixture"}},
		Worlds:     []experiment.World{{ID: "a", Strategy: "a", Baseline: strings.Repeat("3", 40)}, {ID: "b", Strategy: "b", Baseline: strings.Repeat("4", 40)}},
		Hypothesis: experiment.Hypothesis{ID: "hyp", Variable: "var", Outcome: "check", From: strings.Repeat("5", 64), To: strings.Repeat("6", 64), ControlPath: "control", ShamPath: "sham", Claim: "fixture", Refutation: "fixture"}}
	cid, err := experiment.Seal(s, c)
	if err != nil {
		t.Fatal(err)
	}
	var b experiment.Binding
	for _, w := range c.Worlds {
		for _, a := range []counterfactual.Arm{counterfactual.Baseline, counterfactual.Treatment, counterfactual.Sham, counterfactual.Revert} {
			tr := experiment.Trial{World: w.ID, Arm: a}
			if a == counterfactual.Baseline {
				tr.Commit = w.Baseline
			}
			b.Trials = append(b.Trials, tr)
		}
	}
	request := save(t, s, "request", []evidence.Digest{cid}, experiment.Request{Contract: cid, Attempt: strings.Repeat("7", 32), Binding: b})
	ex := experiment.Execution{Source: "operator-authorized-executable", Oracle: c.Oracle, Started: "2020-01-01T00:00:00Z", Finished: "2020-01-01T00:00:00Z"}
	r := experiment.Result{Request: request}
	for i, tr := range b.Trials {
		o := experiment.Recorded{Proof: experiment.TrialProof{Trial: tr, Reason: "unavailable"}, Check: "check", Reason: "unavailable", Status: counterfactual.Unknown}
		if refuted && i == 0 {
			o = experiment.Recorded{Proof: experiment.TrialProof{Trial: tr, Valid: true, Tree: strings.Repeat("8", 40)}, Check: "check", Executed: true, Status: counterfactual.Pass, ValueSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("true")))}
			ex.Executions++
		}
		r.Observations = append(r.Observations, save(t, s, "observation", []evidence.Digest{request}, o))
	}
	r.Execution = save(t, s, "execution", []evidence.Digest{request}, ex)
	id := save(t, s, "result", append([]evidence.Digest{request, r.Execution}, r.Observations...), r)
	summary, err := experiment.Verify(s, id)
	if err != nil {
		t.Fatal(err)
	}
	want := "inconclusive"
	if refuted {
		want = "refuted"
	}
	if summary.Verdict.Status != want {
		t.Fatalf("fixture verdict %s, want %s", summary.Verdict.Status, want)
	}
	return id, "contract:" + string(cid)
}

func proposal(t *testing.T, s evidence.Store, task string, refuted bool) Proposal {
	t.Helper()
	id, scope := result(t, s, task, refuted)
	return Proposal{Entry: Entry{ID: "check-review", Version: 1, Scope: scope, Statement: "Look for this outcome on the next run.", Limitations: "Applies only to this contract, not causal evidence."}, Evidence: id, Author: "writer", Rationale: "Preserve an editorial observation."}
}

func linkConcept(t *testing.T, s evidence.Store, p Proposal) (evidence.Digest, evidence.Digest) {
	t.Helper()
	pred := concept.Predicate{Op: "eq", Fact: "check", Value: "true"}
	c := concept.Concept{ID: "outcome", Version: 1, Scope: p.Entry.Scope, Definition: "Fixture", Applicability: pred, Support: pred, Refute: pred}
	id, err := concept.Propose(s, concept.Proposal{Concept: c, Evidence: p.Evidence, Rationale: "Fixture"})
	if err != nil {
		t.Fatal(err)
	}
	approval, err := concept.Approve(s, id, "concept-reviewer", true)
	if err != nil {
		t.Fatal(err)
	}
	return id, approval
}

func approve(t *testing.T, s evidence.Store, p Proposal) (evidence.Digest, evidence.Digest) {
	t.Helper()
	id, err := Propose(s, p)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Approve(s, id, "reviewer", true)
	if err != nil {
		t.Fatal(err)
	}
	return id, a
}

func chosen(t *testing.T, s evidence.Store, a evidence.Digest, want Entry) {
	t.Helper()
	got, err := Resolve(s, a)
	if err != nil || got != want {
		t.Fatalf("resolved %+v; want %+v; err %v", got, want, err)
	}
}

func TestExplicitApprovalAndForks(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	p := proposal(t, s, "fork", false)
	pid, root := approve(t, s, p)
	for _, id := range []evidence.Digest{pid, p.Evidence} {
		if _, err := Resolve(s, id); err == nil {
			t.Fatal("resolved an unapproved note")
		}
	}
	for _, tc := range []struct {
		operator string
		explicit bool
	}{{"reviewer", false}, {"writer", true}, {" WRITER ", true}, {" ", true}, {strings.Repeat("r", 257), true}, {string([]byte{0xff}), true}} {
		if _, err := Approve(s, pid, tc.operator, tc.explicit); err == nil {
			t.Fatal("invalid approval", tc)
		}
	}
	q := p
	q.Previous = root
	q.Entry.Version = 2
	_, q.Concept = linkConcept(t, s, p)
	q.Entry.Statement = "Fork A"
	id, a := approve(t, s, q)
	n, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(n.Parents, []evidence.Digest{root, p.Evidence, q.Concept}) {
		t.Fatalf("unexpected parent order: %s", n.Parents)
	}
	old := q.Entry
	q.Entry.Statement = "Fork B"
	_, b := approve(t, s, q)
	if a == b {
		t.Fatal("forks collapsed")
	}
	chosen(t, s, b, q.Entry)
	chosen(t, s, a, old)
	chosen(t, s, root, p.Entry)
}

func TestRefutedResultIsStillAReviewableNote(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	p := proposal(t, s, "refuted", true)
	_, a := approve(t, s, p)
	chosen(t, s, a, p.Entry)
	r, err := experiment.Verify(s, p.Evidence)
	if err != nil || r.Verdict.Status != "refuted" {
		t.Fatal("approval changed verdict", r.Verdict, err)
	}
}

func fakeApproval(t *testing.T, s evidence.Store, id evidence.Digest, label string) evidence.Digest {
	t.Helper()
	return save(t, s, approvalKind, []evidence.Digest{id}, Approval{id, label, approved})
}

func TestRehashedInconsistentHistories(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	p := proposal(t, s, "a", false)
	pid, active := approve(t, s, p)
	other := proposal(t, s, "b", false)
	pendingConcept, _ := linkConcept(t, s, p)
	_, wrongConcept := linkConcept(t, s, other)
	self := fakeApproval(t, s, pid, p.Author)
	badResult := save(t, s, "result", nil, map[string]string{})
	for name, change := range map[string]func(*Proposal){
		"v1-with-parent":                  func(q *Proposal) { q.Previous = active },
		"orphan":                          func(q *Proposal) { q.Entry.Version = 2 },
		"skip":                            func(q *Proposal) { q.Entry.Version = 3; q.Previous = active },
		"changed-id":                      func(q *Proposal) { q.Entry.ID = "other"; q.Entry.Version = 2; q.Previous = active },
		"changed-scope-with-valid-result": func(q *Proposal) { *q = other; q.Entry.Version = 2; q.Previous = active },
		"mismatched-scope":                func(q *Proposal) { q.Entry.Scope = other.Entry.Scope },
		"previous-pending":                func(q *Proposal) { q.Previous = pid; q.Entry.Version = 2 },
		"self-reviewed-ancestor":          func(q *Proposal) { q.Previous = self; q.Entry.Version = 2 },
		"result-wrong-kind":               func(q *Proposal) { q.Evidence = pid },
		"result-incomplete":               func(q *Proposal) { q.Evidence = badResult },
		"concept-wrong-kind":              func(q *Proposal) { q.Concept = active },
		"concept-pending":                 func(q *Proposal) { q.Concept = pendingConcept },
		"concept-wrong-scope":             func(q *Proposal) { q.Concept = wrongConcept },
		"blank-limitations":               func(q *Proposal) { q.Entry.Limitations = " \t " },
		"oversize-statement":              func(q *Proposal) { q.Entry.Statement = strings.Repeat("a", 4097) },
		"blank-author":                    func(q *Proposal) { q.Author = " " },
		"oversize-rationale":              func(q *Proposal) { q.Rationale = strings.Repeat("a", 4097) },
		"invalid-slug":                    func(q *Proposal) { q.Entry.ID = "Other-ID" },
	} {
		t.Run(name, func(t *testing.T) {
			q := p
			change(&q)
			if _, err := Propose(s, q); err == nil {
				t.Fatal("proposed inconsistent history")
			}
			id := save(t, s, proposalKind, parents(q), q)
			if _, err := Approve(s, id, "reviewer", true); err == nil {
				t.Fatal("approved imported invalid proposal")
			}
			if _, err := Resolve(s, fakeApproval(t, s, id, "reviewer")); err == nil {
				t.Fatal("resolved imported invalid approval")
			}
		})
	}
	for _, missing := range []evidence.Digest{"", evidence.Digest(strings.Repeat("f", 64))} {
		q := p
		q.Evidence = missing
		if _, err := Propose(s, q); err == nil {
			t.Fatal("accepted missing evidence")
		}
	}
}

func TestStrictTypedPayloadAndEdges(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	p := proposal(t, s, "shapes", false)
	pid, active := approve(t, s, p)
	_, p.Concept = linkConcept(t, s, p)
	p.Entry.Version++
	p.Previous = active
	qid := save(t, s, proposalKind, []evidence.Digest{p.Evidence, p.Previous, p.Concept}, p)
	if _, err := Approve(s, qid, "reviewer", true); err == nil {
		t.Fatal("approved wrong edge order")
	}
	qid = save(t, s, proposalKind, []evidence.Digest{p.Previous, p.Evidence}, p)
	if _, err := Resolve(s, fakeApproval(t, s, qid, "reviewer")); err == nil {
		t.Fatal("resolved uncommitted concept edge")
	}
	ap := Approval{pid, "reviewer", approved}
	for _, edges := range [][]evidence.Digest{nil, {p.Evidence}, {pid, p.Evidence}} {
		if _, err := Resolve(s, save(t, s, approvalKind, edges, ap)); err == nil {
			t.Fatal("wrong approval edges")
		}
	}
	for _, bad := range []Approval{{pid, "reviewer", "pending"}, {pid, "", approved}, {pid, p.Author, approved}} {
		if _, err := Resolve(s, save(t, s, approvalKind, []evidence.Digest{pid}, bad)); err == nil {
			t.Fatal("bad approval fields")
		}
	}
	n, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{`"concept":"",`, ""}, {`"previous":""`, `"previous":null`}, {`"version":1`, `"Version":1`}, {`"id":`, `"extra":true,"id":`}} {
		raw := strings.Replace(string(n.Payload), pair[0], pair[1], 1)
		if raw == string(n.Payload) {
			t.Fatal("unchanged fixture", pair)
		}
		id := save(t, s, proposalKind, n.Parents, json.RawMessage(raw))
		if _, err := Approve(s, id, "reviewer", true); err == nil {
			t.Fatal("approved altered shape", pair)
		}
		if _, err := Resolve(s, fakeApproval(t, s, id, "reviewer")); err == nil {
			t.Fatal("resolved altered shape", pair)
		}
	}
	n, err = s.Get(active)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(string(n.Payload), `"operator":`, `"Operator":`, 1)
	if _, err := Resolve(s, save(t, s, approvalKind, n.Parents, json.RawMessage(raw))); err == nil {
		t.Fatal("resolved altered approval shape")
	}
	if err := os.WriteFile(filepath.Join(s.Dir, string(p.Evidence)+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(s, active); err == nil {
		t.Fatal("resolved corrupt ancestor")
	}
	if _, err := Approve(s, pid, "reviewer", true); err == nil {
		t.Fatal("approved corrupt ancestor")
	}
}
