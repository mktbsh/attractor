// Package benchmark compares two fixed harness configurations. It does not run
// agents, attest grader identity, charge an account or make promotion decisions.
package benchmark

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strings"
)

const MaxPairs = 4096

var name = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@+-]{0,127}$`)
var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Arm struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type Task struct {
	ID     string `json:"id"`
	Input  string `json:"input_sha256"`
	Grader string `json:"grader_sha256"`
}
type Plan struct {
	Schema      int    `json:"schema"`
	Dataset     string `json:"dataset"`
	Revision    string `json:"revision"`
	Mode        string `json:"mode"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
	Environment string `json:"environment_sha256"`
	CostBasis   string `json:"cost_basis"`
	WallMS      int64  `json:"wall_ms"`
	TokenCap    int64  `json:"token_cap"`
	Repetitions int    `json:"repetitions"`
	Baseline    Arm    `json:"baseline"`
	Candidate   Arm    `json:"candidate"`
	Tasks       []Task `json:"tasks"`
}

func (p Plan) Validate() error {
	if p.Schema != 1 || len(p.Tasks) < 1 || len(p.Tasks) > MaxPairs || p.Repetitions < 1 || p.Repetitions > 100 || p.Repetitions*len(p.Tasks) > MaxPairs {
		return errors.New("invalid benchmark schema or cohort size")
	}
	if p.Mode != "same-model" && p.Mode != "nested-codex" && p.Mode != "deterministic-fixture" {
		return errors.New("invalid comparison mode")
	}
	if p.CostBasis != "unavailable" && p.CostBasis != "invoice" && p.CostBasis != "rate-card" {
		return errors.New("invalid cost basis")
	}
	for _, s := range []string{p.Dataset, p.Revision, p.Model, p.Effort, p.Baseline.ID, p.Candidate.ID, p.Baseline.Revision, p.Candidate.Revision} {
		if !name.MatchString(s) {
			return errors.New("invalid identifier or revision")
		}
	}
	if p.Baseline.ID == p.Candidate.ID || !digest.MatchString(p.Environment) || p.WallMS < 1 || p.WallMS > 7*24*60*60*1000 || p.TokenCap < 0 || p.TokenCap > 1e9 || p.Mode != "deterministic-fixture" && p.TokenCap == 0 {
		return errors.New("invalid arms, environment or budget")
	}
	seen := map[string]bool{}
	seenInput := map[string]bool{}
	for _, t := range p.Tasks {
		if !name.MatchString(t.ID) || seen[t.ID] || seenInput[t.Input] || !digest.MatchString(t.Input) || !digest.MatchString(t.Grader) {
			return errors.New("invalid or duplicate task")
		}
		seen[t.ID] = true
		seenInput[t.Input] = true
	}
	return nil
}

// Trial is an operator-imported observation, not a claim authenticated by the
// harness. Metrics span the entire arm (including children and failed retries).
// Nil differs from zero. Source is the immutable raw artifact's byte digest.
type Trial struct {
	Dispatch    string `json:"dispatch_ticket,omitempty"`
	Plan        string `json:"plan"`
	Task        string `json:"task"`
	Repeat      int    `json:"repeat"`
	Arm         string `json:"arm"`
	Outcome     string `json:"outcome"`
	Source      string `json:"source_sha256"`
	RunID       string `json:"run_id"`
	Wall        *int64 `json:"wall_ms,omitempty"`
	Tokens      *int64 `json:"tokens,omitempty"`
	Corrections *int64 `json:"corrections,omitempty"`
	Cost        *int64 `json:"cost_micro_usd,omitempty"`
	// Agent-context meters are partial: never count them as end-to-end meters.
	AgentTokens *int64 `json:"agent_tokens,omitempty"`
	AgentCost   *int64 `json:"agent_reported_cost_micro_usd,omitempty"`
	Gap         string `json:"evidence_gap,omitempty"`
}
type Meter struct {
	Known int   `json:"known_slots"`
	Sum   int64 `json:"known_sum"`
}

func (m *Meter) add(v *int64) {
	if v != nil {
		m.Known++
		m.Sum += *v
	}
}

