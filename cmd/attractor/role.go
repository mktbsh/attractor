package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	"github.com/mktbsh/attractor/internal/harness"
	"github.com/mktbsh/attractor/internal/memory"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// All stages are selected immutable roots. A different historical open may
// yield a fork; it cannot amend the already selected close. No system clock,
// identity attestation, process sandbox, or shared mutable workflow registry.
type roleOpen struct {
	Plan     evidence.Digest `json:"plan"`
	Previous evidence.Digest `json:"previous"`
	Stage    int             `json:"stage"`
}
type roleReport struct {
	Role       rp.Role         `json:"role"`
	Submission evidence.Digest `json:"submission"`
	Assessment rp.Assessment   `json:"assessment"`
}
type scenarioReport struct {
	Falsifier string `json:"falsifier"`
	Horizon   string `json:"horizon"`
	State     string `json:"state"`
}
type roleClose struct {
	Open     evidence.Digest `json:"open"`
	Rows     []roleReport    `json:"rows"`
	Scenario scenarioReport  `json:"scenario"`
	Decision string          `json:"decision"`
}
type roleState struct {
	PlanID      evidence.Digest
	Plan        rp.Plan
	Contract    experiment.Contract
	Open        roleOpen
	OpenID      evidence.Digest
	History     []roleClose
	Submissions map[rp.Role]rp.Submission
	IDs         map[rp.Role]evidence.Digest
	Assessments map[rp.Role]rp.Assessment
}
type viewItem struct {
	ID      evidence.Digest `json:"id"`
	Kind    string          `json:"kind"`
	Content any             `json:"content"`
}
type roleBrief struct {
	ID        evidence.Digest    `json:"view"`
	View      rp.View            `json:"assignment_view"`
	Task      string             `json:"task"`
	Scope     string             `json:"scope"`
	Base      string             `json:"base"`
	Checks    []experiment.Check `json:"checks"`
	Knowledge []viewItem         `json:"knowledge"`
	Delivery  string             `json:"delivery"`
}

func rolePut(s evidence.Store, kind string, parents []evidence.Digest, v any) (evidence.Digest, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return s.Put(evidence.Node{Schema: 1, Kind: kind, Parents: parents, Payload: b})
}

