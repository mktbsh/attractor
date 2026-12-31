package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// A plan is sealed before dispatch. Only candidate commit identifiers may be rebound at run time.
type Slot struct {
	Strategy     string        `json:"strategy"`
	Approach     string        `json:"approach"`
	Intervention *Intervention `json:"intervention,omitempty"`
}
type Plan struct {
	External *External `json:"external,omitempty"`
	Prior    *Prior    `json:"prior,omitempty"`
	Schema   int       `json:"schema"`
	Task     string    `json:"task"`
	Base     string    `json:"base"`
	Checks   []Check   `json:"checks"`
	Concepts []Concept `json:"concepts"`
	Slots    []Slot    `json:"slots"`
}
type Bindings map[string]string

func (p Plan) Bind(ids Bindings) (Manifest, error) {
	m := Manifest{External: p.External, Schema: p.Schema, Task: p.Task, Base: p.Base, Checks: p.Checks, Concepts: p.Concepts}
	if len(p.Slots) != len(ids) {
		return m, errors.New("need exactly one commit per planned strategy")
	}
	if p.Prior != nil {
		if _, e := p.previous(); e != nil {
			return m, e
		}
		for id, sha := range p.Prior.Fixed {
			if (!oidRE.MatchString(sha) && !noResult(sha)) || ids[id] != sha {
				return m, errors.New("prior binding changed or missing")
			}
		}
	}
	approaches := map[string]bool{}
	for _, s := range p.Slots {
		a := strings.TrimSpace(s.Approach)
		if a == "" || approaches[a] {
			return m, errors.New("each strategy needs a distinct approach")
		}
		approaches[a] = true
		m.Candidates = append(m.Candidates, Candidate{s.Strategy, ids[s.Strategy], s.Intervention})
	}
	return m, m.Validate()
}
func (p Plan) Validate() error {
	dummy := Bindings{}
	for _, s := range p.Slots {
		dummy[s.Strategy] = "unavailable:no-commit"
	}
	if p.Prior != nil {
		for id, sha := range p.Prior.Fixed {
			dummy[id] = sha
		}
	}
	_, e := p.Bind(dummy)
	return e
}
func (p Plan) Hash() (string, error) {
	if e := p.Validate(); e != nil {
		return "", e
	}
	b, e := Encode(p)
	return digest(b), e
}
func Seal(dir string, p Plan) (string, error) {
	if p.Prior != nil {
		return "", errors.New("use extend with a verified receipt to create a follow-up plan")
	}
	return sealFrozen(dir, p)
}
func sealFrozen(dir string, p Plan) (string, error) {
	h, e := p.Hash()
	if e != nil {
		return "", e
	}
	b, e := Encode(p)
	if e != nil {
		return "", e
	}
	if len(b) > limit {
		return "", errors.New("plan exceeds 1 MiB")
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	f := filepath.Join(dir, h+".plan.json")
	e = writeNew(f, b)
	if os.IsExist(e) {
		_, e = OpenPlan(f)
	}
	return f, e
}
func OpenPlan(file string) (Plan, error) {
	var p Plan
	b, e := Load(file, &p)
	if e != nil {
		return p, e
	}
	h, e := p.Hash()
	if e != nil || filepath.Base(file) != h+".plan.json" || digest(b) != h {
		return p, errors.New("sealed plan name/content mismatch")
	}
	return p, nil
}
func (p Plan) Brief(strategy string) (any, error) {
	return p.brief(strategy, "Work in your assigned checkout. Commit your result and return the full SHA. Do not alter the evaluator or promote any result.")
}
func (p Plan) brief(strategy, delivery string) (any, error) {
	for _, s := range p.Slots {
		if s.Strategy == strategy {
			h, e := p.Hash()
			return struct {
				External *External `json:"external,omitempty"`
				Plan     string    `json:"plan_sha256"`
				Task     string    `json:"task"`
				Base     string    `json:"base"`
				Slot     Slot      `json:"slot"`
				Checks   []Check   `json:"checks"`
				Concepts []Concept `json:"concepts"`
				Delivery string    `json:"delivery"`
			}{p.External, h, p.Task, p.Base, s, p.Checks, p.Concepts, delivery}, e
		}
	}
	return nil, errors.New("unknown strategy")
}
func Run(ctx context.Context, g Git, p Plan, ids Bindings) (Report, error) {
	m, e := p.Bind(ids)
	if e != nil {
		return Report{}, e
	}
	if e = verifyPrior(ctx, g, p); e != nil {
		return Report{}, e
	}
	r, e := Evaluate(ctx, g, m)
	if e != nil {
		return r, e
	}
	r.Plan = p
	return r, nil
}
