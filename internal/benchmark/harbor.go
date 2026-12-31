package benchmark

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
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
type harborMeter struct {
	Input  *int64   `json:"n_input_tokens"`
	Output *int64   `json:"n_output_tokens"`
	Cost   *float64 `json:"cost_usd"`
}
type harborUsage struct {
	Cache    *int64                  `json:"n_cache_tokens"`
	Rollouts []json.RawMessage       `json:"rollout_details"`
	Input    *int64                  `json:"n_input_tokens"`
	Output   *int64                  `json:"n_output_tokens"`
	Cost     *float64                `json:"cost_usd"`
	Models   map[string]*harborMeter `json:"model_usage"`
}
type harborControlAgent struct {
	Name           string  `json:"name"`
	Model          *string `json:"model_name"`
	Custom         *string `json:"import_path"`
	LoadTrajectory *string `json:"load_trajectory"`
}
type harborTrialConfig struct {
	Schema      int                 `json:"schema_version"`
	Agent       *harborControlAgent `json:"agent"`
	UserAgent   *harborControlAgent `json:"user_agent"`
	SourceTrial *struct {
		Action string `json:"action"`
	} `json:"source_trial"`
	InstallOnly bool `json:"install_only"`
	Verifier    *struct {
		Disable bool `json:"disable"`
	} `json:"verifier"`
}

// Known nonfresh or noncomparable trial configurations cannot provide an
// independent observation or per-slot meters for this protocol. Missing config
// in a historical record does not attest that these conditions were absent.
func (c harborTrialConfig) nonfresh() string {
	switch {
	case c.SourceTrial != nil:
		return "harbor-regrade"
	case c.Agent != nil && c.Agent.LoadTrajectory != nil:
		return "harbor-loaded-trajectory"
	case c.UserAgent != nil:
		return "harbor-simulated-user"
	case c.InstallOnly:
		return "harbor-install-only"
	case c.Verifier != nil && c.Verifier.Disable:
		return "harbor-verifier-disabled"
	default:
		return ""
	}
}

// Official v1 config defaults may be omitted from historical documents;
// explicit null on a required/nonnullable field is not an omitted default.
func parseTrialConfig(raw json.RawMessage) (harborTrialConfig, error) {
	var cfg harborTrialConfig
	if len(raw) == 0 {
		return cfg, nil
	}
	if e := rejectAliases(raw, reflect.TypeOf(cfg)); e != nil {
		return cfg, e
	}
	var obj map[string]json.RawMessage
	if e := json.Unmarshal(raw, &obj); e != nil || obj == nil {
		return cfg, errors.New("invalid Harbor trial config")
	}
	for _, key := range []string{"schema_version", "agent", "verifier", "install_only"} {
		if v, ok := obj[key]; ok && string(v) == "null" {
			return cfg, errors.New("null Harbor trial config field")
		}
	}
	if raw, ok := obj["verifier"]; ok {
		var verifier map[string]json.RawMessage
		if e := json.Unmarshal(raw, &verifier); e != nil || string(verifier["disable"]) == "null" {
			return cfg, errors.New("invalid Harbor verifier config")
		}
	}
	if e := json.Unmarshal(raw, &cfg); e != nil {
		return cfg, e
	}
	if _, explicit := obj["schema_version"]; explicit && cfg.Schema != 1 {
		return cfg, errors.New("unsupported Harbor trial config version")
	}
	if cfg.SourceTrial != nil && cfg.SourceTrial.Action != "regrade" {
		return cfg, errors.New("unsupported Harbor source-trial action")
	}
	return cfg, nil
}

func (u *harborUsage) hasInferenceEvidence() bool {
	return u != nil && (len(u.Models) != 0 || len(u.Rollouts) != 0 || tokenBound(u.Input) != 0 || tokenBound(u.Output) != 0 || tokenBound(u.Cache) != 0 || u.Cost != nil && *u.Cost != 0)
}

