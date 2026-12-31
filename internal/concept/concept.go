// Package concept evaluates frozen predicates over explicitly scoped observations.
// Missing facts are unknown. No decision here establishes causation or transfers
// a finding to another scope.
package concept

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Fact struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

type Predicate struct {
	Op       string      `json:"op"`
	Fact     string      `json:"fact,omitempty"`
	Value    string      `json:"value,omitempty"`
	Children []Predicate `json:"children,omitempty"`
}

type Concept struct {
	ID            string    `json:"id"`
	Version       int       `json:"version"`
	Definition    string    `json:"definition"`
	Scope         string    `json:"scope"`
	Applicability Predicate `json:"applicability"`
	Support       Predicate `json:"support"`
	Refute        Predicate `json:"refute"`
}

type Assessment struct {
	State         string `json:"state"`
	Applicability string `json:"applicability"`
	Support       string `json:"support"`
	Refute        string `json:"refute"`
}

const (
	tTrue       = "true"
	tFalse      = "false"
	tUnknown    = "unknown"
	maxDepth    = 16
	maxChildren = 32
	maxNodes    = 256 // total across all three predicates
	maxFacts    = 256
)

var idPattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
var checkFactPattern = regexp.MustCompile("^check-[a-z][a-z0-9-]{0,63}$")

func factID(id string) bool { return idPattern.MatchString(id) || checkFactPattern.MatchString(id) }

func nonblank(s string, limit int) bool {
	return len(s) > 0 && len(s) <= limit && utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

// Validate checks every branch before evaluation (including unreachable ones).
// Identifiers use the experiment contract's lower-case ASCII grammar. Text
// limits are in bytes. AND/OR take 2..32 operands; NOT takes exactly one.
func (c Concept) Validate() error {
	if !idPattern.MatchString(c.ID) || c.Version < 1 || !nonblank(c.Definition, 4096) || !nonblank(c.Scope, 512) {
		return errors.New("invalid concept ID, version, definition or scope")
	}
	nodes := 0
	for _, p := range []Predicate{c.Applicability, c.Support, c.Refute} {
		if err := p.validate(1, &nodes); err != nil {
			return err
		}
	}
	return nil
}

func (p Predicate) validate(depth int, nodes *int) error {
	*nodes++
	if depth > maxDepth || *nodes > maxNodes {
		return errors.New("concept predicate exceeds size or depth limit")
	}
	switch p.Op {
	case "eq":
		if !factID(p.Fact) || !nonblank(p.Value, 256) || p.Children != nil {
			return errors.New("eq requires only a fact ID and nonblank value")
		}
		return nil
	case "and", "or", "not":
		n := len(p.Children)
		if p.Fact != "" || p.Value != "" || (p.Op == "not" && n != 1) || (p.Op != "not" && (n < 2 || n > maxChildren)) {
			return fmt.Errorf("invalid %s predicate operands", p.Op)
		}
	default:
		return errors.New("unknown predicate operator")
	}
	for _, child := range p.Children {
		if err := child.validate(depth+1, nodes); err != nil {
			return err
		}
	}
	return nil
}

func (p Predicate) eval(facts map[string]string) string {
	switch p.Op {
	case "eq":
		v, ok := facts[p.Fact]
		if !ok {
			return tUnknown
		}
		if v == p.Value {
			return tTrue
		}
		return tFalse
	case "not":
		switch p.Children[0].eval(facts) {
		case tTrue:
			return tFalse
		case tFalse:
			return tTrue
		default:
			return tUnknown
		}
	default: // AND/OR (Validate has checked all operators and arities).
		identity, decisive := tTrue, tFalse
		if p.Op == "or" {
			identity, decisive = tFalse, tTrue
		}
		result := identity
		for _, child := range p.Children {
			switch child.eval(facts) {
			case decisive:
				return decisive
			case tUnknown:
				result = tUnknown
			}
		}
		return result
	}
}

// Assess compares scope and fact values byte-for-byte. If scope differs, none
// of the predicates is evaluated. Support and refutation are not evaluated
// unless applicability is known true; "unknown" never means a negative result.
func Assess(c Concept, scope string, facts []Fact) (Assessment, error) {
	if err := c.Validate(); err != nil {
		return Assessment{}, err
	}
	if len(facts) > maxFacts {
		return Assessment{}, errors.New("too many facts")
	}
	observed := make(map[string]string, len(facts))
	for _, f := range facts {
		if !factID(f.ID) || !nonblank(f.Value, 256) {
			return Assessment{}, errors.New("invalid observed fact")
		}
		if _, exists := observed[f.ID]; exists {
			return Assessment{}, fmt.Errorf("duplicate fact %q", f.ID)
		}
		observed[f.ID] = f.Value
	}
	a := Assessment{State: "not-applicable", Applicability: tUnknown, Support: tUnknown, Refute: tUnknown}
	if scope != c.Scope {
		return a, nil
	}
	a.Applicability = c.Applicability.eval(observed)
	if a.Applicability == tFalse {
		return a, nil
	}
	a.State = "inconclusive"
	if a.Applicability == tUnknown {
		return a, nil
	}
	a.Support, a.Refute = c.Support.eval(observed), c.Refute.eval(observed)
	switch {
	case a.Support == tTrue && a.Refute == tTrue:
		a.State = "conflicting"
	case a.Support == tTrue && a.Refute == tFalse:
		a.State = "supported"
	case a.Support == tFalse && a.Refute == tTrue:
		a.State = "refuted"
	}
	return a, nil
}

// ReferencedFacts returns the validated concept's fact vocabulary.
func ReferencedFacts(c Concept) (map[string]bool, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	out := map[string]bool{}
	var walk func(Predicate)
	walk = func(p Predicate) {
		if p.Op == "eq" {
			out[p.Fact] = true
		}
		for _, x := range p.Children {
			walk(x)
		}
	}
	walk(c.Applicability)
	walk(c.Support)
	walk(c.Refute)
	return out, nil
}
