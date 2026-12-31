package benchmark

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func testPlan() Plan {
	return Plan{1, "suite", "v1", "same-model", "local/fake", "high", strings.Repeat("1", 64), "rate-card", 1000, 2000, 2, Arm{"pi", "v1"}, Arm{"attractor", "v2"}, []Task{{"a", strings.Repeat("2", 64), strings.Repeat("3", 64)}, {"b", strings.Repeat("4", 64), strings.Repeat("5", 64)}}}
}

var planID = strings.Repeat("a", 64)

func ptr(n int64) *int64 { return &n }
func row(task, arm string, rep int, outcome string) Trial {
	run := fmt.Sprintf("%s-%s-%d", task, arm, rep)
	return Trial{Plan: planID, Task: task, Arm: arm, Repeat: rep, Outcome: outcome, Source: SourceDigest([]byte(run)), RunID: run, Wall: ptr(100), Tokens: ptr(4), Cost: ptr(500000)}
}
func TestFixedCohort(t *testing.T) {
	p := testPlan()
	rows := []Trial{row("a", "pi", 1, "pass"), row("a", "attractor", 1, "fail"), row("b", "pi", 1, "infra"), row("b", "attractor", 1, "pass"), row("a", "pi", 2, "timeout")}
	rows[2].Cost = nil
	r, e := Compare(p, planID, rows)
	if e != nil {
		t.Fatal(e)
	}
	if r.Baseline.Planned != 4 || r.Baseline.Passed != 1 || r.Baseline.Failed != 1 || r.Baseline.Unknown != 2 || r.Baseline.Infra != 1 || r.Baseline.Unreported != 1 || r.Candidate.Unknown != 2 || r.Baseline.Cost.Known != 2 || r.Baseline.CostPerSuccess != nil || r.Paired.BaselineOnly != 1 || r.Paired.Unknown != 3 || r.Paired.DeltaLow != -.5 || r.Paired.DeltaHigh != .5 || r.Paired.TaskBootstrap95 != nil {
		t.Fatalf("%+v", r)
	}
}
func TestPerfectAndZeroCost(t *testing.T) {
	p := testPlan()
	var rows []Trial
	for _, task := range p.Tasks {
		for i := 1; i <= 2; i++ {
			base, can := row(task.ID, p.Baseline.ID, i, "fail"), row(task.ID, p.Candidate.ID, i, "pass")
			base.Cost = ptr(0)
			rows = append(rows, base, can)
		}
	}
	r, e := Compare(p, planID, rows)
	if e != nil {
		t.Fatal(e)
	}
	if r.Paired.DeltaLow != 1 || r.Paired.DeltaHigh != 1 || r.Baseline.CostPerSuccess != nil || r.Baseline.SuccessPerUSD != nil || *r.Candidate.CostPerSuccess != 500000 || *r.Candidate.SuccessPerUSD != 2 {
		t.Fatalf("%+v", r)
	}
	rows[0].Cost = ptr(20)
	r, e = Compare(p, planID, rows)
	if e != nil || r.Baseline.SuccessPerUSD == nil || *r.Baseline.SuccessPerUSD != 0 {
		t.Fatal(e, r)
	}
}
func TestInvalidRows(t *testing.T) {
	p := testPlan()
	valid := row("a", "pi", 1, "pass")
	for _, mut := range []func(*Trial){func(t *Trial) { t.Plan = "" }, func(t *Trial) { t.Task = "z" }, func(t *Trial) { t.Arm = "another" }, func(t *Trial) { t.Repeat = 0 }, func(t *Trial) { t.Outcome = "success" }, func(t *Trial) { t.Source = "no" }, func(t *Trial) { t.Tokens = ptr(-1) }, func(t *Trial) { t.Wall = ptr(1001) }, func(t *Trial) { t.Tokens = ptr(2001) }} {
		v := valid
		mut(&v)
		if _, e := Compare(p, planID, []Trial{v}); e == nil {
			t.Fatal(v)
		}
	}
	for _, m := range []func(*Trial){func(v *Trial) {}, func(v *Trial) { v.Task = "b"; v.Source = SourceDigest([]byte("different")) }, func(v *Trial) { v.Task = "b"; v.RunID = "other" }} {
		v := valid
		m(&v)
		if _, e := Compare(p, planID, []Trial{valid, v}); e == nil {
			t.Fatalf("reused slot, run or source: %+v", v)
		}
	}
	p.CostBasis = "unavailable"
	if _, e := Compare(p, planID, []Trial{valid}); e == nil {
		t.Fatal("unavailable cost fabricated")
	}
	valid.Cost = nil
	if _, e := Compare(p, planID, []Trial{valid}); e != nil {
		t.Fatal(e)
	}
}
func TestRejectBadPlans(t *testing.T) {
	for _, m := range []func(*Plan){func(p *Plan) { p.Repetitions = 1000 }, func(p *Plan) { p.Tasks = append(p.Tasks, p.Tasks[0]) }, func(p *Plan) { p.TokenCap = 0 }, func(p *Plan) { p.Candidate = p.Baseline }, func(p *Plan) { p.Mode = "all-models" }, func(p *Plan) { p.Tasks[0].Grader = "" }, func(p *Plan) { p.Environment = "" }} {
		p := testPlan()
		m(&p)
		if p.Validate() == nil {
			t.Fatal(p)
		}
	}
}
func TestTaskClustering(t *testing.T) {
	p := testPlan()
	p.Tasks = nil
	var rows []Trial
	for i := 0; i < 10; i++ {
		id := fmt.Sprint(i)
		p.Tasks = append(p.Tasks, Task{id, SourceDigest([]byte(id)), planID})
		for j := 1; j <= 2; j++ {
			s := "pass"
			if i >= 6 {
				s = "fail"
			}
			rows = append(rows, row(id, "pi", j, "fail"), row(id, "attractor", j, s))
		}
	}
	r, e := Compare(p, planID, rows)
	if e != nil || r.Paired.TaskBootstrap95 == nil || r.Paired.DeltaLow != .6 || r.Paired.DeltaHigh != .6 {
		t.Fatal(r, e)
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	r2, e := Compare(p, planID, rows)
	if e != nil || !reflect.DeepEqual(r, r2) {
		t.Fatal("unstable replay", e)
	}
	r3, e := Compare(p, planID, rows[1:])
	if e != nil || r3.Paired.TaskBootstrap95 != nil {
		t.Fatal("missing pair entered interval", e)
	}
}
func TestHarbor(t *testing.T) {
	p := testPlan()
	h := map[string]any{"schema_version": 1, "id": "aaaaaaab-0000-4000-8000-000000000001", "task_name": "a", "task_checksum": p.Tasks[0].Input, "agent_info": map[string]any{"name": "pi", "version": "v1", "model_info": map[string]any{"provider": "local", "name": "fake"}}, "agent_result": map[string]any{"model_usage": map[string]any{"local/fake": map[string]any{"n_input_tokens": 20, "n_output_tokens": 2}}, "n_input_tokens": 20, "n_cache_tokens": 18, "n_output_tokens": 2, "cost_usd": 0.0012}, "verifier_result": map[string]any{"rewards": map[string]any{"reward": 1}}, "verifier_environment_mode": "separate", "reward_valid": true, "started_at": "2026-01-01T00:00:00Z", "finished_at": "2026-01-01T00:00:00.150Z"}
	run := func() (Trial, error) { b, _ := json.Marshal(h); return ImportHarbor(p, planID, "pi", 1, b) }
	v, e := run()
	if e != nil || v.Outcome != "pass" || v.Tokens != nil || v.Cost != nil || *v.AgentTokens != 22 || *v.AgentCost != 1200 || *v.Wall != 150 {
		t.Fatal(v, e)
	}
	p.CostBasis = "invoice"
	v, e = run()
	if e != nil || v.Cost != nil {
		t.Fatal("estimated invoice", v, e)
	}
	h["exception_info"] = map[string]any{"exception_type": "VerifierTimeoutError"}
	v, e = run()
	if e != nil || v.Outcome != "infra" {
		t.Fatal(v, e)
	}
	h["exception_info"] = map[string]any{"exception_type": "AgentTimeoutError"}
	v, e = run()
	if e != nil || v.Outcome != "timeout" {
		t.Fatal(v, e)
	}
	delete(h, "exception_info")
	h["verifier_environment_mode"] = "shared"
	v, e = run()
	if e != nil || v.Outcome != "unverified" || v.Gap != "separate-grader" {
		t.Fatal(v, e)
	}
	h["verifier_environment_mode"] = "separate"
	h["reward_valid"] = false
	v, e = run()
	if e != nil || v.Outcome != "unverified" || v.Gap != "valid-verifier" {
		t.Fatal(v, e)
	}
	h["reward_valid"] = true
	rewards := h["verifier_result"].(map[string]any)["rewards"].(map[string]any)
	for _, bad := range []any{nil, .5} {
		rewards["reward"] = bad
		v, e = run()
		if e != nil || v.Outcome != "unverified" || v.Gap != "binary-reward" {
			t.Fatal(bad, v, e)
		}
	}
	rewards["reward"] = 1
	usage := h["agent_result"].(map[string]any)
	models := usage["model_usage"].(map[string]any)
	models["local/fake"] = map[string]int{"n_input_tokens": 10, "n_output_tokens": 2}
	if _, e = run(); e == nil {
		t.Fatal("incomplete roster explains only part of observed input")
	}
	models["local/fake"] = map[string]int{"n_input_tokens": 20, "n_output_tokens": 2}
	models["other/model"] = map[string]int{"n_input_tokens": 0}
	v, e = run()
	if e != nil || v.Outcome != "unverified" || v.Gap != "model-roster" {
		t.Fatal(v, e)
	}
	delete(models, "other/model")
	delete(usage, "model_usage")
	v, e = run()
	if e != nil || v.Gap != "model-roster" {
		t.Fatal(v, e)
	}
	h["exception_info"] = map[string]string{"exception_type": "AgentTimeoutError"}
	v, e = run()
	if e != nil || v.Outcome != "timeout" {
		t.Fatal("explicit timeout before meter available", v, e)
	}
	h["exception_info"] = map[string]string{"exception_type": "VerifierTimeoutError"}
	v, e = run()
	if e != nil || v.Outcome != "infra" {
		t.Fatal("explicit infra before meter available", v, e)
	}
	usage["model_usage"] = map[string]any{"wrong": map[string]any{}}
	v, e = run()
	if e != nil || v.Outcome != "unverified" {
		t.Fatal("known wrong model", v, e)
	}
	delete(h, "exception_info")
	usage["model_usage"] = models
	// Exercise bounds when one component of the whole-agent meter is missing.
	usage["n_input_tokens"] = p.TokenCap + 1
	delete(usage, "n_output_tokens")
	if _, e = run(); e == nil {
		t.Fatal("passing partial meter exceeds token cap")
	}
	usage["n_input_tokens"] = p.TokenCap
	models["local/fake"] = map[string]int64{"n_output_tokens": 1}
	if _, e = run(); e == nil {
		t.Fatal("complementary lower bounds ignored")
	}
	delete(usage, "n_input_tokens")
	models["local/fake"] = map[string]int64{"n_output_tokens": p.TokenCap + 1}
	if _, e = run(); e == nil {
		t.Fatal("passing child/model meter exceeds token cap")
	}
	models["local/fake"] = map[string]int{"n_input_tokens": 20, "n_output_tokens": 2}
	usage["n_input_tokens"] = 20
	usage["n_output_tokens"] = 2
	lower, e := run()
	if e != nil {
		t.Fatal(e)
	}
	h["id"] = strings.ToUpper(lower.RunID)
	upper, e := run()
	if e != nil || upper.RunID != lower.RunID {
		t.Fatal(upper, e)
	}
	upper.Repeat = 2
	upper.RunID = strings.ToUpper(upper.RunID)
	if _, e = Compare(p, planID, []Trial{lower, upper}); e == nil {
		t.Fatal("duplicate UUID in native rows")
	}
	report, e := Compare(p, planID, []Trial{lower})
	if e != nil || report.Baseline.Cost.Known != 0 || report.Baseline.Tokens.Known != 0 || report.Baseline.AgentCost.Known != 1 || report.Baseline.AgentTokens.Known != 1 || report.Baseline.SuccessPerUSD != nil {
		t.Fatal(report, e)
	}
	h["step_results"] = []any{map[string]any{}}
	if _, e = run(); e == nil {
		t.Fatal("multi-step unsupported")
	}
	delete(h, "step_results")
	h["TASK_NAME"] = "b"
	if _, e = run(); e == nil {
		t.Fatal("case collision")
	}
	delete(h, "TASK_NAME")
	h["task_checksum"] = planID
	if _, e = run(); e == nil {
		t.Fatal("wrong task accepted")
	}
}

func TestRejectAliasedTaskInputs(t *testing.T) {
	p := testPlan()
	p.Tasks[1].Input = p.Tasks[0].Input
	if p.Validate() == nil {
		t.Fatal("identical input must be a repetition, not a distinct task")
	}
}

func TestPartialCannotExceedKnownTrialTokens(t *testing.T) {
	p := testPlan()
	v := row("a", "pi", 1, "pass")
	v.Tokens = ptr(0)
	v.AgentTokens = ptr(30)
	if _, e := Compare(p, planID, []Trial{v}); e == nil {
		t.Fatal("agent tokens > total")
	}
	v.Tokens = ptr(30)
	if _, e := Compare(p, planID, []Trial{v}); e != nil {
		t.Fatal(e)
	}
}
func TestExactReward(t *testing.T) {
	for s, want := range map[string]int{"0": 0, "-0.000e12345": 0, "1.00": 1, "0.0100e2": 1, "10e-01": 1, "0.99999999999999999": -1, "1.00000000000000001": -1, "1e-999999": -1, "1e99999999999999999999999999": -1, "-1": -1, "null": -1, `"1"`: -1} {
		if got := binaryReward(json.RawMessage(s)); got != want {
			t.Fatalf("%s: got %d want %d", s, got, want)
		}
	}
}
