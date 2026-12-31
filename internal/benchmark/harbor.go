package benchmark

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
)

type harborAgent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Model   *struct {
		Name     string `json:"name"`
		Provider string `json:"provider"`
	} `json:"model_info"`
}
type harborUsage struct {
	Input  *int64   `json:"n_input_tokens"`
	Output *int64   `json:"n_output_tokens"`
	Cost   *float64 `json:"cost_usd"`
}
type harborResult struct {
	Schema   *int         `json:"schema_version"`
	ID       string       `json:"id"`
	Task     string       `json:"task_name"`
	Checksum string       `json:"task_checksum"`
	Agent    harborAgent  `json:"agent_info"`
	Usage    *harborUsage `json:"agent_result"`
	Verifier *struct {
		Rewards map[string]float64 `json:"rewards"`
	} `json:"verifier_result"`
	Grading   string `json:"verifier_environment_mode"`
	Valid     *bool  `json:"reward_valid"`
	Exception *struct {
		Type string `json:"exception_type"`
	} `json:"exception_info"`
	Steps  []json.RawMessage `json:"step_results"`
	Start  *time.Time        `json:"started_at"`
	Finish *time.Time        `json:"finished_at"`
}

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ImportHarbor projects a strict subset of Harbor v1 TrialResult; never treats
// an unrecognized exception, missing grader, or shared verifier as a pass.
// Additional fields are ignored, not copied into evidence or logs.
func ImportHarbor(p Plan, id, arm string, rep int, raw []byte) (Trial, error) {
	var t Trial
	var h harborResult
	if e := p.Validate(); e != nil {
		return t, e
	}
	if e := evidence.ValidateJSON(raw); e != nil {
		return t, e
	}
	// Top-level Harbor additions are allowed, but JSON key matching must be
	// case-sensitive even where Go's decoder normally accepts case variants.
	if e := decodeProjection(raw, &h); e != nil {
		return t, e
	}
	if h.Schema != nil && *h.Schema != 1 || len(h.Steps) != 0 || !uuid.MatchString(h.ID) {
		return t, errors.New("expected a single-step Harbor v1 trial with UUID")
	}
	version := ""
	if arm == p.Baseline.ID {
		version = p.Baseline.Revision
	} else if arm == p.Candidate.ID {
		version = p.Candidate.Revision
	}
	if version == "" || h.Agent.Name != arm || h.Agent.Version != version || h.Agent.Model == nil {
		return t, errors.New("Harbor agent identity or version differs from plan")
	}
	model := h.Agent.Model.Name
	if h.Agent.Model.Provider != "" {
		model = h.Agent.Model.Provider + "/" + model
	}
	if model != p.Model {
		return t, errors.New("Harbor model differs from plan")
	}
	matched := false
	for _, task := range p.Tasks {
		if task.ID == h.Task && task.Input == h.Checksum {
			matched = true
			break
		}
	}
	if !matched {
		return t, errors.New("Harbor task/checksum differs from plan")
	}
	t = Trial{Plan: id, Task: h.Task, Arm: arm, Repeat: rep, Outcome: "infra", Source: SourceDigest(raw), RunID: h.ID}
	if h.Exception == nil && h.Grading == "separate" && h.Valid != nil && *h.Valid && h.Verifier != nil {
		reward, ok := h.Verifier.Rewards["reward"]
		if !ok || len(h.Verifier.Rewards) != 1 || reward != 0 && reward != 1 {
			return t, errors.New("expected single binary reward")
		}
		if reward == 1 {
			t.Outcome = "pass"
		} else {
			t.Outcome = "fail"
		}
	}
	if h.Exception != nil && h.Exception.Type == "AgentTimeoutError" {
		t.Outcome = "timeout"
	}
	if h.Start != nil && h.Finish != nil {
		if h.Finish.Before(*h.Start) {
			return t, errors.New("reversed Harbor timestamps")
		}
		v := h.Finish.Sub(*h.Start).Milliseconds()
		t.Wall = &v
	}
	if h.Usage != nil {
		i, o := h.Usage.Input, h.Usage.Output
		if (i != nil && (*i < 0 || *i > 1e13)) || (o != nil && (*o < 0 || *o > 1e13)) {
			return t, errors.New("invalid Harbor token meter")
		}
		if i != nil && o != nil {
			v := *i + *o
			t.Tokens = &v
		}
		// Harbor cost_usd alone does not prove an invoice. Only import explicitly
		// rate-card estimates; never silently convert a cost estimate to a bill.
		if c := h.Usage.Cost; c != nil && p.CostBasis == "rate-card" {
			if *c < 0 || *c > 1e8 {
				return t, errors.New("invalid Harbor cost estimate")
			}
			v := int64(math.Round(*c * 1e6))
			t.Cost = &v
		}
	}
	if err := validateTrial(t, p, id, map[string]bool{t.Task: true}); err != nil {
		return t, fmt.Errorf("Harbor projection: %w", err)
	}
	return t, nil
}

func decodeProjection(b []byte, v *harborResult) error {
	if e := rejectAliases(b, reflect.TypeOf(*v)); e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func rejectAliases(b []byte, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || t == reflect.TypeOf(time.Time{}) || string(b) == "null" {
		return nil
	}
	var m map[string]json.RawMessage
	if e := json.Unmarshal(b, &m); e != nil {
		return e
	}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		canonical := field.Tag.Get("json")
		for k, raw := range m {
			if k != canonical && strings.EqualFold(k, canonical) {
				return errors.New("wrong-case Harbor field")
			}
			if k == canonical {
				if e := rejectAliases(raw, field.Type); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
