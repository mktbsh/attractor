package roleprotocol_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

var (
	d1     = strings.Repeat("a", 64)
	d2     = strings.Repeat("b", 64)
	d3     = strings.Repeat("c", 64)
	commit = strings.Repeat("e", 40)
)

func plan() rp.Plan {
	p := rp.Plan{
		Schema: 1, Task: "test the scoped contract", Scope: "contract:" + d1, Base: commit,
		Experiment: d1, Knowledge: []string{},
	}
	for _, r := range []rp.Role{"adversary", "foresight", "theorist", "builder", "navigator", "verifier"} {
		p.Assignments = append(p.Assignments, rp.Assignment{
			Role: r, Principal: "principal-" + string(r), Context: "context-" + string(r),
			Budget: rp.Budget{Calls: 2, Tokens: 128, Seconds: 30},
		})
	}
	return p
}

func view(t *testing.T, role rp.Role) rp.View {
	t.Helper()
	prev := d3
	if role == "navigator" {
		prev = ""
	}
	v, err := rp.NewView(plan(), d1, prev, role, []string{d2, d1})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPlan(t *testing.T) {
	for name, mutate := range map[string]func(*rp.Plan){
		"schema": func(p *rp.Plan) { p.Schema = 2 }, "blank task": func(p *rp.Plan) { p.Task = " \t" },
		"long task":  func(p *rp.Plan) { p.Task = strings.Repeat("x", 4097) },
		"short base": func(p *rp.Plan) { p.Base = commit[:39] }, "uppercase base": func(p *rp.Plan) { p.Base = strings.ToUpper(commit) },
		"scope substitution":     func(p *rp.Plan) { p.Scope = "contract:" + d2 },
		"bad experiment":         func(p *rp.Plan) { p.Experiment = commit; p.Scope = "contract:" + commit },
		"null knowledge":         func(p *rp.Plan) { p.Knowledge = nil },
		"duplicate knowledge":    func(p *rp.Plan) { p.Knowledge = []string{d1, d1} },
		"short knowledge":        func(p *rp.Plan) { p.Knowledge = []string{commit} },
		"knowledge cap":          func(p *rp.Plan) { p.Knowledge = digests(33) },
		"missing slot":           func(p *rp.Plan) { p.Assignments = p.Assignments[:5] },
		"extra slot":             func(p *rp.Plan) { p.Assignments = append(p.Assignments, p.Assignments[0]) },
		"duplicate slot":         func(p *rp.Plan) { p.Assignments[0].Role = p.Assignments[1].Role },
		"unknown role":           func(p *rp.Plan) { p.Assignments[0].Role = "operator" },
		"empty principal":        func(p *rp.Plan) { p.Assignments[0].Principal = "" },
		"opaque label ambiguity": func(p *rp.Plan) { p.Assignments[0].Context = " " + p.Assignments[3].Context },
		"review own work":        func(p *rp.Plan) { p.Assignments[5].Principal = p.Assignments[3].Principal },
		"share context":          func(p *rp.Plan) { p.Assignments[5].Context = p.Assignments[3].Context },
		"cross slot label reuse": func(p *rp.Plan) { p.Assignments[5].Context = p.Assignments[3].Principal },
		"zero calls":             func(p *rp.Plan) { p.Assignments[0].Budget.Calls = 0 },
		"zero tokens":            func(p *rp.Plan) { p.Assignments[0].Budget.Tokens = 0 },
		"zero seconds":           func(p *rp.Plan) { p.Assignments[0].Budget.Seconds = 0 },
		"call cap":               func(p *rp.Plan) { p.Assignments[0].Budget.Calls = 10001 },
		"token cap":              func(p *rp.Plan) { p.Assignments[0].Budget.Tokens = 100000001 },
		"time cap":               func(p *rp.Plan) { p.Assignments[0].Budget.Seconds = 86401 },
	} {
		t.Run(name, func(t *testing.T) {
			p := plan()
			mutate(&p)
			if p.Validate() == nil {
				t.Fatal("invalid plan passed")
			}
		})
	}
	for _, b := range []rp.Budget{{Calls: 1, Tokens: 1, Seconds: 1}, {Calls: 10000, Tokens: 100000000, Seconds: 86400}} {
		p := plan()
		p.Knowledge = digests(32)
		p.Base = d1
		p.Assignments[0].Budget = b
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func digests(n int) []string {
	xs := make([]string, n)
	for i := range xs {
		xs[i] = fmt.Sprintf("%064x", i)
	}
	return xs
}

func TestOrderingAndIsolation(t *testing.T) {
	orders := [][]rp.Role{nil, {"navigator"}, {"theorist", "foresight"}, {"builder"}, {"verifier", "adversary"}, nil}
	for stage, expected := range orders {
		rs := rp.RolesForStage(stage)
		if !slices.Equal(rs, expected) {
			t.Fatalf("stage %d got %v", stage, rs)
		}
		for i, r := range rs {
			if rp.Stage(r) != stage {
				t.Errorf("wrong stage for %q", r)
			}
			v := view(t, r)
			capabilities, forbidden := rp.Policy(r)
			if len(capabilities) == 0 || len(forbidden) == 0 || !slices.Equal(capabilities, v.Capabilities) || !slices.Equal(forbidden, v.Forbidden) || v.Separation != "procedural-unverified" {
				t.Fatal("missing policy")
			}
			capabilities[0] = "tampered"
			forbidden[0] = "tampered"
			if v.Capabilities[0] == "tampered" || v.Forbidden[0] == "tampered" {
				t.Fatal("shared policy slice")
			}
			rs[i] = "unplanned"
		}
		if !slices.Equal(rp.RolesForStage(stage), expected) {
			t.Fatal("shared stage slice")
		}
	}
	if c, f := rp.Policy("unplanned"); len(c) != 0 || len(f) != 0 {
		t.Fatal("unplanned role has a policy")
	}
	if rp.Stage("unplanned") != 0 {
		t.Fatal("unknown stage granted")
	}

	xs := digests(64)
	v, err := rp.NewView(plan(), d1, d2, "builder", xs)
	if err != nil || !slices.Equal(v.Allowed, xs) {
		t.Fatalf("lost order or entries: %v", err)
	}
	xs[0] = d1
	if v.Allowed[0] == d1 {
		t.Fatal("view aliases caller slice")
	}
	v, err = rp.NewView(plan(), d1, "", "navigator", []string{})
	if err != nil || v.Allowed == nil {
		t.Fatalf("explicit empty allowed must survive: %v", err)
	}
}

func TestRejectIllFormedViews(t *testing.T) {
	for _, tc := range []struct {
		role       rp.Role
		plan, prev string
		allowed    []string
	}{
		{"navigator", d1, d2, []string{}}, {"theorist", d1, "", []string{}}, {"builder", d1, commit, []string{}},
		{"verifier", strings.ToUpper(d1), d2, []string{}}, {"unknown", d1, d2, []string{}},
		{"builder", d1, d2, nil}, {"builder", d1, d2, []string{d1, d1}}, {"builder", d1, d2, []string{commit}}, {"builder", d1, d2, digests(65)},
	} {
		if _, err := rp.NewView(plan(), tc.plan, tc.prev, tc.role, tc.allowed); err == nil {
			t.Errorf("invalid view accepted: %+v", tc)
		}
	}
	p := plan()
	p.Assignments[0].Role = "invalid"
	if _, err := rp.NewView(p, d1, "", "navigator", []string{}); err == nil {
		t.Fatal("unrelated invalid plan slot not checked")
	}
}