// Exact canonical typed shape includes nullable usage counters only. The
// evidence store checks each byte digest and rejects duplicate object keys.
func roleDecode(raw []byte, out any) error {
	if e := evidence.ValidateJSON(raw); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	b, e := json.Marshal(out)
	if e != nil {
		return e
	}
	normal := func(b []byte) ([]byte, error) {
		var x any
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if e := d.Decode(&x); e != nil {
			return nil, e
		}
		return json.Marshal(x)
	}
	got, e := normal(raw)
	if e != nil {
		return e
	}
	want, e := normal(b)
	if e != nil {
		return e
	}
	if !bytes.Equal(got, want) {
		return errors.New("invalid typed role record shape")
	}
	return nil
}
func roleGet(s evidence.Store, id evidence.Digest, kind string, out any) (evidence.Node, error) {
	n, e := s.Get(id)
	if e != nil {
		return n, e
	}
	if n.Kind != kind {
		return n, fmt.Errorf("expected %s", kind)
	}
	return n, roleDecode(n.Payload, out)
}
func planParents(p rp.Plan) []evidence.Digest {
	ids := []evidence.Digest{evidence.Digest(p.Experiment)}
	for _, id := range p.Knowledge {
		ids = append(ids, evidence.Digest(id))
	}
	return ids
}
func readRoleContract(s evidence.Store, p rp.Plan) (experiment.Contract, error) {
	var c experiment.Contract
	if e := p.Validate(); e != nil {
		return c, e
	}
	n, e := s.Get(evidence.Digest(p.Experiment))
	if e != nil {
		return c, e
	}
	if n.Kind != "contract" || len(n.Parents) != 0 {
		return c, errors.New("role experiment must be sealed root contract")
	}
	c, e = experiment.ParseContract(n.Payload)
	if e != nil || p.Base != c.Base {
		return c, errors.New("role base must match frozen experiment contract")
	}
	for _, k := range p.Knowledge {
		m, e := memory.Resolve(s, evidence.Digest(k))
		if e != nil {
			return c, fmt.Errorf("knowledge %s: %w", k, e)
		}
		if m.Scope != p.Scope {
			return c, errors.New("knowledge outside role scope")
		}
	}
	return c, nil
}
func readRolePlan(s evidence.Store, id evidence.Digest) (roleState, error) {
	st := roleState{PlanID: id, History: []roleClose{}, Submissions: map[rp.Role]rp.Submission{}, IDs: map[rp.Role]evidence.Digest{}, Assessments: map[rp.Role]rp.Assessment{}}
	n, e := roleGet(s, id, "role-plan", &st.Plan)
	if e != nil {
		return st, e
	}
	if !slices.Equal(n.Parents, planParents(st.Plan)) {
		return st, errors.New("role plan parents differ")
	}
	st.Contract, e = readRoleContract(s, st.Plan)
	return st, e
}
func openParents(o roleOpen) []evidence.Digest {
	if o.Previous != "" {
		return []evidence.Digest{o.Plan, o.Previous}
	}
	return []evidence.Digest{o.Plan}
}
func loadRoleOpen(s evidence.Store, id evidence.Digest, depth int) (roleState, error) {
	var o roleOpen
	if depth > 4 {
		return roleState{}, errors.New("role stage exceeds bound")
	}
	n, e := roleGet(s, id, "role-open", &o)
	if e != nil {
		return roleState{}, e
	}
	if o.Stage < 1 || o.Stage > 4 || !slices.Equal(n.Parents, openParents(o)) {
		return roleState{}, errors.New("invalid role stage parents")
	}
	if o.Stage == 1 {
		if o.Previous != "" {
			return roleState{}, errors.New("first stage cannot have previous")
		}
		st, e := readRolePlan(s, o.Plan)
		if e != nil {
			return st, e
		}
		st.Open = o
		st.OpenID = id
		return st, nil
	}
	if o.Previous == "" {
		return roleState{}, errors.New("later stage needs previous close")
	}
	st, _, e := loadRoleClose(s, o.Previous, depth+1)
	if e != nil {
		return st, e
	}
	if st.PlanID != o.Plan || st.Open.Stage+1 != o.Stage {
		return st, errors.New("role stage changes plan or sequence")
	}
	st.Open = o
	st.OpenID = id
	return st, nil
}
func eligible(a rp.Assessment) bool { return a.State == "submitted" && a.Budget != "over-budget" }
func projected(st roleState, role rp.Role) ([]string, []viewItem) {
	allowed := []string{st.Plan.Experiment}
	items := []viewItem{}
	// All digests in a view are content-addressed approved records, not
	// permission to inspect their full graph. The operator distributes this
	// projection, not the private store or earlier whole-stage close.
	appendRole := func(r rp.Role) {
		id, yes := st.IDs[r]
		if !yes || !eligible(st.Assessments[r]) {
			return
		}
		v := st.Submissions[r]
		allowed = append(allowed, string(id))
		items = append(items, viewItem{id, string(r), map[string]string{"kind": v.Kind, "statement": v.Statement, "commit": v.Commit, "falsifier": v.Falsifier, "horizon": v.Horizon}})
	}
	if rp.Stage(role) <= 3 {
		for _, id := range st.Plan.Knowledge {
			allowed = append(allowed, id)
		}
	}
	switch role {
	case "theorist", "foresight":
		appendRole("navigator")
	case "builder":
		appendRole("navigator")
		appendRole("theorist")
	case "verifier", "adversary":
		appendRole("builder")
	}
	return allowed, items
}
func expectedView(st roleState, role rp.Role) (rp.View, error) {
	if rp.Stage(role) != st.Open.Stage {
		return rp.View{}, errors.New("role is not in current stage")
	}
	ids, _ := projected(st, role)
	return rp.NewView(st.Plan, string(st.PlanID), string(st.Open.Previous), role, ids)
}
func readRoleSubmission(s evidence.Store, st roleState, id evidence.Digest) (rp.Submission, rp.Assessment, error) {
	var sub rp.Submission
	n, e := roleGet(s, id, "role-submission", &sub)
	if e != nil {
		return sub, rp.Assessment{}, e
	}
	a, e := assessSubmission(s, st, sub)
	if e != nil {
		return sub, a, e
	}
	want := []evidence.Digest{evidence.Digest(sub.View)}
	// Only verified, accepted evaluator evidence becomes an ancestry edge;
	// contaminated reports remain quarantined declarations.
	if eligible(a) && sub.Role == "verifier" {
		want = append(want, evidence.Digest(sub.Evidence))
	}
	if !slices.Equal(n.Parents, want) {
		return sub, a, errors.New("role submission parents differ")
	}
	return sub, a, nil
}
func assessmentUnknown(a rp.Assessment, why string) rp.Assessment {
	a.State = "contaminated"
	a.Reason = why
	return a
}
func assessSubmission(s evidence.Store, st roleState, sub rp.Submission) (rp.Assessment, error) {
	var v rp.View
	n, e := roleGet(s, evidence.Digest(sub.View), "role-view", &v)
	if e != nil {
		return rp.Assessment{}, e
	}
	expected, e := expectedView(st, sub.Role)
	if e != nil {
		return rp.Assessment{}, e
	}
	if !slices.Equal(n.Parents, []evidence.Digest{st.OpenID}) || !reflect.DeepEqual(v, expected) {
		return rp.Assessment{}, errors.New("view does not belong to the current immutable stage")
	}
	// A verifier may additionally read its exact newly produced observation.
	// That typed evidence is not prior knowledge: its scope, artifact and
	// reconstructed judgment are checked below. No other extra read qualifies.
	declared := sub
	if sub.Role == "verifier" && sub.State == "submitted" && sub.Reads != nil {
		declared.Reads = []string{}
		for _, id := range sub.Reads {
			if id != sub.Evidence {
				declared.Reads = append(declared.Reads, id)
			}
		}
	}
	a, e := rp.Assess(v, sub.View, declared)
	if e != nil || !eligible(a) {
		return a, e
	}
	if sub.Role == "builder" && sub.Commit == st.Plan.Base {
		return a, errors.New("builder commit must be a strict descendant of frozen base")
	}
	if sub.Role == "foresight" {
		if _, _, e := falsifier(st.Contract, sub.Falsifier); e != nil {
			return a, e
		}
	}
	if sub.Role == "verifier" || sub.Role == "adversary" {
		b, ok := st.Submissions["builder"]
		if !ok || !eligible(st.Assessments["builder"]) || b.Commit != sub.Commit {
			return assessmentUnknown(a, "review does not target the accepted builder artifact"), nil
		}
	}
	if sub.Role == "verifier" {
		result, e := experiment.Verify(s, evidence.Digest(sub.Evidence))
		if e != nil {
			return a, e
		}
		if result.Contract != evidence.Digest(st.Plan.Experiment) {
			return assessmentUnknown(a, "observation outside frozen contract"), nil
		}
		judge, _, ok := judgment(st.Contract, result, sub.Commit)
		if !ok || judge != sub.Judgment {
			return assessmentUnknown(a, "observation contradicts selected artifact and required-check evidence"), nil
		}
	}
	return a, nil
}