type ArmReport struct {
	ID             string   `json:"id"`
	Planned        int      `json:"planned"`
	Passed         int      `json:"passed"`
	Failed         int      `json:"failed"`
	TimedOut       int      `json:"timed_out"`
	Infra          int      `json:"infra"`
	Unreported     int      `json:"unreported"`
	Unverified     int      `json:"unverified"`
	Unknown        int      `json:"unknown"`
	Low            float64  `json:"success_rate_low"`
	High           float64  `json:"success_rate_high"`
	Wall           Meter    `json:"wall_ms"`
	Tokens         Meter    `json:"tokens"`
	Corrections    Meter    `json:"corrections"`
	Cost           Meter    `json:"cost_micro_usd"`
	AgentTokens    Meter    `json:"agent_tokens"`
	AgentCost      Meter    `json:"agent_reported_cost_micro_usd"`
	CostPerSuccess *float64 `json:"cost_micro_usd_per_success"`
	SuccessPerUSD  *float64 `json:"confirmed_successes_per_usd"`
}

func (a *ArmReport) finish() {
	a.Unknown = a.Infra + a.Unreported + a.Unverified
	a.Low = float64(a.Passed) / float64(a.Planned)
	a.High = float64(a.Passed+a.Unknown) / float64(a.Planned)
	if a.Cost.Known == a.Planned && a.Passed > 0 {
		v := float64(a.Cost.Sum) / float64(a.Passed)
		a.CostPerSuccess = &v
	}
	if a.Cost.Known == a.Planned && a.Cost.Sum > 0 {
		v := float64(a.Passed) * 1e6 / float64(a.Cost.Sum)
		a.SuccessPerUSD = &v
	}
}

type Paired struct {
	BothPass        int         `json:"both_pass"`
	BothFail        int         `json:"both_fail"`
	BaselineOnly    int         `json:"baseline_only"`
	CandidateOnly   int         `json:"candidate_only"`
	Unknown         int         `json:"unknown_pairs"`
	DeltaLow        float64     `json:"delta_low"`
	DeltaHigh       float64     `json:"delta_high"`
	TaskBootstrap95 *[2]float64 `json:"task_bootstrap95"`
}
type Report struct {
	Plan        string    `json:"plan"`
	Mode        string    `json:"mode"`
	CostBasis   string    `json:"cost_basis"`
	Tasks       int       `json:"tasks"`
	Repetitions int       `json:"repetitions"`
	Baseline    ArmReport `json:"baseline"`
	Candidate   ArmReport `json:"candidate"`
	Paired      Paired    `json:"paired"`
}
type key struct {
	task, arm string
	rep       int
}

