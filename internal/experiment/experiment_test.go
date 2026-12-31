package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ok(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func write(t *testing.T, p, b string) { t.Helper(); ok(t, os.WriteFile(p, []byte(b), 0700)) }
func git(t *testing.T, d string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", d, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false"}, args...)...)
	o, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %v %s", args, e, o)
	}
	return strings.TrimSpace(string(o))
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func setup(t *testing.T) (Contract, Binding, harness.Git, string) {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, filepath.Join(repo, "port"), "80")
	write(t, filepath.Join(repo, "note"), "base")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	base := git(t, repo, "rev-parse", "HEAD")
	ctx := context.Background()
	g := harness.Git{Repo: repo}
	dir := filepath.Join(t.TempDir(), "worlds")
	ok(t, g.Fork(ctx, base, dir, []string{"a", "b"}))
	var worlds []World
	var trials []Trial
	for _, id := range []string{"a", "b"} {
		d := filepath.Join(dir, id)
		write(t, filepath.Join(d, "strategy"), id)
		git(t, d, "add", ".")
		git(t, d, "commit", "-qm", "strategy")
		b := git(t, d, "rev-parse", "HEAD")
		worlds = append(worlds, World{id, id, b})
		write(t, filepath.Join(d, "port"), "443")
		git(t, d, "commit", "-qam", "treatment")
		treat := git(t, d, "rev-parse", "HEAD")
		trials = append(trials, Trial{id, counterfactual.Treatment, treat})
		write(t, filepath.Join(d, "port"), "80")
		git(t, d, "commit", "-qam", "revert")
		trials = append(trials, Trial{id, counterfactual.Revert, git(t, d, "rev-parse", "HEAD")})
		git(t, d, "checkout", "--detach", b)
		write(t, filepath.Join(d, "note"), "sham")
		git(t, d, "commit", "-qam", "sham")
		trials = append(trials, Trial{id, counterfactual.Sham, git(t, d, "rev-parse", "HEAD")})
	}
	script := "#!/bin/sh\nif [ \"$(cat \"$1/port\")\" = 443 ];then printf '{\"value\":true,\"signal\":\"port\"}';else printf '{\"value\":false,\"signal\":\"port\"}';fi\n"
	file := filepath.Join(t.TempDir(), "checker")
	write(t, file, script)
	return Contract{Schema: 1, Task: "fixture", Base: base, Oracle: Oracle{Checker: hash(script), Environment: hash("fixture"), Mode: "trusted-local"}, Budget: Budget{5, 8}, Checks: []Check{{"port", true, true, "port check"}}, Worlds: worlds, Hypothesis: Hypothesis{ID: "port", Variable: "default-port", Outcome: "port", From: hash("80"), To: hash("443"), ControlPath: "port", ShamPath: "note", Claim: "port changes outcome", Refutation: "unexpected outcomes counterexample"}}, Binding{trials}, g, file
}
func TestKernelNoExecutionVerificationAndReproduction(t *testing.T) {
	c, b, g, f := setup(t)
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	if _, e = Run(context.Background(), s, g, id, b, ""); e == nil {
		t.Fatal("unauthorized run")
	}
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	result, e := Run(ctx, s, g, id, b, "")
	ok(t, e)
	r, e := Replay(s, result)
	ok(t, e)
	if r.Verdict.Status != "supported" || r.Executions != 8 {
		t.Fatal(r)
	}
	integrity, e := Inspect(s, result)
	ok(t, e)
	if integrity.Status != "verified-saved-claims" {
		t.Fatal(integrity)
	}
	repro, e := Reproduce(ctx, s, g, result)
	ok(t, e)
	again, e := Replay(s, repro)
	ok(t, e)
	if repro == result || again.Prior != result || again.ChangedObservations != 0 {
		t.Fatal(again)
	}
	write(t, f, "#!/bin/sh\nexit 1\n")
	_, e = Replay(s, result)
	ok(t, e)
	if _, e = Reproduce(ctx, s, g, result); e == nil {
		t.Fatal("changed oracle executed")
	}
}
func TestContractRejectsAmbiguityAndWrongBindings(t *testing.T) {
	c, b, _, _ := setup(t)
	raw, e := json.Marshal(c)
	ok(t, e)
	if _, e = ParseContract(append([]byte(`{"schema":1,`), raw[1:]...)); e == nil {
		t.Fatal("duplicate key accepted")
	}
	b.Trials = append(b.Trials, Trial{"a", counterfactual.Baseline, c.Worlds[1].Baseline})
	if _, e = normalize(c, b); e == nil {
		t.Fatal("baseline substitution")
	}
	c.Budget.MaxExecutions = 7
	if e = c.Validate(); e == nil {
		t.Fatal("unsafe budget")
	}
}
func TestWrongInterventionUnknownNotFailure(t *testing.T) {
	c, b, g, f := setup(t)
	for i, v := range b.Trials {
		if v.World == "a" && v.Arm == counterfactual.Treatment {
			b.Trials[i].Commit = c.Worlds[1].Baseline
		}
	}
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	res, e := Run(ctx, s, g, id, b, "")
	ok(t, e)
	r, e := Replay(s, res)
	ok(t, e)
	if r.Verdict.Status != "inconclusive" || r.Executions != 6 {
		t.Fatal(r)
	}
}
func TestMalformedOutcomeIsUnknown(t *testing.T) {
	c, b, g, f := setup(t)
	body := "#!/bin/sh\nprintf '{\"value\":1,\"signal\":\"bad\"}'\n"
	write(t, f, body)
	c.Oracle.Checker = hash(body)
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	res, e := Run(ctx, s, g, id, b, "")
	ok(t, e)
	r, e := Replay(s, res)
	ok(t, e)
	if r.Verdict.Status != "inconclusive" || r.Trials[0].Checks[0].Reason != "nonboolean-outcome" {
		t.Fatal(r)
	}
}