// A verifier cannot invent a judgment or certify another commit.
func judgment(c experiment.Contract, r experiment.Summary, sha string) (string, []experiment.Recorded, bool) {
	var selected *experiment.TrialSummary
	for _, t := range r.Trials {
		if t.Trial.Commit != sha {
			continue
		}
		if selected != nil {
			// A commit may appear in more than one assigned arm. Do not
			// select the first trial and accidentally certify an ambiguous
			// experiment outcome; this protocol binds one exact trial.
			return "", nil, false
		}
		selected = &t
	}
	if selected == nil {
		return "", nil, false
	}
	required := map[string]bool{}
	for _, check := range c.Checks {
		required[check.ID] = check.Required
	}
	// Any observed required failure is a blocking artifact observation,
	// even when another required observation is unknown. In the absence
	// of known failure, incomplete evidence remains unknown.
	result := "pass"
	for _, check := range selected.Checks {
		if !required[check.Check] {
			continue
		}
		switch string(check.Status) {
		case "fail":
			return "fail", selected.Checks, true
		case "unknown":
			result = "unknown"
		}
	}
	return result, selected.Checks, true
}
func falsifier(c experiment.Contract, expr string) (string, string, error) {
	field, value, ok := strings.Cut(expr, "=")
	id, ok2 := strings.CutPrefix(field, "check:")
	if ok && ok2 && (value == "pass" || value == "fail") {
		for _, check := range c.Checks {
			if check.ID == id {
				return id, value, nil
			}
		}
	}
	return "", "", errors.New("scenario falsifier must be check:<frozen-check-id>=pass|fail")
}
func evaluateScenario(s evidence.Store, st roleState) (scenarioReport, error) {
	out := scenarioReport{State: "unknown"}
	f, ok := st.Submissions["foresight"]
	if !ok || !eligible(st.Assessments["foresight"]) {
		return out, nil
	}
	out.Falsifier = f.Falsifier
	out.Horizon = f.Horizon
	v, ok := st.Submissions["verifier"]
	if !ok || !eligible(st.Assessments["verifier"]) {
		return out, nil
	}
	// A result already in the sealed plan's transitive knowledge cannot
	// serve as a new test of a scenario formed after that cutoff. Other
	// separately rooted receipts still have no authenticated time order.
	graph, e := s.Verify(st.PlanID)
	if e != nil {
		return out, e
	}
	if slices.Contains(graph, evidence.Digest(v.Evidence)) {
		out.State = "prior-known-not-tested"
		return out, nil
	}
	r, e := experiment.Verify(s, evidence.Digest(v.Evidence))
	if e != nil {
		return out, e
	}
	_, checks, ok := judgment(st.Contract, r, v.Commit)
	if !ok {
		return out, nil
	}
	id, want, e := falsifier(st.Contract, f.Falsifier)
	if e != nil {
		return out, e
	}
	for _, c := range checks {
		if c.Check == id && string(c.Status) != "unknown" {
			out.State = "not-observed"
			if string(c.Status) == want {
				out.State = "falsifier-observed"
			}
		}
	}
	return out, nil
}
func calculateRoleClose(s evidence.Store, st *roleState, ids []evidence.Digest) (roleClose, []evidence.Digest, error) {
	result := roleClose{Open: st.OpenID, Rows: []roleReport{}, Scenario: scenarioReport{State: "unknown"}, Decision: "stage-closed"}
	ps := []evidence.Digest{st.OpenID}
	submitted := map[rp.Role]roleReport{}
	for _, id := range ids {
		sub, a, e := readRoleSubmission(s, *st, id)
		if e != nil {
			return result, nil, e
		}
		if _, exists := submitted[sub.Role]; exists {
			return result, nil, errors.New("duplicate role submission in cohort")
		}
		submitted[sub.Role] = roleReport{sub.Role, id, a}
		st.Submissions[sub.Role] = sub
		st.IDs[sub.Role] = id
		st.Assessments[sub.Role] = a
	}
	for _, role := range rp.RolesForStage(st.Open.Stage) {
		row, ok := submitted[role]
		if !ok {
			row = roleReport{Role: role, Assessment: rp.Assessment{Role: role, State: "missing", Budget: "unknown", Reason: "no submission in selected close"}}
			st.Assessments[role] = row.Assessment
		} else {
			ps = append(ps, row.Submission)
		}
		result.Rows = append(result.Rows, row)
	}
	if len(submitted) > len(result.Rows) {
		return result, nil, errors.New("invalid stage cohort")
	}
	if st.Open.Stage == 4 {
		sc, e := evaluateScenario(s, *st)
		if e != nil {
			return result, nil, e
		}
		result.Scenario = sc
		// No role can approve a result. Only complete, noncontaminated,
		// known within-declared-budget, exact matching observations and no
		// adverse judgment make a candidate eligible for human judgment.
		result.Decision = "eligible-for-human-review"
		for _, stage := range []int{1, 2, 3, 4} {
			for _, r := range rp.RolesForStage(stage) {
				a := st.Assessments[r]
				if a.State != "submitted" || a.Budget != "within-declared-limit" {
					result.Decision = "inconclusive"
				}
			}
		}
		for _, r := range []rp.Role{"verifier", "adversary"} {
			if eligible(st.Assessments[r]) {
				switch st.Submissions[r].Judgment {
				case "unknown":
					if result.Decision != "blocked-by-observed-or-reported-failure" {
						result.Decision = "inconclusive"
					}
				case "fail":
					result.Decision = "blocked-by-observed-or-reported-failure"
				}
			}
		}
		// A forecast that was disproved is an observation to investigate,
		// not an artifact failure or a Foresight veto. The frozen verifier
		// check and independent challenge govern artifact failure.
		if sc.State != "not-observed" && result.Decision == "eligible-for-human-review" {
			result.Decision = "inconclusive"
		}
	}
	return result, ps, nil
}
func loadRoleClose(s evidence.Store, id evidence.Digest, depth int) (roleState, roleClose, error) {
	var c roleClose
	n, e := roleGet(s, id, "role-close", &c)
	if e != nil {
		return roleState{}, c, e
	}
	st, e := loadRoleOpen(s, c.Open, depth)
	if e != nil {
		return st, c, e
	}
	ids := []evidence.Digest{}
	for _, r := range c.Rows {
		if r.Submission != "" {
			ids = append(ids, r.Submission)
		}
	}
	expected, parents, e := calculateRoleClose(s, &st, ids)
	if e != nil {
		return st, c, e
	}
	if !slices.Equal(n.Parents, parents) || !reflect.DeepEqual(c, expected) {
		return st, c, errors.New("inconsistent saved stage close")
	}
	st.History = append(st.History, c)
	return st, c, nil
}
func roleCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("role commands: seal, open, view, draft, observation, submit, close, advance, progress, inspect, worker-grant, worker-run, worker-inspect, worker-export, worker-draft, worker-batch-seal, worker-batch-run, worker-batch-inspect, worker-builder-grant, worker-builder-run, worker-builder-inspect, worker-builder-export, worker-builder-verify")
	}
	if strings.HasPrefix(args[0], "worker-") {
		return roleWorkerCLI(ctx, args, out, errOut)
	}
	if args[0] == "advance" || args[0] == "progress" || args[0] == "draft" {
		if e := validateTransitionFlags(args[0], args[1:]); e != nil {
			return e
		}
	}
	f := flag.NewFlagSet("role "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "operator-controlled evidence store")
	id := f.String("id", "", "role plan/open/close digest")
	input := f.String("input", "", "typed JSON input")
	role := f.String("role", "", "assigned role")
	repo := f.String("repo", ".", "trusted Git object store")
	resultID := f.String("result", "", "explicitly chosen verifier result digest (time relation not attested)")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("store required")
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	root := evidence.Digest(*id)
	read := func(v any) error {
		b, e := readSource(*input)
		if e != nil {
			return e
		}
		return roleDecode(b, v)
	}
	if args[0] != "seal" {
		if _, e := s.Verify(root); e != nil {
			return e
		}
	}
	switch args[0] {
	case "seal":
		var p rp.Plan
		if e := read(&p); e != nil {
			return e
		}
		if _, e := readRoleContract(s, p); e != nil {
			return e
		}
		if e := harness.ResolveGitCommit(ctx, harness.Git{Repo: *repo}, p.Base); e != nil {
			return e
		}
		x, e := rolePut(s, "role-plan", planParents(p), p)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"plan": x})
	case "open":
		n, e := s.Get(root)
		if e != nil {
			return e
		}
		o := roleOpen{Plan: root, Stage: 1}
		if n.Kind == "role-close" {
			st, _, e := loadRoleClose(s, root, 1)
			if e != nil {
				return e
			}
			if st.Open.Stage == 4 {
				return errors.New("cohort already closed")
			}
			o = roleOpen{st.PlanID, root, st.Open.Stage + 1}
		} else {
			if _, e := readRolePlan(s, root); e != nil {
				return e
			}
		}
		x, e := rolePut(s, "role-open", openParents(o), o)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"open": x})
	case "draft":
		draft, e := roleSubmissionDraft(s, root)
		if e != nil {
			return e
		}
		return enc.Encode(draft)
	case "progress":
		p, e := selectedRoleProgress(s, root)
		if e != nil {
			return e
		}
		return enc.Encode(p)
	case "inspect":
		st, c, e := loadRoleClose(s, root, 1)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"close": root, "plan": st.PlanID, "stages": st.History, "decision": c.Decision, "separation": "procedural-unverified", "integrity": "verified-saved-claims"})
	}
	st, e := loadRoleOpen(s, root, 1)
	if e != nil {
		return e
	}
	switch args[0] {
	case "view":
		r := rp.Role(*role)
		v, e := expectedView(st, r)
		if e != nil {
			return e
		}
		x, e := rolePut(s, "role-view", []evidence.Digest{root}, v)
		if e != nil {
			return e
		}
		brief, e := makeRoleBrief(s, st, x, v)
		if e != nil {
			return e
		}
		return enc.Encode(brief)
	case "observation":
		if st.Open.Stage != 4 || *role != "verifier" || *resultID == "" {
			return errors.New("observation requires selected review stage, verifier role and result")
		}
		b, ok := st.Submissions["builder"]
		if !ok || !eligible(st.Assessments["builder"]) {
			return errors.New("no selected builder artifact")
		}
		r, e := experiment.Verify(s, evidence.Digest(*resultID))
		if e != nil {
			return e
		}
		if r.Contract != evidence.Digest(st.Plan.Experiment) {
			return errors.New("observation outside frozen contract")
		}
		j, checks, ok := judgment(st.Contract, r, b.Commit)
		if !ok {
			return errors.New("observation does not include selected artifact")
		}
		// No hypothesis verdict, other worlds' observations or role declarations.
		graph, e := s.Verify(st.PlanID)
		if e != nil {
			return e
		}
		relation := "unverified-relative-time"
		if slices.Contains(graph, r.Result) {
			relation = "in-frozen-knowledge"
		}
		return enc.Encode(map[string]any{"result": r.Result, "contract": r.Contract, "commit": b.Commit, "judgment": j, "checks": checks, "integrity": "verified-saved-claims", "knowledge_relation": relation})
	case "submit":
		var sub rp.Submission
		if e := read(&sub); e != nil {
			return e
		}
		if _, e := s.Verify(evidence.Digest(sub.View)); e != nil {
			return e
		}
		a, e := assessSubmission(s, st, sub)
		if e != nil {
			return e
		}
		ps := []evidence.Digest{evidence.Digest(sub.View)}
		if eligible(a) && sub.Role == "builder" {
			g := harness.Git{Repo: *repo}
			if harness.ResolveGitCommit(ctx, g, sub.Commit) != nil || !harness.Descendant(ctx, g, st.Plan.Base, sub.Commit) {
				return errors.New("builder commit must be a strict descendant of frozen base")
			}
		}
		if eligible(a) && sub.Role == "verifier" {
			ps = append(ps, evidence.Digest(sub.Evidence))
		}
		x, e := rolePut(s, "role-submission", ps, sub)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"submission": x, "assessment": a})
	case "close", "advance":
		var b struct {
			Submissions []evidence.Digest `json:"submissions"`
		}
		if e := read(&b); e != nil {
			return e
		}
		if b.Submissions == nil || len(b.Submissions) > 2 {
			return errors.New("require explicit bounded submission list")
		}
		for _, sid := range b.Submissions {
			if _, e := s.Verify(sid); e != nil {
				return e
			}
		}
		c, ps, e := calculateRoleClose(s, &st, b.Submissions)
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		x, e := rolePut(s, "role-close", ps, c)
		if e != nil {
			return e
		}
		if args[0] == "close" {
			return enc.Encode(map[string]any{"close": x, "report": c})
		}
		// No selected pointer changes. Publishing the immutable close first
		// makes interruption safe; retry produces the same two digests.
		// Do not silently open from a different historical root.
		result, e := advanceAfterClose(ctx, s, st, x, c)
		if e != nil {
			return fmt.Errorf("close %s was saved; retry the same advance or explicitly open the close: %w", x, e)
		}
		return enc.Encode(result)
	}
	return errors.New("unknown role command")
}
func memoryCLI(args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("memory commands: propose, approve, resolve")
	}
	f := flag.NewFlagSet("memory "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "operator-controlled evidence store")
	id := f.String("id", "", "proposal/approval digest")
	input := f.String("input", "", "proposal JSON")
	operator := f.String("operator", "", "human operator label")
	allow := f.Bool("allow", false, "explicit approval")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("store required")
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	switch args[0] {
	case "propose":
		b, e := readSource(*input)
		if e != nil {
			return e
		}
		var p memory.Proposal
		if e = roleDecode(b, &p); e != nil {
			return e
		}
		x, e := memory.Propose(s, p)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"proposal": x})
	case "approve":
		x, e := memory.Approve(s, evidence.Digest(*id), *operator, *allow)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"approval": x})
	case "resolve":
		m, e := memory.Resolve(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		return enc.Encode(m)
	}
	return errors.New("unknown memory command")
}

func makeRoleBrief(s evidence.Store, st roleState, id evidence.Digest, v rp.View) (roleBrief, error) {
	_, items := projected(st, v.Assignment.Role)
	if rp.Stage(v.Assignment.Role) <= 3 {
		prefix := []viewItem{}
		for _, k := range st.Plan.Knowledge {
			m, e := memory.Resolve(s, evidence.Digest(k))
			if e != nil {
				return roleBrief{}, e
			}
			prefix = append(prefix, viewItem{evidence.Digest(k), "approved-memory", m})
		}
		items = append(prefix, items...)
	}
	return roleBrief{id, v, st.Plan.Task, st.Plan.Scope, st.Plan.Base, st.Contract.Checks, items, "Submit only the assigned output. Report all disclosed reads and nullable usage. Do not inspect the evidence store, other briefs, or authorize execution, memory, concept or promotion."}, nil
}
