package benchmark

import (
	"encoding/json"
	"testing"
)

func TestHarborModelLessControls(t *testing.T) {
	p := testPlan()
	p.Baseline = Arm{"nop", "1.0.0"}
	p.Candidate = Arm{"oracle", "1.0.0"}
	p.Mode = "deterministic-fixture"
	p.Model = "no-inference"
	p.Effort = "none"
	p.TokenCap = 0
	agent := map[string]any{"name": "oracle", "version": "1.0.0", "model_info": nil}
	h := map[string]any{"id": "abcd1234-0000-4000-8000-000000000001", "task_name": "a", "task_checksum": p.Tasks[0].Input, "agent_info": agent, "reward_valid": true, "verifier_environment_mode": "separate", "verifier_result": map[string]any{"rewards": map[string]any{"reward": 1}}}
	cfg := map[string]any{"name": "oracle"}
	h["config"] = map[string]any{"agent": cfg}
	run := func() (Trial, error) { b, _ := json.Marshal(h); return ImportHarbor(p, planID, p.Candidate.ID, 1, b) }
	if r, e := run(); e != nil || r.Outcome != "pass" || r.Cost != nil || r.Tokens != nil {
		t.Fatal(r, e)
	}
	h["verifier_environment_mode"] = "shared"
	if r, e := run(); e != nil || r.Outcome != "unverified" {
		t.Fatal(r, e)
	}
	h["verifier_environment_mode"] = "separate"
	for _, usage := range []any{map[string]any{"n_input_tokens": 1}, map[string]any{"model_usage": map[string]any{"p/m": map[string]any{}}}, map[string]any{"cost_usd": 0.1}} {
		h["agent_result"] = usage
		if _, e := run(); e == nil {
			t.Fatal("accepted inference", usage)
		}
	}
	delete(h, "agent_result")
	for _, key := range []string{"model_name", "import_path"} {
		cfg[key] = "custom"
		if _, e := run(); e == nil {
			t.Fatal("conflicting config", key)
		}
		delete(cfg, key)
	}
	for _, usage := range []any{map[string]any{"n_cache_tokens": 3}, map[string]any{"rollout_details": []any{map[string]any{}}}} {
		h["agent_result"] = usage
		if _, e := run(); e == nil {
			t.Fatal("unaccounted inference", usage)
		}
	}
	delete(h, "agent_result")

	agent["model_info"] = map[string]any{"name": "no-inference"}
	if _, e := run(); e == nil {
		t.Fatal("accepted claimed model")
	}
	agent["model_info"] = nil
	p.TokenCap = 200
	for _, m := range []string{"same-model", "nested-codex"} {
		p.Mode = m
		if _, e := run(); e == nil {
			t.Fatal("accepted model-less " + m)
		}
	}
	p.Mode = "deterministic-fixture"
	p.Candidate.ID = "custom"
	agent["name"] = "custom"
	if _, e := run(); e == nil {
		t.Fatal("accepted arbitrary model-less agent")
	}
}
