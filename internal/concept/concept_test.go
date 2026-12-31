package concept

import (
	"reflect"
	"strings"
	"testing"
)

func eq(id string) Predicate                          { return Predicate{Op: "eq", Fact: id, Value: "yes"} }
func pred(op string, children ...Predicate) Predicate { return Predicate{Op: op, Children: children} }
func sample() Concept {
	return Concept{ID: "latency", Version: 1, Definition: "A latency claim", Scope: "cold starts", Applicability: eq("cold"), Support: eq("slow"), Refute: eq("fast")}
}

func TestAllAssessmentStates(t *testing.T) {
	c := sample()
	vals := []string{tTrue, tFalse, tUnknown}
	for _, a := range vals {
		for _, s := range vals {
			for _, r := range vals {
				var facts []Fact
				for i, v := range []string{a, s, r} {
					id := []string{"cold", "slow", "fast"}[i]
					switch v {
					case tTrue:
						facts = append(facts, Fact{id, "yes"})
					case tFalse:
						facts = append(facts, Fact{id, "no"})
					}
				}
				want := Assessment{"inconclusive", a, tUnknown, tUnknown}
				switch a {
				case tFalse:
					want.State = "not-applicable"
				case tTrue:
					want.Support, want.Refute = s, r
					switch {
					case s == tTrue && r == tTrue:
						want.State = "conflicting"
					case s == tTrue && r == tFalse:
						want.State = "supported"
					case s == tFalse && r == tTrue:
						want.State = "refuted"
					}
				}
				got, err := Assess(c, c.Scope, facts)
				if err != nil || got != want {
					t.Fatalf("a=%s s=%s r=%s: got %+v (%v), want %+v", a, s, r, got, err, want)
				}
			}
		}
	}
	for _, scope := range []string{"new scope", "Cold starts", c.Scope + " "} {
		got, err := Assess(c, scope, []Fact{{"cold", "yes"}, {"slow", "yes"}, {"fast", "yes"}})
		if err != nil || got != (Assessment{"not-applicable", tUnknown, tUnknown, tUnknown}) {
			t.Fatal(got, err)
		}
	}
}

func TestKleenePredicates(t *testing.T) {
	c := sample()
	check := func(p Predicate, want string) {
		t.Helper()
		c.Support = p
		got, err := Assess(c, c.Scope, []Fact{{"cold", "yes"}, {"a", "yes"}, {"b", "no"}})
		if err != nil || got.Support != want {
			t.Fatalf("%#v: %+v (%v), want %s", p, got, err, want)
		}
	}
	operands := []Predicate{eq("a"), eq("b"), eq("missing")}
	and := [3][3]string{{tTrue, tFalse, tUnknown}, {tFalse, tFalse, tFalse}, {tUnknown, tFalse, tUnknown}}
	or := [3][3]string{{tTrue, tTrue, tTrue}, {tTrue, tFalse, tUnknown}, {tTrue, tUnknown, tUnknown}}
	for i, a := range operands {
		check(pred("not", a), []string{tFalse, tTrue, tUnknown}[i])
		for j, b := range operands {
			check(pred("and", a, b), and[i][j])
			check(pred("or", a, b), or[i][j])
		}
	}
	check(pred("or", pred("and", eq("missing"), eq("a")), pred("not", eq("b")), eq("missing")), tTrue)
}

func TestInvalidPredicatesAndFacts(t *testing.T) {
	deep := eq("a")
	for i := 0; i < maxDepth; i++ {
		deep = pred("not", deep)
	}
	wide := pred("or", make([]Predicate, maxChildren+1)...)
	for i := range wide.Children {
		wide.Children[i] = eq("a")
	}
	bunch := pred("and", wide.Children[:maxChildren]...)
	huge := pred("or", make([]Predicate, maxChildren)...)
	for i := range huge.Children {
		huge.Children[i] = bunch
	}
	bad := []Predicate{
		deep, wide, huge, {Op: "shell"}, {Op: "eq", Fact: "../bad", Value: "v"}, {Op: "eq", Fact: "a"}, {Op: "eq", Fact: "a", Value: "y", Children: []Predicate{}},
		{Op: "and", Fact: "a", Children: []Predicate{eq("a"), eq("b")}}, {Op: "or", Value: "unused", Children: []Predicate{eq("a"), eq("b")}},
		pred("or", eq("a")), pred("and"), pred("not", eq("a"), eq("b")), pred("or", eq("cold"), Predicate{Op: "bad"}),
	}
	for _, p := range bad {
		c := sample()
		c.Refute = p
		if _, err := Assess(c, "different scope", nil); err == nil {
			t.Fatalf("accepted malformed predicate op %s", p.Op)
		}
	}
	for _, alter := range []func(*Concept){
		func(c *Concept) { c.Version = 0 }, func(c *Concept) { c.ID = "a/b" }, func(c *Concept) { c.Definition = " " },
		func(c *Concept) { c.Definition = strings.Repeat("a", 4097) }, func(c *Concept) { c.Scope = "\xff" },
		func(c *Concept) { c.Scope = strings.Repeat("s", 513) },
	} {
		c := sample()
		alter(&c)
		if c.Validate() == nil {
			t.Fatal("accepted bad concept")
		}
	}
	for _, facts := range [][]Fact{
		{{"x", "yes"}, {"x", "yes"}}, {{"x", "yes"}, {"x", "no"}}, {{"", "yes"}}, {{"x", " "}}, {{"x", "\xff"}}, make([]Fact, maxFacts+1),
	} {
		if _, err := Assess(sample(), "different scope", facts); err == nil {
			t.Fatal("accepted bad facts")
		}
	}
	facts := []Fact{{"slow", "YES"}, {"fast", "yes"}, {"cold", "yes"}}
	original := append([]Fact{}, facts...)
	got, err := Assess(sample(), sample().Scope, facts)
	if err != nil || got.State != "refuted" || !reflect.DeepEqual(original, facts) {
		t.Fatal(got, err)
	}
}
