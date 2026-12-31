package experiment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"io"
	"reflect"
	"regexp"
	"strings"
)

const Schema = 1

var idRE = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
var shaRE = regexp.MustCompile("^[0-9a-f]{64}$")
var oidRE = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")

type Contract struct {
	Schema     int        `json:"schema"`
	Task       string     `json:"task"`
	Base       string     `json:"base"`
	Oracle     Oracle     `json:"oracle"`
	Budget     Budget     `json:"budget"`
	Checks     []Check    `json:"checks"`
	Worlds     []World    `json:"worlds"`
	Hypothesis Hypothesis `json:"hypothesis"`
}
type Oracle struct {
	Checker     string `json:"checker_sha256"`
	Environment string `json:"environment_sha256"`
	Mode        string `json:"mode"`
	Launcher    string `json:"launcher_sha256,omitempty"`
}
type Budget struct {
	TimeoutSeconds int `json:"timeout_seconds"`
	MaxExecutions  int `json:"max_executions"`
}
type Check struct {
	ID          string `json:"id"`
	Required    bool   `json:"required"`
	Expected    bool   `json:"expected"`
	Description string `json:"description"`
}
type World struct {
	ID       string `json:"id"`
	Strategy string `json:"strategy"`
	Baseline string `json:"baseline"`
}
type Hypothesis struct {
	ID          string `json:"id"`
	Variable    string `json:"variable"`
	Outcome     string `json:"outcome_check"`
	From        string `json:"from"`
	To          string `json:"to"`
	ControlPath string `json:"control_path"`
	ShamPath    string `json:"sham_path"`
	Claim       string `json:"claim"`
	Refutation  string `json:"refutation"`
}
type Trial struct {
	World  string             `json:"world"`
	Arm    counterfactual.Arm `json:"arm"`
	Commit string             `json:"commit"`
}
type Binding struct {
	Trials []Trial `json:"trials"`
}

