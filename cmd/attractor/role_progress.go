package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// Progress is a projection of a single operator-selected root. There is no
// scan for latest, no mutable session cursor or cross-plan lookup.
type roleProgress struct {
	Root         evidence.Digest `json:"root"`
	Plan         evidence.Digest `json:"plan"`
	State        string          `json:"state"`
	Stage        int             `json:"stage"`
	ClosedStages int             `json:"closed_stages"`
	NextStage    int             `json:"next_stage"`
	Roles        []rp.Role       `json:"roles"`
	NextRoles    []rp.Role       `json:"next_roles"`
	Decision     string          `json:"decision"`
	Separation   string          `json:"separation"`
	Integrity    string          `json:"integrity"`
}

type roleAdvance struct {
	Close     evidence.Digest `json:"close"`
	Open      evidence.Digest `json:"open"`
	Stage     int             `json:"stage"`
	NextStage int             `json:"next_stage"`
	NextRoles []rp.Role       `json:"next_roles"`
	Decision  string          `json:"decision"`
}

func roleList(stage int) []rp.Role {
	roles := rp.RolesForStage(stage)
	if roles == nil {
		return []rp.Role{}
	}
	return roles
}

func selectedRoleProgress(s evidence.Store, root evidence.Digest) (roleProgress, error) {
	p := roleProgress{Root: root, Roles: []rp.Role{}, NextRoles: []rp.Role{}, Separation: "procedural-unverified", Integrity: "verified-saved-claims"}
	n, e := s.Get(root)
	if e != nil {
		return p, e
	}
	switch n.Kind {
	case "role-plan":
		st, e := readRolePlan(s, root)
		if e != nil {
			return p, e
		}
		p.Plan = st.PlanID
		p.State = "ready-to-open"
		p.NextStage = 1
		p.NextRoles = roleList(1)
	case "role-open":
		st, e := loadRoleOpen(s, root, 1)
		if e != nil {
			return p, e
		}
		p.Plan = st.PlanID
		p.State = "open"
		p.Stage = st.Open.Stage
		p.ClosedStages = len(st.History)
		p.Roles = roleList(p.Stage)
	case "role-close":
		st, close, e := loadRoleClose(s, root, 1)
		if e != nil {
			return p, e
		}
		p.Plan = st.PlanID
		p.Stage = st.Open.Stage
		p.ClosedStages = len(st.History)
		p.Decision = close.Decision
		if p.Stage == 4 {
			p.State = "complete"
		} else {
			p.State = "closed"
			p.NextStage = p.Stage + 1
			p.NextRoles = roleList(p.NextStage)
		}
	default:
		return p, errors.New("progress needs an exact role plan, open or close")
	}
	return p, nil
}

func advanceAfterClose(ctx context.Context, s evidence.Store, st roleState, id evidence.Digest, c roleClose) (roleAdvance, error) {
	out := roleAdvance{Close: id, Stage: st.Open.Stage, Decision: c.Decision, NextRoles: []rp.Role{}}
	if st.Open.Stage == 4 {
		return out, nil
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	if st.Open.Stage < 1 || st.Open.Stage > 4 {
		return out, fmt.Errorf("invalid stage %d", st.Open.Stage)
	}
	o := roleOpen{Plan: st.PlanID, Previous: id, Stage: st.Open.Stage + 1}
	next, e := rolePut(s, "role-open", openParents(o), o)
	if e != nil {
		return out, e
	}
	out.Open = next
	out.NextStage = o.Stage
	out.NextRoles = roleList(o.Stage)
	return out, nil
}

// A new transition command must have exactly one explicit selector per
// required argument. Match Go flag's single/double-dash and equals syntax
// without inheriting its last-value-wins behavior; reject unrelated options
// and missing values before any evidence is opened or written.
func validateTransitionFlags(command string, args []string) error {
	required := map[string]bool{"store": false, "id": false}
	if command == "advance" {
		required["input"] = false
	}
	for i := 0; i < len(args); i++ {
		raw := args[i]
		if !strings.HasPrefix(raw, "-") {
			return errors.New("expected explicit transition selector")
		}
		key, value, has := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(raw, "-"), "-"), "=")
		seen, allowed := required[key]
		if !allowed || seen {
			return fmt.Errorf("unexpected or duplicate transition selector %q", key)
		}
		if !has {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("missing value for transition selector %q", key)
			}
			value = args[i]
		}
		if value == "" {
			return fmt.Errorf("empty transition selector %q", key)
		}
		required[key] = true
	}
	for _, key := range []string{"store", "id", "input"} {
		if seen, ok := required[key]; ok && !seen {
			return fmt.Errorf("missing transition selector %q", key)
		}
	}
	return nil
}
