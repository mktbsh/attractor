package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func fixturePlan(t *testing.T, s evidence.Store, suffix string) evidence.Digest {
	t.Helper()
	c := experiment.Contract{
		Schema: 1, Task: "fixture" + suffix, Base: strings.Repeat("a", 40),
		Oracle: experiment.Oracle{Checker: strings.Repeat("b", 64), Environment: strings.Repeat("c", 64), Mode: "trusted-local"},
		Budget: experiment.Budget{TimeoutSeconds: 2, MaxExecutions: 8}, Checks: []experiment.Check{{ID: "one", Required: true, Expected: true, Description: "fixture"}},
		Worlds:     []experiment.World{{ID: "first", Strategy: "first", Baseline: strings.Repeat("d", 40)}, {ID: "second", Strategy: "second", Baseline: strings.Repeat("e", 40)}},
		Hypothesis: experiment.Hypothesis{ID: "fixture", Variable: "var", Outcome: "one", From: strings.Repeat("f", 64), To: strings.Repeat("0", 64), ControlPath: "data", ShamPath: "label", Claim: "fixture", Refutation: "fixture"}}
	exp, e := experiment.Seal(s, c)
	if e != nil {
		t.Fatal(e)
	}
	p := rp.Plan{Schema: 1, Task: "fixture" + suffix, Scope: "contract:" + string(exp), Base: c.Base, Experiment: string(exp), Knowledge: []string{}}
	for _, r := range []rp.Role{"navigator", "theorist", "foresight", "builder", "verifier", "adversary"} {
		p.Assignments = append(p.Assignments, rp.Assignment{Role: r, Principal: "principal-" + string(r), Context: "context-" + string(r), Budget: rp.Budget{Calls: 1, Tokens: 1, Seconds: 1}})
	}
	id, e := rolePut(s, "role-plan", planParents(p), p)
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func roleCall(t *testing.T, s evidence.Store, command string, id evidence.Digest, input string, result any) error {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := []string{command, "-store", s.Dir, "-id", string(id)}
	if input != "" {
		args = append(args, "-input", input)
	}
	e := roleCLI(context.Background(), args, &stdout, &stderr)
	if e == nil && result != nil {
		if e = json.Unmarshal(stdout.Bytes(), result); e != nil {
			t.Fatal(e)
		}
	}
	return e
}
func perform(t *testing.T, s evidence.Store, command string, id evidence.Digest, input string, result any) {
	t.Helper()
	if e := roleCall(t, s, command, id, input, result); e != nil {
		t.Fatal(e)
	}
}
func fileCount(t *testing.T, s evidence.Store) int {
	t.Helper()
	l, e := os.ReadDir(s.Dir)
	if e != nil {
		t.Fatal(e)
	}
	return len(l)
}
func TestRoleAdvanceMatchesExistingOperations(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	plan := fixturePlan(t, s, "one")
	input := filepath.Join(t.TempDir(), "empty.json")
	if e := os.WriteFile(input, []byte(`{"submissions":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	var p roleProgress
	perform(t, s, "progress", plan, "", &p)
	if p.State != "ready-to-open" || p.NextStage != 1 || !reflect.DeepEqual(p.NextRoles, []rp.Role{"navigator"}) {
		t.Fatal(p)
	}
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", plan, "", &o)
	for stage := 1; stage <= 4; stage++ {
		n := fileCount(t, s)
		perform(t, s, "progress", o.Open, "", &p)
		if fileCount(t, s) != n || p.Stage != stage || p.ClosedStages != stage-1 || p.State != "open" {
			t.Fatal("read mutated or misreported selected root", p)
		}
		var a roleAdvance
		perform(t, s, "advance", o.Open, input, &a)
		count := fileCount(t, s)
		var replay roleAdvance
		perform(t, s, "advance", o.Open, input, &replay)
		if !reflect.DeepEqual(a, replay) || fileCount(t, s) != count {
			t.Fatal("retry changed immutable result", a, replay)
		}
		var old struct {
			Close evidence.Digest `json:"close"`
		}
		perform(t, s, "close", o.Open, input, &old)
		if old.Close != a.Close {
			t.Fatal("close mismatch")
		}
		perform(t, s, "progress", a.Close, "", &p)
		if p.ClosedStages != stage {
			t.Fatal(p)
		}
		if stage == 4 {
			if a.Open != "" || a.NextStage != 0 || p.State != "complete" || p.Decision != "inconclusive" {
				t.Fatal(a, p)
			}
			if roleCall(t, s, "open", a.Close, "", nil) == nil {
				t.Fatal("opened terminal stage")
			}
			break
		}
		var expected struct {
			Open evidence.Digest `json:"open"`
		}
		perform(t, s, "open", a.Close, "", &expected)
		if a.Open != expected.Open || a.NextStage != stage+1 || p.State != "closed" {
			t.Fatal(a, p)
		}
		o.Open = a.Open
	}
}
func TestRoleAdvanceInterruptionAndRootMismatch(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	plan := fixturePlan(t, s, "one")
	other := fixturePlan(t, s, "two")
	var o, otherO struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", plan, "", &o)
	perform(t, s, "open", other, "", &otherO)
	st, e := loadRoleOpen(s, o.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	c, parents, e := calculateRoleClose(s, &st, nil)
	if e != nil {
		t.Fatal(e)
	}
	id, e := rolePut(s, "role-close", parents, c)
	if e != nil {
		t.Fatal(e)
	}
	count := fileCount(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	partial, e := advanceAfterClose(ctx, s, st, id, c)
	if !errors.Is(e, context.Canceled) || partial.Close != id || partial.Open != "" || fileCount(t, s) != count {
		t.Fatal(partial, e)
	}
	// Recover from an intentionally saved first step; same input selects
	// exact close/open, no discovery of an unrelated historical branch.
	file := filepath.Join(t.TempDir(), "binding.json")
	if e = os.WriteFile(file, []byte(`{"submissions":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	var recovered roleAdvance
	perform(t, s, "advance", o.Open, file, &recovered)
	if recovered.Close != id || recovered.Open == "" {
		t.Fatal(recovered)
	}
	otherState, e := loadRoleOpen(s, otherO.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	v, e := expectedView(otherState, "navigator")
	if e != nil {
		t.Fatal(e)
	}
	vid, e := rolePut(s, "role-view", []evidence.Digest{otherO.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	sub := rp.Submission{View: string(vid), Role: "navigator", Principal: v.Assignment.Principal, Context: v.Assignment.Context, Reads: []string{}, State: "submitted", Kind: "frame", Statement: "different cohort"}
	subID, e := rolePut(s, "role-submission", []evidence.Digest{vid}, sub)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(map[string]any{"submissions": []evidence.Digest{subID}})
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	count = fileCount(t, s)
	if roleCall(t, s, "advance", o.Open, file, nil) == nil || fileCount(t, s) != count {
		t.Fatal("foreign selection accepted or wrote evidence")
	}
	// A close digest cannot act as open or trigger an implicit transition.
	if roleCall(t, s, "advance", recovered.Close, file, nil) == nil {
		t.Fatal("advanced from closed historical root")
	}
}

func TestTransitionRejectsAmbiguousSelectorsBeforeWriting(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	plan := fixturePlan(t, s, "one")
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", plan, "", &o)
	input := filepath.Join(t.TempDir(), "bindings.json")
	if e := os.WriteFile(input, []byte(`{"submissions":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	prefix := []string{"-store", s.Dir, "-id", string(o.Open)}
	for _, tc := range []struct {
		command string
		extra   []string
	}{
		{"advance", []string{"-input", input, "--id=" + string(plan)}},
		{"advance", []string{"-input", input, "--input=" + input}},
		{"advance", []string{"-input", input, "--store=" + s.Dir}},
		{"advance", []string{"-input", input, "-role", "builder"}},
		{"advance", []string{"-input", input, "--allow", "true"}},
		{"advance", []string{"-input"}},
		{"progress", []string{"--id", string(plan)}},
		{"progress", []string{"-input", input}},
		{"progress", []string{"-result", string(plan)}},
	} {
		count := fileCount(t, s)
		var stdout, stderr bytes.Buffer
		args := append(append([]string{tc.command}, prefix...), tc.extra...)
		if e := roleCLI(context.Background(), args, &stdout, &stderr); e == nil || fileCount(t, s) != count {
			t.Fatalf("ambiguous transition accepted/wrote: %v %v", args, e)
		}
	}
	// The ordinary supported spelling also accepts equals and double dash.
	var out, errOut bytes.Buffer
	if e := roleCLI(context.Background(), []string{"advance", "--store=" + s.Dir, "-id=" + string(o.Open), "--input", input}, &out, &errOut); e != nil {
		t.Fatal(e)
	}
}