type harborResult struct {
	RawConfig json.RawMessage `json:"config"`
	Schema    *int            `json:"schema_version"`
	ID        string          `json:"id"`
	Task      string          `json:"task_name"`
	Checksum  string          `json:"task_checksum"`
	Agent     harborAgent     `json:"agent_info"`
	Usage     *harborUsage    `json:"agent_result"`
	Verifier  *struct {
		Rewards map[string]json.RawMessage `json:"rewards"`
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
	if version == "" || h.Agent.Name != arm || h.Agent.Version != version {
		return t, errors.New("Harbor agent identity or version differs from plan")
	}
	cfg, e := parseTrialConfig(h.RawConfig)
	if e != nil {
		return t, e
	}
	// Harbor's official oracle and nop have no model_info. They are valid
	// zero-inference fixture controls, never same-model or nested comparisons.
	if h.Agent.Model == nil {
		fixtureControl := p.Mode == "deterministic-fixture" && p.Model == "no-inference" && (arm == "oracle" || arm == "nop")
		if !fixtureControl || h.Usage.hasInferenceEvidence() || cfg.Agent == nil || cfg.Agent.Name != arm || cfg.Agent.Model != nil || cfg.Agent.Custom != nil || cfg.UserAgent != nil {
			return t, errors.New("model-less Harbor record is not a no-inference fixture control")
		}
	} else {
		model := h.Agent.Model.Name
		if h.Agent.Model.Provider != "" {
			model = h.Agent.Model.Provider + "/" + model
		}
		if model != p.Model || p.Model == "no-inference" {
			return t, errors.New("Harbor model differs from plan")
		}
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
	t = Trial{Plan: id, Task: h.Task, Arm: arm, Repeat: rep, Outcome: "unverified", Source: SourceDigest(raw), RunID: strings.ToLower(h.ID)}
	if gap := cfg.nonfresh(); gap != "" {
		// Regrades inherit agent context and can have a new UUID. Do not
		// double-count that context, or the grader-only wall time, as a
		// fresh attempt. Other known-incompatible configurations likewise
		// retain only the raw artifact's identity and explicit coverage gap.
		t.Gap = gap
		return t, validateTrial(t, p, id, map[string]bool{t.Task: true})
	}
	hasRoster := h.Usage != nil && len(h.Usage.Models) > 0
	sameRoster := hasRoster && len(h.Usage.Models) == 1 && h.Usage.Models[p.Model] != nil
	switch {
	case p.Mode == "same-model" && hasRoster && !sameRoster:
		t.Gap = "model-roster"
	case h.Exception != nil:
		t.Outcome = "infra"
		if h.Exception.Type == "AgentTimeoutError" {
			t.Outcome = "timeout"
		}
	case p.Mode == "same-model" && !sameRoster:
		t.Gap = "model-roster"
	case h.Grading != "separate":
		t.Gap = "separate-grader"
	case h.Valid == nil || !*h.Valid || h.Verifier == nil:
		t.Gap = "valid-verifier"
	case len(h.Verifier.Rewards) != 1 || h.Verifier.Rewards["reward"] == nil:
		t.Gap = "binary-reward"
	default:
		switch binaryReward(h.Verifier.Rewards["reward"]) {
		case 0:
			t.Outcome = "fail"
		case 1:
			t.Outcome = "pass"
		default:
			t.Gap = "binary-reward"
		}
	}
	if h.Start != nil && h.Finish != nil {
		if h.Finish.Before(*h.Start) {
			return t, errors.New("reversed Harbor timestamps")
		}
		elapsed := h.Finish.Sub(*h.Start)
		v := elapsed.Milliseconds()
		if elapsed%time.Millisecond != 0 {
			v++
		}
		t.Wall = &v
	}
	if h.Usage != nil {
		// Upstream agent_result excludes grader and other non-agent calls.
		// Preserve its metrics separately, without implying full cost coverage.
		whole, complete, err := harborTokens(h.Usage.Input, h.Usage.Output)
		if err != nil {
			return t, err
		}
		var partIn, partOut int64
		for _, u := range h.Usage.Models {
			if u == nil {
				continue
			}
			_, _, e := harborTokens(u.Input, u.Output)
			if e != nil {
				return t, e
			}
			if partIn > 1e14-tokenBound(u.Input) || partOut > 1e14-tokenBound(u.Output) {
				return t, errors.New("invalid aggregate model usage")
			}
			partIn += tokenBound(u.Input)
			partOut += tokenBound(u.Output)
		}
		if p.Mode == "same-model" && sameRoster {
			u := h.Usage.Models[p.Model]
			if (u.Input != nil && h.Usage.Input != nil && *u.Input != *h.Usage.Input) || (u.Output != nil && h.Usage.Output != nil && *u.Output != *h.Usage.Output) {
				return t, errors.New("same-model usage breakdown conflicts with known agent totals")
			}
		}
		if complete {
			if partIn > *h.Usage.Input || partOut > *h.Usage.Output {
				return t, errors.New("per-model usage exceeds agent total")
			}
			t.AgentTokens = &whole
		}
		if t.Outcome == "pass" && max(tokenBound(h.Usage.Input), partIn)+max(tokenBound(h.Usage.Output), partOut) > p.TokenCap {
			return t, errors.New("passing observation exceeds token budget (known lower bound)")
		}
		if c := h.Usage.Cost; c != nil {
			if *c < 0 || *c > 1e8 {
				return t, errors.New("invalid Harbor agent cost")
			}
			v := int64(math.Round(*c * 1e6))
			t.AgentCost = &v
		}
	}
	if err := validateTrial(t, p, id, map[string]bool{t.Task: true}); err != nil {
		return t, fmt.Errorf("Harbor projection: %w", err)
	}
	return t, nil
}

// Classify exact JSON numbers without float64 rounding or unbounded powers
// of ten. The input document has already passed JSON syntax/size validation.
func binaryReward(raw json.RawMessage) int {
	s := strings.TrimSpace(string(raw))
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	mant, ex, hasExp := strings.Cut(strings.ToLower(s), "e")
	head, frac, _ := strings.Cut(mant, ".")
	digits := head + frac
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return -1
	}
	significant := strings.TrimLeft(digits, "0")
	if significant == "" {
		return 0
	}
	if neg || strings.TrimRight(significant, "0") != "1" {
		return -1
	}
	var power int64
	if hasExp {
		minus := strings.HasPrefix(ex, "-")
		ex = strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(ex, "+"), "-"), "0")
		if ex != "" {
			var e error
			power, e = strconv.ParseInt(ex, 10, 32)
			if e != nil {
				return -1
			}
		}
		if minus {
			power = -power
		}
	}
	if power == int64(len(frac)-len(significant)+1) {
		return 1
	}
	return -1
}

func tokenBound(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// Return the lower bound even if only one component is present.
func harborTokens(in, out *int64) (int64, bool, error) {
	var lower int64
	for _, v := range []*int64{in, out} {
		if v != nil {
			if *v < 0 || *v > 1e13 {
				return 0, false, errors.New("invalid Harbor token meter")
			}
			lower += *v
		}
	}
	return lower, in != nil && out != nil, nil
}

func decodeProjection(b []byte, v *harborResult) error {
	if e := rejectAliases(b, reflect.TypeOf(*v)); e != nil {
		return e
	}
	var object map[string]json.RawMessage
	if e := json.Unmarshal(b, &object); e != nil {
		return e
	}
	if raw, ok := object["schema_version"]; ok && string(raw) == "null" {
		return errors.New("invalid null Harbor schema version")
	}
	return json.Unmarshal(b, v)
}
func rejectAliases(b []byte, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Map && t.Elem().Kind() == reflect.Pointer && t.Elem().Elem().Kind() == reflect.Struct {
		var m map[string]json.RawMessage
		if e := json.Unmarshal(b, &m); e != nil {
			return e
		}
		for _, raw := range m {
			if e := rejectAliases(raw, t.Elem()); e != nil {
				return e
			}
		}
		return nil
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