func validateTrial(t Trial, p Plan, id string, tasks map[string]bool) error {
	if t.Dispatch != "" && !digest.MatchString(t.Dispatch) {
		return errors.New("invalid dispatch ticket")
	}
	if !name.MatchString(t.RunID) || t.Plan != id || !tasks[t.Task] || t.Arm != p.Baseline.ID && t.Arm != p.Candidate.ID || t.Repeat < 1 || t.Repeat > p.Repetitions || !digest.MatchString(t.Source) {
		return errors.New("trial does not match frozen cohort")
	}
	switch t.Outcome {
	case "unverified":
		if !name.MatchString(t.Gap) {
			return errors.New("missing evidence gap")
		}
	case "pass", "fail", "timeout", "infra":
		if t.Gap != "" {
			return errors.New("evidence gap only applies to unverified trials")
		}
	default:
		return errors.New("invalid trial outcome")
	}
	for _, v := range []*int64{t.Wall, t.Tokens, t.Corrections, t.Cost, t.AgentTokens, t.AgentCost} {
		if v != nil && (*v < 0 || *v > 1e14) {
			return errors.New("metric out of range")
		}
	}
	if t.Tokens != nil && t.AgentTokens != nil && *t.Tokens < *t.AgentTokens {
		return errors.New("whole-trial tokens cannot be less than agent tokens")
	}
	if p.CostBasis == "unavailable" && t.Cost != nil {
		return errors.New("cost must be unreported without a cost basis")
	}
	if t.Outcome == "pass" && (t.Wall != nil && *t.Wall > p.WallMS || t.Tokens != nil && *t.Tokens > p.TokenCap || t.AgentTokens != nil && *t.AgentTokens > p.TokenCap) {
		return errors.New("passing observation exceeds declared resource budget")
	}
	return nil
}
func observe(a *ArmReport, t Trial, ok bool) (lo, hi int) {
	if !ok {
		a.Unreported++
		return 0, 1
	}
	a.Wall.add(t.Wall)
	a.Tokens.add(t.Tokens)
	a.Corrections.add(t.Corrections)
	a.Cost.add(t.Cost)
	a.AgentTokens.add(t.AgentTokens)
	a.AgentCost.add(t.AgentCost)
	switch t.Outcome {
	case "pass":
		a.Passed++
		return 1, 1
	case "timeout":
		a.TimedOut++
		a.Failed++
	case "fail":
		a.Failed++
	case "unverified":
		a.Unverified++
		return 0, 1
	case "infra":
		a.Infra++
		return 0, 1
	}
	return 0, 0
}
func Compare(p Plan, id string, rows []Trial) (Report, error) {
	var r Report
	if err := p.Validate(); err != nil {
		return r, err
	}
	n := len(p.Tasks) * p.Repetitions
	if !digest.MatchString(id) || len(rows) > 2*n {
		return r, errors.New("invalid plan digest or excess observations")
	}
	tasks := map[string]bool{}
	for _, t := range p.Tasks {
		tasks[t.ID] = true
	}
	grid := map[key]Trial{}
	sources := map[string]bool{}
	runs := map[string]bool{}
	for i, t := range rows {
		if e := validateTrial(t, p, id, tasks); e != nil {
			return r, fmt.Errorf("row %d: %w", i+1, e)
		}
		k := key{t.Task, t.Arm, t.Repeat}
		runID := t.RunID
		if uuid.MatchString(runID) {
			runID = strings.ToLower(runID)
		}
		if _, ok := grid[k]; ok || sources[t.Source] || runs[runID] {
			return r, fmt.Errorf("row %d duplicates cohort slot or source artifact", i+1)
		}
		grid[k] = t
		sources[t.Source] = true
		runs[runID] = true
	}
	r = Report{Plan: id, Mode: p.Mode, CostBasis: p.CostBasis, Tasks: len(tasks), Repetitions: p.Repetitions, Baseline: ArmReport{ID: p.Baseline.ID, Planned: n}, Candidate: ArmReport{ID: p.Candidate.ID, Planned: n}}
	var low, high int
	effects := make([]float64, 0, len(p.Tasks))
	for _, task := range p.Tasks {
		taskSum := 0
		for rep := 1; rep <= p.Repetitions; rep++ {
			b, ok := grid[key{task.ID, p.Baseline.ID, rep}]
			bl, bh := observe(&r.Baseline, b, ok)
			c, ok := grid[key{task.ID, p.Candidate.ID, rep}]
			cl, ch := observe(&r.Candidate, c, ok)
			low += cl - bh
			high += ch - bl
			taskSum += cl - bl
			switch {
			case bl != bh || cl != ch:
				r.Paired.Unknown++
			case bl == 1 && cl == 1:
				r.Paired.BothPass++
			case bl == 1:
				r.Paired.BaselineOnly++
			case cl == 1:
				r.Paired.CandidateOnly++
			default:
				r.Paired.BothFail++
			}
		}
		effects = append(effects, float64(taskSum)/float64(p.Repetitions))
	}
	r.Baseline.finish()
	r.Candidate.finish()
	r.Paired.DeltaLow = float64(low) / float64(n)
	r.Paired.DeltaHigh = float64(high) / float64(n)
	if r.Paired.Unknown == 0 {
		r.Paired.TaskBootstrap95 = bootstrap(effects)
	}
	return r, nil
}

// Percentile bootstrap of paired task means, not individual repeated trials.
// Skip small cohorts and degenerate distributions rather than project certainty.
func bootstrap(d []float64) *[2]float64 {
	if len(d) < 10 {
		return nil
	}
	same := true
	for _, v := range d[1:] {
		if v != d[0] {
			same = false
			break
		}
	}
	if same {
		return nil
	}
	rng := rand.New(rand.NewPCG(32, 97))
	s := make([]float64, 2000)
	for i := range s {
		for range d {
			s[i] += d[rng.IntN(len(d))]
		}
		s[i] /= float64(len(d))
	}
	sort.Float64s(s)
	return &[2]float64{s[49], s[1949]}
}
func SourceDigest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