func textOK(s string, max int) bool { return len(strings.TrimSpace(s)) > 0 && len(s) <= max }
func safePath(p string) bool {
	if p == "" || len(p) > 512 || strings.ContainsAny(p, "\\:\x00\r\n") {
		return false
	}
	for _, x := range strings.Split(p, "/") {
		if x == "" || x == "." || x == ".." || strings.EqualFold(x, ".git") {
			return false
		}
	}
	return true
}
func (c Contract) Validate() error {
	if c.Schema != Schema || !textOK(c.Task, 4096) || !oidRE.MatchString(c.Base) {
		return errors.New("invalid contract schema, task or base")
	}
	if !shaRE.MatchString(c.Oracle.Checker) || !shaRE.MatchString(c.Oracle.Environment) {
		return errors.New("oracle needs checker and reviewed environment SHA256")
	}
	switch c.Oracle.Mode {
	case "trusted-local":
		if c.Oracle.Launcher != "" {
			return errors.New("unexpected launcher")
		}
	case "external-isolation":
		if !shaRE.MatchString(c.Oracle.Launcher) {
			return errors.New("requires pinned launcher")
		}
	default:
		return errors.New("invalid oracle mode")
	}
	if c.Budget.TimeoutSeconds < 1 || c.Budget.TimeoutSeconds > 60 || c.Budget.MaxExecutions < 1 || c.Budget.MaxExecutions > 112 {
		return errors.New("invalid execution budget")
	}
	if len(c.Checks) < 1 || len(c.Checks) > 16 || len(c.Worlds) < 2 || len(c.Worlds) > 16 {
		return errors.New("need 1..16 checks and 2..16 worlds")
	}
	if len(c.Worlds)*4*len(c.Checks) > c.Budget.MaxExecutions {
		return errors.New("cohort potential executions exceed budget")
	}
	checks := map[string]Check{}
	required := false
	for _, check := range c.Checks {
		if !idRE.MatchString(check.ID) || checks[check.ID].ID != "" || !textOK(check.Description, 512) {
			return errors.New("invalid/duplicate check")
		}
		checks[check.ID] = check
		required = required || check.Required
	}
	h := c.Hypothesis
	out, ok := checks[h.Outcome]
	if !required || !ok || !out.Required || !idRE.MatchString(h.ID) || !idRE.MatchString(h.Variable) || !textOK(h.Claim, 2048) || !textOK(h.Refutation, 2048) || !safePath(h.ControlPath) || !safePath(h.ShamPath) || h.ControlPath == h.ShamPath || !shaRE.MatchString(h.From) || !shaRE.MatchString(h.To) || h.From == h.To {
		return errors.New("invalid required outcome or hypothesis")
	}
	ids, commits, strategies := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, w := range c.Worlds {
		if !idRE.MatchString(w.ID) || ids[w.ID] || !textOK(w.Strategy, 512) || strategies[w.Strategy] || !oidRE.MatchString(w.Baseline) || w.Baseline == c.Base || commits[w.Baseline] {
			return errors.New("invalid/duplicate world")
		}
		ids[w.ID] = true
		commits[w.Baseline] = true
		strategies[w.Strategy] = true
	}
	return nil
}
func keys(c Contract) []Trial {
	var trials []Trial
	for _, w := range c.Worlds {
		for _, arm := range []counterfactual.Arm{counterfactual.Baseline, counterfactual.Treatment, counterfactual.Sham, counterfactual.Revert} {
			var sha string
			if arm == counterfactual.Baseline {
				sha = w.Baseline
			}
			trials = append(trials, Trial{World: w.ID, Arm: arm, Commit: sha})
		}
	}
	return trials
}
func normalize(c Contract, b Binding) ([]Trial, error) {
	slots := keys(c)
	ids := map[string]int{}
	for i, s := range slots {
		ids[s.World+"/"+string(s.Arm)] = i
	}
	used := map[int]bool{}
	for _, t := range b.Trials {
		idx, ok := ids[t.World+"/"+string(t.Arm)]
		if !ok || used[idx] {
			return nil, errors.New("duplicate or unplanned trial")
		}
		used[idx] = true
		if t.Arm == counterfactual.Baseline && t.Commit != slots[idx].Commit {
			return nil, errors.New("baseline substitution")
		}
		if t.Commit != "" && !oidRE.MatchString(t.Commit) {
			return nil, errors.New("expected full trial commit id or missing result")
		}
		slots[idx].Commit = t.Commit
	}
	return slots, nil
}
func readStrict(b []byte, v any) error {
	if e := evidence.ValidateJSON(b); e != nil {
		return e
	}
	if e := validateShape(b, reflect.TypeOf(v).Elem()); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("additional JSON content")
	}
	return nil
}
func payload(v any) json.RawMessage {
	b, e := json.Marshal(v)
	if e != nil {
		panic("internal JSON encoding: " + e.Error())
	}
	return b
}
func put(s evidence.Store, kind string, parents []evidence.Digest, v any) (evidence.Digest, error) {
	return s.Put(evidence.Node{Schema: Schema, Kind: kind, Parents: parents, Payload: payload(v)})
}
func get(s evidence.Store, id evidence.Digest, kind string, v any) (evidence.Node, error) {
	n, e := s.Get(id)
	if e != nil {
		return n, e
	}
	if n.Kind != kind || n.Schema != Schema {
		return n, fmt.Errorf("expected %s node", kind)
	}
	return n, readStrict(n.Payload, v)
}

// Exact typed fields are mandatory unless tagged omitempty. This rejects
// case-folding aliases and missing booleans (e.g. an absent expected:false).
func validateShape(raw []byte, typ reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("null is not a typed field")
	}
	switch typ.Kind() {
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if e := json.Unmarshal(raw, &obj); e != nil {
			return e
		}
		known := map[string]bool{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			name := tag[0]
			if name == "" || name == "-" {
				return errors.New("internal schema has an untagged field")
			}
			known[name] = true
			value, ok := obj[name]
			if !ok {
				if len(tag) > 1 && tag[1] == "omitempty" {
					continue
				}
				return fmt.Errorf("missing required field %s", name)
			}
			if e := validateShape(value, f.Type); e != nil {
				return fmt.Errorf("%s: %w", name, e)
			}
		}
		for key := range obj {
			if !known[key] {
				return fmt.Errorf("unknown field %q", key)
			}
		}
	case reflect.Slice:
		var arr []json.RawMessage
		if e := json.Unmarshal(raw, &arr); e != nil {
			return e
		}
		for _, v := range arr {
			if e := validateShape(v, typ.Elem()); e != nil {
				return e
			}
		}
	}
	return nil
}
