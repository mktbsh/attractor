package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func TestDraftIsReadOnlyAndNotImplicitlySubmitable(t *testing.T) {
	s := evidence.Store{Dir: filepath.Join("..", "..", "dogfood", "roles", "retrospective", "store")}
	// Existing actual selected role graph, use a disposable copy for tests.
	tmp := evidence.Store{Dir: t.TempDir()}
	files, e := os.ReadDir(s.Dir)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		b, e := os.ReadFile(filepath.Join(s.Dir, f.Name()))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(tmp.Dir, f.Name()), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	s = tmp
	final := evidence.Digest("f18efea6afba68e0d3462308e8820fbaee410a065f54cd32c431c1c31756e063")
	st, _, e := loadRoleClose(s, final, 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, role := range []rp.Role{"navigator", "builder", "verifier", "adversary"} {
		t.Run(string(role), func(t *testing.T) {
			old := st.Submissions[role]
			root := evidence.Digest(old.View)
			n := fileCount(t, s)
			var draft rp.Submission
			perform(t, s, "draft", root, "", &draft)
			if fileCount(t, s) != n || draft.View != old.View || draft.Role != old.Role || draft.Principal != old.Principal || draft.Context != old.Context || draft.Kind != old.Kind || draft.State != "draft" || draft.Reads != nil || draft.Statement != "" || draft.Judgment != "" || draft.Evidence != "" || draft.Usage != (rp.Usage{}) {
				t.Fatal(draft)
			}
			if (role == "verifier" || role == "adversary") && draft.Commit != old.Commit {
				t.Fatal("review target not bound")
			}
			if role != "verifier" && role != "adversary" && draft.Commit != "" {
				t.Fatal("unobserved commit filled")
			}
			var view rp.View
			node, e := roleGet(s, root, "role-view", &view)
			if e != nil {
				t.Fatal(e)
			}
			stage, e := loadRoleOpen(s, node.Parents[0], 1)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = assessSubmission(s, stage, draft); e == nil {
				t.Fatal("unedited draft accepted")
			}
			draft.State = "submitted"
			if _, e = assessSubmission(s, stage, draft); e == nil {
				t.Fatal("empty role fields accepted")
			}
			// Completing only actual operator fields reconstructs original typed
			// submission exactly. No new usage or evidence inference.
			draft.Reads = old.Reads
			draft.Statement = old.Statement
			draft.Commit = old.Commit
			draft.Evidence = old.Evidence
			draft.Judgment = old.Judgment
			draft.Falsifier = old.Falsifier
			draft.Horizon = old.Horizon
			draft.Usage = old.Usage
			if !reflect.DeepEqual(draft, old) {
				t.Fatal("completed draft differs")
			}
			got, e := assessSubmission(s, stage, draft)
			if e != nil || !reflect.DeepEqual(got, st.Assessments[role]) {
				t.Fatal(got, e)
			}
		})
	}
}
func TestDraftRejectsForgedViewAndWrongRoot(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	plan := fixturePlan(t, s, "draft")
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", plan, "", &o)
	if roleCall(t, s, "draft", plan, "", nil) == nil || roleCall(t, s, "draft", o.Open, "", nil) == nil {
		t.Fatal("non-view accepted")
	}
	st, e := loadRoleOpen(s, o.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	v, e := expectedView(st, "navigator")
	if e != nil {
		t.Fatal(e)
	}
	v.Assignment.Principal = "fake-other-principal"
	forged, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	if roleCall(t, s, "draft", forged, "", nil) == nil {
		t.Fatal("forged projection accepted")
	}
	v, e = expectedView(st, "navigator")
	if e != nil {
		t.Fatal(e)
	}
	good, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	draft, e := roleSubmissionDraft(s, good)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(draft)
	if e != nil {
		t.Fatal(e)
	}
	input := filepath.Join(t.TempDir(), "draft.json")
	if e = os.WriteFile(input, raw, 0600); e != nil {
		t.Fatal(e)
	}
	count := fileCount(t, s)
	if roleCall(t, s, "submit", o.Open, input, nil) == nil || fileCount(t, s) != count {
		t.Fatal("draft submission wrote evidence")
	}
	// Strict selector validation on direct CLI.
	if e := validateTransitionFlags("draft", []string{"-store", s.Dir, "-id", string(good), "-input", input}); e == nil {
		t.Fatal("draft accepted irrelevant input")
	}
}
