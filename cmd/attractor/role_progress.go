package main

import (
	"context"
	"errors"
	"fmt"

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