func TestRehashedInconsistentResultRejected(t *testing.T) {
	c, b, g, f := setup(t)
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	res, e := Run(ctx, s, g, id, b, "")
	ok(t, e)
	var result Result
	_, e = get(s, res, "result", &result)
	ok(t, e)
	for _, tc := range []struct {
		index int
		alter func(*Recorded)
	}{
		{3, func(o *Recorded) { o.Proof.Tree = strings.Repeat("a", 40) }},
		{1, func(o *Recorded) { o.Reason = "unexpected" }},
		{2, func(o *Recorded) { o.Executed = false }},
	} {
		var o Recorded
		_, e = get(s, result.Observations[tc.index], "observation", &o)
		ok(t, e)
		tc.alter(&o)
		bad, e := put(s, "observation", []evidence.Digest{result.Request}, o)
		ok(t, e)
		copyResult := result
		copyResult.Observations = append([]evidence.Digest(nil), result.Observations...)
		copyResult.Observations[tc.index] = bad
		root, e := put(s, "result", append([]evidence.Digest{result.Request, result.Execution}, copyResult.Observations...), copyResult)
		ok(t, e)
		if _, e = Verify(s, root); e == nil {
			t.Fatal("internally inconsistent graph accepted")
		}
	}
}
func TestMandatoryTypedFields(t *testing.T) {
	c, _, _, _ := setup(t)
	raw, e := json.Marshal(c)
	ok(t, e)
	for _, b := range []string{strings.Replace(string(raw), `"required":true,`, "", 1), strings.Replace(string(raw), `"expected":true`, `"expected":null`, 1), strings.Replace(string(raw), `"expected":true`, `"Expected":true`, 1)} {
		if _, e = ParseContract([]byte(b)); e == nil {
			t.Fatal("missing/null/case-aliased field accepted")
		}
	}
}

func TestTreatmentFileModeChangeInvalid(t *testing.T) {
	c, b, g, f := setup(t)
	for i, trial := range b.Trials {
		if trial.World == "a" && trial.Arm == counterfactual.Treatment {
			git(t, g.Repo, "checkout", "--detach", trial.Commit)
			git(t, g.Repo, "update-index", "--chmod=-x", "port")
			git(t, g.Repo, "commit", "-qm", "changed mode")
			b.Trials[i].Commit = git(t, g.Repo, "rev-parse", "HEAD")
		}
	}
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	res, e := Run(ctx, s, g, id, b, "")
	ok(t, e)
	r, e := Replay(s, res)
	ok(t, e)
	if r.Verdict.Status != "inconclusive" || r.Trials[1].Checks[0].Reason != "variable-mode-mismatch" {
		t.Fatal(r)
	}
}
func TestMissingBaselineFailsClosedBeforeEvaluator(t *testing.T) {
	c, b, g, f := setup(t)
	c.Worlds[0].Baseline = strings.Repeat("a", 40)
	s := evidence.Store{Dir: t.TempDir()}
	id, e := Seal(s, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	if _, e = Run(ctx, s, g, id, b, ""); e == nil {
		t.Fatal("unverifiable baseline cohort accepted")
	}
}

func TestNonrootContractRejectedBeforeRun(t *testing.T) {
	c, b, g, f := setup(t)
	s := evidence.Store{Dir: t.TempDir()}
	root, e := put(s, "other", nil, "unexpected parent")
	ok(t, e)
	bad, e := put(s, "contract", []evidence.Digest{root}, c)
	ok(t, e)
	ctx := harness.WithRuntime(context.Background(), harness.Runtime{Checker: f, Allowed: true})
	if _, e = Run(ctx, s, g, bad, b, ""); e == nil {
		t.Fatal("nonroot contract executed")
	}
}
