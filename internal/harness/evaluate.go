package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type Observation struct {
	Check       string `json:"check"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	Blob        string `json:"blob_sha256,omitempty"`
	Facts       []Fact `json:"facts,omitempty"`
	ValueSHA256 string `json:"value_sha256,omitempty"`
}
type Line struct {
	Strategy                string        `json:"strategy"`
	Commit                  string        `json:"commit"`
	Tree                    string        `json:"tree,omitempty"`
	Checks                  []Observation `json:"checks"`
	Assessment              string        `json:"assessment"`
	ChangedOnlyDeclaredPath bool          `json:"changed_only_declared_path,omitempty"`
}
type Finding struct {
	Concept            string   `json:"concept"`
	Version            int      `json:"version"`
	Check              string   `json:"check"`
	Signal             string   `json:"signal"`
	Strategies         []string `json:"strategies"`
	ConstraintEvidence []Fact   `json:"common_constraints,omitempty"`
	Hypothesis         string   `json:"hypothesis,omitempty"`
	Refutation         string   `json:"refutation,omitempty"`
}
type Comparison struct {
	Treatment string `json:"treatment"`
	Control   string `json:"control"`
	Check     string `json:"check"`
	Outcome   string `json:"outcome"`
}
type Report struct {
	Plan         Plan         `json:"plan"`
	Schema       int          `json:"schema"`
	Evaluator    string       `json:"evaluator"`
	ManifestHash string       `json:"manifest_sha256"`
	Manifest     Manifest     `json:"manifest"`
	Lines        []Line       `json:"lines"`
	Candidates   []Finding    `json:"attractor_candidates"`
	Comparisons  []Comparison `json:"comparisons"`
}

const evaluator = "attractor/json-tree/v1"

func pointer(v any, p string) (any, bool) {
	if p == "" {
		return v, true
	}
	for _, raw := range strings.Split(p[1:], "/") {
		k := strings.NewReplacer("~1", "/", "~0", "~").Replace(raw)
		switch t := v.(type) {
		case map[string]any:
			var ok bool
			v, ok = t[k]
			if !ok {
				return nil, false
			}
		case []any:
			i, e := strconv.Atoi(k)
			if e != nil || i < 0 || i >= len(t) || strconv.Itoa(i) != k {
				return nil, false
			}
			v = t[i]
		default:
			return nil, false
		}
	}
	return v, true
}
func evaluate(ctx context.Context, g Git, sha string, c Check) Observation {
	o := Observation{Check: c.ID, Status: "unknown"}
	b, reason, e := g.blob(ctx, sha, c.Path)
	if e != nil {
		o.Reason = "unreadable-or-over-limit"
		return o
	}
	o.Status = "fail"
	if reason != "" {
		o.Reason = reason
		return o
	}
	o.Blob = digest(b)
	var obj, want any
	if e = decode(b, &obj); e != nil {
		o.Reason = "invalid-json"
		return o
	}
	actual, found := pointer(obj, c.Pointer)
	if !found {
		o.Reason = "missing-pointer"
		return o
	}
	if e = decode(c.Equals, &want); e != nil {
		panic("validated expected JSON")
	}
	if !reflect.DeepEqual(actual, want) {
		o.Reason = "different-value"
		return o
	}
	o.Status = "pass"
	return o
}
func Evaluate(ctx context.Context, g Git, m Manifest) (Report, error) {
	r := Report{Schema: Schema, Evaluator: evaluator, Manifest: m, Candidates: []Finding{}, Comparisons: []Comparison{}}
	if e := m.Validate(); e != nil {
		return r, e
	}
	pins, err := getRuntime(ctx, m.External)
	if err != nil {
		return r, err
	}
	if m.External != nil {
		r.Evaluator = executableEvaluator
	}
	if e := g.commit(ctx, m.Base); e != nil {
		return r, e
	}
	b, e := json.Marshal(m)
	if e != nil {
		return r, e
	}
	r.ManifestHash = digest(b)
	ix := map[string]int{}
	for i, c := range m.Candidates {
		ix[c.Strategy] = i
	}
	histories := make([]map[string]bool, 0, len(m.Candidates))
	for _, c := range m.Candidates {
		if e := ctx.Err(); e != nil {
			return r, e
		}
		l := Line{Strategy: c.Strategy, Commit: c.Commit, Assessment: "eligible-for-human-review"}
		valid := c.Commit != m.Base && g.commit(ctx, c.Commit) == nil && g.ancestor(ctx, m.Base, c.Commit)
		if valid {
			tree, e := g.call(ctx, "rev-parse", c.Commit+"^{tree}")
			l.Tree = strings.TrimSpace(string(tree))
			valid = e == nil && oidRE.MatchString(l.Tree)
		}
		if valid && c.Intervention != nil {
			base := m.Candidates[ix[c.Intervention.Control]].Commit
			l.ChangedOnlyDeclaredPath = g.ancestor(ctx, base, c.Commit) && g.changedOnly(ctx, base, c.Commit, c.Intervention.Path)
			valid = l.ChangedOnlyDeclaredPath
		}
		for _, check := range m.Checks {
			o := Observation{Check: check.ID, Status: "unknown", Reason: "invalid-lineage-or-intervention"}
			if noResult(c.Commit) {
				o.Reason = c.Commit
			}
			if valid {
				if m.External != nil {
					o = runExecutable(ctx, g, c.Commit, check, *m.External, pins)
				} else {
					o = evaluate(ctx, g, c.Commit, check)
				}
			}
			l.Checks = append(l.Checks, o)
			if o.Status == "unknown" {
				l.Assessment = "unknown"
			} else if o.Status == "fail" && l.Assessment != "unknown" {
				l.Assessment = "failed"
			}
		}
		var history map[string]bool
		if valid && c.Intervention == nil {
			log, err := g.call(ctx, "rev-list", m.Base+".."+c.Commit)
			if err == nil {
				history = map[string]bool{}
				for _, sha := range strings.Fields(string(log)) {
					history[sha] = true
				}
			}
		}
		histories = append(histories, history)
		r.Lines = append(r.Lines, l)
	}
	for _, concept := range m.Concepts {
		groups := map[string][]string{}
		occupied := map[string]map[string]bool{}
		trees := map[string]map[string]bool{}
		for i, l := range r.Lines {
			if m.Candidates[i].Intervention != nil || l.Tree == "" || len(histories[i]) == 0 {
				continue
			}
			for _, o := range l.Checks {
				if o.Check == concept.Check && o.Status == "fail" {
					used := occupied[o.Reason]
					if used == nil {
						used = map[string]bool{}
						occupied[o.Reason] = used
						trees[o.Reason] = map[string]bool{}
					}
					overlap := trees[o.Reason][l.Tree]
					for sha := range histories[i] {
						if used[sha] {
							overlap = true
							break
						}
					}
					if overlap {
						continue
					}
					trees[o.Reason][l.Tree] = true
					for sha := range histories[i] {
						used[sha] = true
					}
					groups[o.Reason] = append(groups[o.Reason], l.Strategy)
				}
			}
		}
		keys := []string{}
		for k := range groups {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines := groups[k]
			if len(lines) >= concept.MinStrategies {
				f := Finding{Concept: concept.ID, Version: concept.Version, Check: concept.Check, Signal: k, Strategies: lines}
				if m.External != nil {
					f.ConstraintEvidence = commonFacts(r.Lines, lines, concept.Check)
					if len(f.ConstraintEvidence) > 0 {
						f.Hypothesis = "Shared observed preconditions may explain the matching failure; test one declared dependency or constraint against a fixed control."
					}
					f.Refutation = concept.Refutation
				}
				r.Candidates = append(r.Candidates, f)
			}
		}
	}
	for i, c := range m.Candidates {
		if c.Intervention == nil {
			continue
		}
		control := r.Lines[ix[c.Intervention.Control]]
		treat := r.Lines[i]
		for k, after := range treat.Checks {
			before := control.Checks[k]
			verdict := "unchanged"
			switch {
			case before.Status == "unknown" || after.Status == "unknown":
				verdict = "unknown"
			case before.Status == "fail" && after.Status == "pass":
				verdict = "recovered"
			case before.Status == "pass" && after.Status == "fail":
				verdict = "regressed"
			case before.Reason != after.Reason:
				verdict = "different-failure"
			}
			r.Comparisons = append(r.Comparisons, Comparison{c.Strategy, control.Strategy, after.Check, verdict})
		}
	}
	if e := ctx.Err(); e != nil {
		return r, e
	}
	return r, nil
}
func Encode(v any) ([]byte, error) {
	b, e := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), e
}

// Receipts are append-only by convention and content-addressed; no raw repository content is stored.
func Save(dir string, r Report) (string, error) {
	b, e := Encode(r)
	if e != nil {
		return "", e
	}
	if len(b) > limit {
		return "", errors.New("receipt exceeds 1 MiB; reduce manifest")
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	f := filepath.Join(dir, digest(b)+".json")
	e = writeNew(f, b)
	if os.IsExist(e) {
		old, err := os.ReadFile(f)
		if err != nil || digest(old) != digest(b) {
			return "", errors.New("existing receipt differs")
		}
		e = nil
	}
	return f, e
}
func Verify(ctx context.Context, g Git, file string) (Report, error) {
	var old Report
	b, e := Load(file, &old)
	if e != nil {
		return old, e
	}
	if filepath.Base(file) != digest(b)+".json" {
		return old, errors.New("receipt name/content mismatch")
	}
	ids := Bindings{}
	for _, line := range old.Manifest.Candidates {
		ids[line.Strategy] = line.Commit
	}
	r, e := Run(ctx, g, old.Plan, ids)
	if e != nil {
		return old, e
	}
	now, e := Encode(r)
	if e != nil || digest(now) != digest(b) {
		return old, errors.New("replay differs from receipt")
	}
	return r, nil
}

type Proposal struct {
	Schema    int     `json:"schema"`
	Status    string  `json:"status"`
	Receipt   string  `json:"receipt"`
	Replaces  int     `json:"replaces"`
	Proposed  Concept `json:"proposed"`
	Rationale string  `json:"rationale"`
}

func Propose(ctx context.Context, g Git, receipt, spec, why string) (Proposal, error) {
	var p Proposal
	r, e := Verify(ctx, g, receipt)
	if e != nil {
		return p, e
	}
	var c Concept
	if _, e := Load(spec, &c); e != nil {
		return p, e
	}
	if strings.TrimSpace(why) == "" {
		return p, errors.New("provide rationale")
	}
	m := r.Manifest
	replaces := 0
	for i, old := range m.Concepts {
		if old.ID == c.ID {
			replaces = old.Version
			m.Concepts = append([]Concept(nil), m.Concepts...)
			m.Concepts[i] = c
			break
		}
	}
	if replaces == 0 {
		m.Concepts = append(m.Concepts, c)
	}
	if c.Version != replaces+1 {
		return p, fmt.Errorf("expected version %d", replaces+1)
	}
	if e = m.Validate(); e != nil {
		return p, e
	}
	return Proposal{Schema, "pending-human-review", filepath.Base(receipt), replaces, c, why}, nil
}
