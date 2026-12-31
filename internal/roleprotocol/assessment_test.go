package roleprotocol_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func ptr[T any](v T) *T { return &v }

func submitted(v rp.View) rp.Submission {
	s := rp.Submission{View: d3, Role: v.Assignment.Role, Principal: v.Assignment.Principal, Context: v.Assignment.Context,
		Reads: []string{d1}, State: "submitted", Statement: "A scoped claim", Usage: rp.Usage{Calls: ptr(0), Tokens: ptr(int64(128)), Seconds: ptr(30)}}
	switch s.Role {
	case "navigator":
		s.Kind = "frame"
	case "builder":
		s.Kind = "artifact"
		s.Commit = commit
	case "theorist":
		s.Kind = "hypothesis"
		s.Falsifier = "An opposite observation"
	case "foresight":
		s.Kind = "scenario"
		s.Falsifier = "The observable outcome does not occur"
		s.Horizon = "Within 10 trials"
	case "verifier":
		s.Kind = "observation"
		s.Commit = commit
		s.Evidence = d2
		s.Judgment = "pass"
	case "adversary":
		s.Kind = "challenge"
		s.Commit = commit
		s.Judgment = "fail"
	}
	return s
}

func expectError(t *testing.T, v rp.View, s rp.Submission) {
	t.Helper()
	a, err := rp.Assess(v, d3, s)
	if err == nil || a != (rp.Assessment{}) {
		t.Fatalf("wanted malformed data error and zero assessment, got %+v, %v", a, err)
	}
}

func check(t *testing.T, v rp.View, s rp.Submission, state, budget string) {
	t.Helper()
	a, err := rp.Assess(v, d3, s)
	if err != nil || a.State != state || a.Budget != budget || a.Role != s.Role || a.Reason == "" {
		t.Fatalf("want %s, %s, got %+v, %v", state, budget, a, err)
	}
}

func TestAllRolesOutputAuthority(t *testing.T) {
	for _, a := range plan().Assignments {
		t.Run(string(a.Role), func(t *testing.T) {
			v := view(t, a.Role)
			good := submitted(v)
			check(t, v, good, "submitted", "within-declared-limit")

			// Each structured output field has a positive or a negative
			// requirement: adding an ungranted field is as invalid as omission.
			for name, edit := range map[string]func(*rp.Submission){
				"commit": func(s *rp.Submission) {
					if s.Commit != "" {
						s.Commit = ""
					} else {
						s.Commit = commit
					}
				},
				"evidence": func(s *rp.Submission) {
					if s.Evidence != "" {
						s.Evidence = ""
					} else {
						s.Evidence = d2
					}
				},
				"judgment": func(s *rp.Submission) {
					if s.Judgment != "" {
						s.Judgment = ""
					} else {
						s.Judgment = "pass"
					}
				},
				"falsifier": func(s *rp.Submission) {
					if s.Falsifier != "" {
						s.Falsifier = "  "
					} else {
						s.Falsifier = "unexpected"
					}
				},
				"horizon": func(s *rp.Submission) {
					if s.Horizon != "" {
						s.Horizon = ""
					} else {
						s.Horizon = "unexpected"
					}
				},
				"kind": func(s *rp.Submission) { s.Kind = "decision" },
				"other role's kind": func(s *rp.Submission) {
					if s.Kind == "observation" {
						s.Kind = "artifact"
					} else {
						s.Kind = "observation"
					}
				},
				"blank claim":     func(s *rp.Submission) { s.Statement = " \n" },
				"oversized claim": func(s *rp.Submission) { s.Statement = strings.Repeat("x", 4097) },
				"pretend success": func(s *rp.Submission) { s.State = "accepted" },
			} {
				t.Run(name, func(t *testing.T) {
					s := good
					edit(&s)
					if name == "evidence" && s.Role == "builder" {
						// The pure model only checks complete receipt syntax.
						// The role CLI verifies exact controller provenance.
						check(t, v, s, "submitted", "within-declared-limit")
						s.Evidence = commit
					}
					expectError(t, v, s)
				})
			}
			if good.Commit != "" {
				s := good
				s.Commit = d1
				check(t, v, s, "submitted", "within-declared-limit")
				s.Commit = commit[1:]
				expectError(t, v, s)
			}
			if good.Evidence != "" {
				s := good
				s.Evidence = commit
				expectError(t, v, s)
			}
			if good.Judgment != "" {
				for _, j := range []string{"pass", "fail", "unknown"} {
					s := good
					s.Judgment = j
					check(t, v, s, "submitted", "within-declared-limit")
				}
				s := good
				s.Judgment = "deploy"
				expectError(t, v, s)
			}
		})
	}
}

