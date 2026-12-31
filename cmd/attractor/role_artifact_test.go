package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	"github.com/mktbsh/attractor/internal/harness"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func TestArtifactReceiptRejectsInconsistentSavedClaims(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	root, e := s.Put(evidence.Node{Schema: 1, Kind: "fixture", Payload: json.RawMessage("null")})
	if e != nil {
		t.Fatal(e)
	}
	commit := strings.Repeat("b", 40)
	c := experiment.Contract{Checks: []experiment.Check{{ID: "one", Required: true, Expected: true}, {ID: "two", Required: true, Expected: false}}, Oracle: experiment.Oracle{Checker: strings.Repeat("d", 64)}, Budget: experiment.Budget{MaxExecutions: 16}}
	st := roleState{OpenID: root, Open: roleOpen{Stage: 4, Previous: root}, Plan: rp.Plan{Base: strings.Repeat("a", 40), Experiment: string(root)}, Contract: c, IDs: map[rp.Role]evidence.Digest{"builder": root}, Submissions: map[rp.Role]rp.Submission{"builder": {Commit: commit}}, Assessments: map[rp.Role]rp.Assessment{"builder": {State: "submitted", Budget: "within-declared-limit"}}}
	baseline := artifactRequest{Open: root, Close: root, Builder: root, Contract: root, Commit: commit, Tree: strings.Repeat("c", 40), Oracle: c.Oracle, Nonce: strings.Repeat("0", 32), Started: "2020-01-01T01:00:00Z"}
	pass := func() artifactReceipt {
		return artifactReceipt{Finished: "2020-01-01T01:00:01Z", Executions: 2, Checks: []experiment.CheckObservation{
			{Check: "one", Status: "pass", ValueSHA256: workerDigest([]byte("true")), Executed: true},
			{Check: "two", Status: "pass", ValueSHA256: workerDigest([]byte("false")), Executed: true},
		}}
	}
	verify := func(req artifactRequest, r artifactReceipt, wantError bool, judgment string) {
		t.Helper()
		request, e := rolePut(s, artifactRequestKind, []evidence.Digest{root}, req)
		if e != nil {
			t.Fatal(e)
		}
		r.Request = request
		id, e := rolePut(s, artifactResultKind, []evidence.Digest{request}, r)
		if e != nil {
			t.Fatal(e)
		}
		rows, _, e := readArtifactReceipt(s, st, id)
		if wantError {
			if e == nil {
				t.Fatal("accepted inconsistent rehashed claim")
			}
		} else if e != nil || requiredJudgment(c, rows.Checks) != judgment {
			t.Fatal(rows, e)
		}
	}
	verify(baseline, pass(), false, "pass")
	for name, edit := range map[string]func(*artifactRequest){
		"wrong open":                func(r *artifactRequest) { r.Open = "" },
		"wrong selected close":      func(r *artifactRequest) { r.Close = "" },
		"wrong builder declaration": func(r *artifactRequest) { r.Builder = "" },
		"wrong contract":            func(r *artifactRequest) { r.Contract = "" },
		"wrong commit":              func(r *artifactRequest) { r.Commit = strings.Repeat("a", 40) },
		"invalid tree":              func(r *artifactRequest) { r.Tree = "a" },
		"wrong checker":             func(r *artifactRequest) { r.Oracle.Checker = strings.Repeat("0", 64) },
		"invalid nonce":             func(r *artifactRequest) { r.Nonce = strings.Repeat("a", 64) },
		"invalid start":             func(r *artifactRequest) { r.Started = "tomorrow" },
	} {
		t.Run(name, func(t *testing.T) {
			req := baseline
			edit(&req)
			verify(req, pass(), true, "")
		})
	}
	for name, edit := range map[string]func(*artifactReceipt){
		"missing check":              func(r *artifactReceipt) { r.Checks = r.Checks[:1] },
		"wrong check":                func(r *artifactReceipt) { r.Checks[1].Check = "one" },
		"wrong expectation":          func(r *artifactReceipt) { r.Checks[0].ValueSHA256 = workerDigest([]byte("false")) },
		"fabricated unexecuted pass": func(r *artifactReceipt) { r.Checks[0].Executed = false },
		"unknown measured value":     func(r *artifactReceipt) { r.Checks[0].Status = "unknown"; r.Checks[0].Reason = "unknown" },
		"missing reason":             func(r *artifactReceipt) { r.Checks[0].Status = "unknown"; r.Checks[0].ValueSHA256 = "" },
		"out of order facts": func(r *artifactReceipt) {
			r.Checks[0].Facts = []harness.Fact{{ID: "z", Value: "v"}, {ID: "a", Value: "v"}}
		},
		"attempt count underreport": func(r *artifactReceipt) { r.Executions = 1 },
		"resuming stopped": func(r *artifactReceipt) {
			r.Checks[0] = experiment.CheckObservation{Check: "one", Status: "unknown", Reason: "execution-deadline"}
			r.Executions = 1
		},
		"reversed finish": func(r *artifactReceipt) { r.Finished = "2020-01-01T00:00:59Z" },
	} {
		t.Run(name, func(t *testing.T) {
			r := pass()
			edit(&r)
			verify(baseline, r, true, "")
		})
	}
	unknown := pass()
	unknown.Executions = 1
	unknown.Checks[1] = experiment.CheckObservation{Check: "two", Status: "unknown", Reason: "execution-deadline"}
	verify(baseline, unknown, false, "unknown")
	unknown.Checks[0] = experiment.CheckObservation{Check: "one", Status: "fail", Reason: "measured", ValueSHA256: workerDigest([]byte("false")), Executed: true}
	verify(baseline, unknown, false, "fail")
	unknown.Checks[0] = experiment.CheckObservation{Check: "one", Status: "unknown", Reason: "evaluator-exit", Executed: true}
	verify(baseline, unknown, false, "unknown")
}

func TestArtifactFlagsExplicitAndUnique(t *testing.T) {
	args := []string{"-store", "store", "--id=x", "-repo", "repo", "--checker=/checker", "-allow-evaluator"}
	if e := artifactFlags("artifact-observe", args); e != nil {
		t.Fatal(e)
	}
	if e := artifactFlags("artifact-observe", append(args, "--launcher", "/launcher")); e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]string{
		args[:len(args)-1],
		append(append([]string{}, args...), "-id", "y"),
		append(append([]string{}, args...), "-allow-evaluator=false"),
		append(append([]string{}, args...), "-role", "adversary"),
		{"store", "store", "--id=x", "-repo", "repo", "--checker=/checker", "-allow-evaluator"},
		{"-id=x", "-store", "--repo", "repo", "--checker=/checker", "-allow-evaluator"},
		{"-id=x", "-store", "store", "-repo", "repo", "--checker=/checker", "-allow-evaluator=false"},
		{"-id=x", "-store", "store", "-repo", "repo", "--checker=/checker", "-allow-evaluator", "false"},
	} {
		if e := artifactFlags("artifact-observe", bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	if e := artifactFlags("artifact-inspect", []string{"-id", "x", "-store", "s", "-allow-evaluator"}); e == nil {
		t.Fatal("inspection accepts execution")
	}
}
