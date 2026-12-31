package roleprotocol

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const separation = "procedural-unverified"

// Each role has exactly one output kind. The policy is returned with the
// brief; submission shape, not a keyword filter on its prose, enforces it.
type roleRule struct {
	stage      int
	role       Role
	kind       string
	capability string
	forbidden  string
}

var rules = [...]roleRule{
	{1, "navigator", "frame", "frame the task and its acceptance criteria", "select a winner or certify a result"},
	{2, "theorist", "hypothesis", "propose a falsifiable explanation", "declare that a hypothesis is verified"},
	{2, "foresight", "scenario", "describe a scenario, its horizon and its falsifier", "present a forecast as an observation"},
	{3, "builder", "artifact", "submit an implementation commit for independent review", "verify or approve the built artifact"},
	{4, "verifier", "observation", "judge a named commit against cited observation evidence", "author or change the artifact under review"},
	{4, "adversary", "challenge", "challenge a named commit and report a counterargument", "certify the artifact or substitute for evidence-based verification"},
}

func lookup(r Role) (roleRule, bool) {
	for _, row := range rules {
		if row.role == r {
			return row, true
		}
	}
	return roleRule{}, false
}

func Stage(r Role) int {
	row, _ := lookup(r)
	return row.stage
}

func RolesForStage(stage int) []Role {
	var result []Role
	for _, row := range rules {
		if row.stage == stage {
			result = append(result, row.role)
		}
	}
	return result
}

func Policy(r Role) (capabilities, forbidden []string) {
	row, ok := lookup(r)
	if !ok {
		return nil, nil
	}
	return []string{row.capability}, []string{row.forbidden, "read outside the frozen view", "promote or adopt an outcome"}
}

func hexID(s string, sizes ...int) bool {
	if !slices.Contains(sizes, len(s)) {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func text(s string) bool {
	return len(s) <= 4096 && utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

func label(s string) bool {
	return len(s) <= 128 && text(s) && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

func (a Assignment) validate() error {
	b := a.Budget
	if Stage(a.Role) == 0 || !label(a.Principal) || !label(a.Context) || a.Principal == a.Context {
		return errors.New("invalid role, principal or context")
	}
	if b.Calls < 1 || b.Calls > 10000 || b.Tokens < 1 || b.Tokens > 100000000 || b.Seconds < 1 || b.Seconds > 86400 {
		return errors.New("invalid assignment budget")
	}
	return nil
}

func digestList(xs []string, limit int) error {
	if xs == nil || len(xs) > limit {
		return fmt.Errorf("expected non-null array of at most %d digests", limit)
	}
	seen := make(map[string]bool, len(xs))
	for i, x := range xs {
		if !hexID(x, 64) || seen[x] {
			return fmt.Errorf("invalid or duplicate digest at index %d", i)
		}
		seen[x] = true
	}
	return nil
}

func (p Plan) Validate() error {
	if p.Schema != 1 || !text(p.Task) || !hexID(p.Base, 40, 64) || !hexID(p.Experiment, 64) || p.Scope != "contract:"+p.Experiment {
		return errors.New("invalid schema, task, base or experiment scope")
	}
	if err := digestList(p.Knowledge, 32); err != nil {
		return fmt.Errorf("knowledge: %w", err)
	}
	if len(p.Assignments) != len(rules) {
		return errors.New("assign exactly one slot per role")
	}
	roles := map[Role]bool{}
	labels := map[string]bool{}
	for _, a := range p.Assignments {
		if err := a.validate(); err != nil {
			return err
		}
		if roles[a.Role] || labels[a.Principal] || labels[a.Context] {
			return errors.New("duplicate role, principal or context")
		}
		roles[a.Role], labels[a.Principal], labels[a.Context] = true, true, true
	}
	return nil
}

func (v View) validate() error {
	if err := v.Assignment.validate(); err != nil {
		return err
	}
	if !hexID(v.Plan, 64) || v.Stage != Stage(v.Assignment.Role) || v.Separation != separation {
		return errors.New("invalid view plan, stage or separation")
	}
	if (v.Stage == 1 && v.Previous != "") || (v.Stage != 1 && !hexID(v.Previous, 64)) {
		return errors.New("invalid preceding stage reference")
	}
	capabilities, forbidden := Policy(v.Assignment.Role)
	if !slices.Equal(v.Capabilities, capabilities) || !slices.Equal(v.Forbidden, forbidden) {
		return errors.New("view policy does not match the frozen role")
	}
	return digestList(v.Allowed, 64)
}

// NewView copies the disclosed allowlist in caller order. The caller must load
// p by its digest and derive allowed/previous from verified protocol records.
func NewView(p Plan, planDigest, previous string, role Role, allowed []string) (View, error) {
	if err := p.Validate(); err != nil {
		return View{}, err
	}
	for _, a := range p.Assignments {
		if a.Role == role {
			capabilities, forbidden := Policy(role)
			v := View{Plan: planDigest, Previous: previous, Stage: Stage(role), Assignment: a,
				Allowed: allowed, Capabilities: capabilities, Forbidden: forbidden, Separation: separation}
			if err := v.validate(); err != nil {
				return View{}, err
			}
			v.Allowed = slices.Clone(allowed)
			return v, nil
		}
	}
	return View{}, errors.New("unplanned role")
}