func TestViewBindingAndDeclaredReadBoundary(t *testing.T) {
	v := view(t, "verifier")
	s := submitted(v)
	for _, mutate := range []func(*rp.View){
		func(v *rp.View) { v.Plan = commit }, func(v *rp.View) { v.Separation = "authenticated" },
		func(v *rp.View) { v.Stage = 3 }, func(v *rp.View) { v.Previous = "" },
		func(v *rp.View) { v.Capabilities = []string{"promote"} }, func(v *rp.View) { v.Forbidden = nil },
		func(v *rp.View) { v.Allowed = nil }, func(v *rp.View) { v.Assignment.Budget.Calls = -1 },
	} {
		vv := v
		mutate(&vv)
		expectError(t, vv, s)
	}
	other := s
	other.Role = "builder"
	expectError(t, v, other)
	other = s
	other.View = d2
	expectError(t, v, other)
	other = s
	other.View = commit
	if _, err := rp.Assess(v, commit, other); err == nil {
		t.Fatal("matching abbreviated references were accepted")
	}

	for _, mutate := range []func(*rp.Submission){
		func(s *rp.Submission) { s.Reads = append(s.Reads, d3) },
		func(s *rp.Submission) { s.Reads = nil },
		func(s *rp.Submission) { s.Principal = "principal-builder" },
		func(s *rp.Submission) { s.Context = "context-builder" },
	} {
		ss := s
		mutate(&ss)
		check(t, v, ss, "contaminated", "within-declared-limit")
	}
	s.Reads = []string{}
	check(t, v, s, "submitted", "within-declared-limit")
	s.Reads = []string{d2, d1, d2}
	check(t, v, s, "submitted", "within-declared-limit")
	s.Reads = []string{commit}
	expectError(t, v, s)
}

func TestNonSubmittedSlotsCannotSmuggleAnOutput(t *testing.T) {
	v := view(t, "verifier")
	for _, state := range []string{"unavailable", "contaminated"} {
		s := rp.Submission{View: d3, Role: "verifier", Principal: v.Assignment.Principal, Context: v.Assignment.Context, Reads: []string{}, State: state}
		check(t, v, s, state, "unknown")
		s.Statement = "Declared unavailability or exposure"
		check(t, v, s, state, "unknown")
		for _, add := range []func(*rp.Submission){
			func(s *rp.Submission) { s.Kind = "observation" }, func(s *rp.Submission) { s.Commit = commit },
			func(s *rp.Submission) { s.Evidence = d2 }, func(s *rp.Submission) { s.Judgment = "unknown" },
			func(s *rp.Submission) { s.Falsifier = "if so" }, func(s *rp.Submission) { s.Horizon = "today" },
		} {
			ss := s
			add(&ss)
			expectError(t, v, ss)
		}
		s.Reads = []string{d3}
		check(t, v, s, "contaminated", "unknown")
	}
}

func TestUsageBudgetIsNotInferred(t *testing.T) {
	v := view(t, "builder")
	s := submitted(v)
	cap := v.Assignment.Budget
	s.Usage = rp.Usage{Calls: ptr(cap.Calls), Tokens: ptr(cap.Tokens), Seconds: ptr(cap.Seconds)}
	check(t, v, s, "submitted", "within-declared-limit")
	s.Usage = rp.Usage{Calls: ptr(0), Tokens: ptr(int64(0)), Seconds: ptr(0)}
	check(t, v, s, "submitted", "within-declared-limit")
	for _, u := range []rp.Usage{{}, {Calls: ptr(1), Tokens: ptr(int64(1))}, {Seconds: ptr(0)}} {
		s.Usage = u
		check(t, v, s, "submitted", "unknown")
	}
	for _, u := range []rp.Usage{{Calls: ptr(cap.Calls + 1)}, {Tokens: ptr(cap.Tokens + 1)}, {Seconds: ptr(cap.Seconds + 1)}} {
		s.Usage = u
		check(t, v, s, "contaminated", "over-budget")
	}
	for _, u := range []rp.Usage{{Calls: ptr(-1)}, {Tokens: ptr(int64(-1))}, {Seconds: ptr(-1), Calls: ptr(cap.Calls + 1)}} {
		s.Usage = u
		expectError(t, v, s)
	}
}

func TestWireKeysAndUnknownUsage(t *testing.T) {
	cases := []struct {
		v    any
		keys string
	}{
		{rp.Plan{}, "schema task scope base experiment knowledge assignments"},
		{rp.Assignment{}, "role principal context budget"}, {rp.Budget{}, "calls tokens seconds"},
		{rp.View{}, "plan previous stage assignment allowed capabilities forbidden separation"},
		{rp.Submission{}, "view role principal context reads state kind statement commit evidence judgment falsifier horizon usage"},
		{rp.Assessment{}, "role state budget reason"},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.v)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		want := strings.Fields(tc.keys)
		slices.Sort(want)
		if !slices.Equal(slices.Sorted(maps.Keys(m)), want) {
			t.Errorf("wire key mismatch: %s", b)
		}
	}
	b, err := json.Marshal(rp.Usage{Calls: ptr(0)})
	if err != nil || string(b) != `{"calls":0,"tokens":null,"seconds":null}` {
		t.Fatalf("zero/unknown conflated: %s %v", b, err)
	}
}
