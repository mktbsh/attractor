package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	"github.com/mktbsh/attractor/internal/harness"
)

// A single selected artifact is not an experimental manipulation. The same
// frozen check contract applies without fabricating a world, arm or causal
// verdict. Every invocation is explicitly authorized; none submits a role.
type artifactRequest struct {
	Open     evidence.Digest   `json:"open"`
	Close    evidence.Digest   `json:"builder_close"`
	Builder  evidence.Digest   `json:"builder_submission"`
	Contract evidence.Digest   `json:"contract"`
	Commit   string            `json:"commit"`
	Tree     string            `json:"tree"`
	Oracle   experiment.Oracle `json:"oracle"`
	Nonce    string            `json:"nonce"`
	Started  string            `json:"started_at"`
}

type artifactReceipt struct {
	Request    evidence.Digest               `json:"request"`
	Finished   string                        `json:"finished_at"`
	Executions int                           `json:"executions"`
	Checks     []experiment.CheckObservation `json:"checks"`
}

const (
	artifactRequestKind = "role-artifact-request"
	artifactResultKind  = "role-artifact-result"
)

// The result's direct parent is the attempt. Each attempt's direct parent
// is the exact selected review open; that open fixes all earlier roles.
func selectedBuilder(st roleState) (string, error) {
	b, ok := st.Submissions["builder"]
	if st.Open.Stage != 4 || !ok || !eligible(st.Assessments["builder"]) || st.IDs["builder"] == "" || st.Open.Previous == "" || b.Commit == st.Plan.Base {
		return "", errors.New("requires exact selected stage-4 review with eligible Builder artifact")
	}
	return b.Commit, nil
}

func readArtifactRequest(s evidence.Store, st roleState, id evidence.Digest) (artifactRequest, error) {
	var r artifactRequest
	n, e := roleGet(s, id, artifactRequestKind, &r)
	if e != nil {
		return r, e
	}
	b, e := selectedBuilder(st)
	if e != nil {
		return r, e
	}
	linkedTree, e := selectedBuilderTree(s, st)
	if e != nil {
		return r, e
	}
	if linkedTree != "" && linkedTree != r.Tree {
		return r, errors.New("observed tree differs from explicitly linked Builder receipt")
	}
	nonce, ne := hex.DecodeString(r.Nonce)
	_, te := time.Parse(time.RFC3339Nano, r.Started)
	tree, ge := hex.DecodeString(r.Tree)
	if !slices.Equal(n.Parents, []evidence.Digest{st.OpenID}) || r.Open != st.OpenID || r.Close != st.Open.Previous || r.Builder != st.IDs["builder"] || r.Contract != evidence.Digest(st.Plan.Experiment) || r.Commit != b || ge != nil || len(r.Tree) != len(b) || hex.EncodeToString(tree) != r.Tree || r.Oracle != st.Contract.Oracle || ne != nil || len(nonce) != 16 || hex.EncodeToString(nonce) != r.Nonce || te != nil {
		return r, errors.New("artifact request differs from selected stage, Git identity or frozen oracle")
	}
	return r, nil
}

var artifactReason = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")

func readArtifactReceipt(s evidence.Store, st roleState, id evidence.Digest) (artifactReceipt, artifactRequest, error) {
	var r artifactReceipt
	var req artifactRequest
	n, e := roleGet(s, id, artifactResultKind, &r)
	if e != nil {
		return r, req, e
	}
	req, e = readArtifactRequest(s, st, r.Request)
	if e != nil {
		return r, req, e
	}
	start, _ := time.Parse(time.RFC3339Nano, req.Started)
	finish, te := time.Parse(time.RFC3339Nano, r.Finished)
	if !slices.Equal(n.Parents, []evidence.Digest{r.Request}) || te != nil || finish.Before(start) || len(r.Checks) != len(st.Contract.Checks) {
		return r, req, errors.New("artifact receipt provenance or completeness mismatch")
	}
	attempted := 0
	stopped := false
	for i, row := range r.Checks {
		if e := row.Validate(st.Contract.Checks[i]); e != nil {
			return r, req, e
		}
		if row.Reason != "" && !artifactReason.MatchString(row.Reason) || row.Status == counterfactual.Unknown && row.ValueSHA256 != "" {
			return r, req, errors.New("invalid scoped observation reason/value")
		}
		for j := 1; j < len(row.Facts); j++ {
			if row.Facts[j-1].ID >= row.Facts[j].ID {
				return r, req, errors.New("artifact observation facts out of order")
			}
		}
		if row.Executed {
			if stopped {
				return r, req, errors.New("artifact attempts cannot follow stopped observation")
			}
			attempted++
		} else {
			stopped = true
			if row.Status != counterfactual.Unknown || row.Reason != "execution-deadline" {
				return r, req, errors.New("unattempted artifact check must remain unknown")
			}
		}
	}
	if attempted != r.Executions || attempted > st.Contract.Budget.MaxExecutions {
		return r, req, errors.New("artifact attempt count exceeds frozen budget or differs from evidence")
	}
	return r, req, nil
}

func requiredJudgment(c experiment.Contract, rows []experiment.CheckObservation) string {
	required := map[string]bool{}
	for _, check := range c.Checks {
		if check.Required {
			required[check.ID] = true
		}
	}
	// Missing required checks never imply success. Known required failures
	// dominate other unknowns; supplemental failures do not gate the role.
	result := "pass"
	for _, row := range rows {
		if !required[row.Check] {
			continue
		}
		switch row.Status {
		case counterfactual.Fail:
			return "fail"
		case counterfactual.Pass:
			delete(required, row.Check)
		default:
			result = "unknown"
		}
	}
	if len(required) != 0 {
		return "unknown"
	}
	return result
}

type scopedObservation struct {
	Result            evidence.Digest `json:"result"`
	Contract          evidence.Digest `json:"contract"`
	Commit            string          `json:"commit"`
	Judgment          string          `json:"judgment"`
	Checks            any             `json:"checks"`
	Integrity         string          `json:"integrity"`
	KnowledgeRelation string          `json:"knowledge_relation"`
	outcomes          []experiment.CheckObservation
}

// Preserve historic experiment projections and semantics. The new artifact
// source must derive from this exact open, not a prior/other stage root.
func selectedObservation(s evidence.Store, st roleState, id evidence.Digest) (scopedObservation, bool, error) {
	out := scopedObservation{Result: id, Contract: evidence.Digest(st.Plan.Experiment), Integrity: "verified-saved-claims"}
	b, e := selectedBuilder(st)
	if e != nil {
		return out, false, e
	}
	out.Commit = b
	n, e := s.Get(id)
	if e != nil {
		return out, false, e
	}
	switch n.Kind {
	case artifactResultKind:
		if _, e := s.Verify(id); e != nil {
			return out, false, e
		}
		// Distinguish an internally inconsistent graph from a perfectly
		// valid observation belonging to a different stage selection.
		var r artifactReceipt
		if _, e := roleGet(s, id, artifactResultKind, &r); e != nil {
			return out, false, e
		}
		var req artifactRequest
		if _, e := roleGet(s, r.Request, artifactRequestKind, &req); e != nil {
			return out, false, e
		}
		if req.Open != st.OpenID {
			return out, false, nil
		}
		r, _, e = readArtifactReceipt(s, st, id)
		if e != nil {
			return out, false, e
		}
		out.Judgment = requiredJudgment(st.Contract, r.Checks)
		out.Checks = r.Checks
		out.outcomes = r.Checks
		out.KnowledgeRelation = "bound-selected-review-stage"
	case "result":
		r, e := experiment.Verify(s, id)
		if e != nil {
			return out, false, e
		}
		if r.Contract != out.Contract {
			out.Contract = r.Contract
			return out, false, nil
		}
		j, checks, ok := judgment(st.Contract, r, b)
		if !ok {
			return out, false, nil
		}
		linkedTree, e := selectedBuilderTree(s, st)
		if e != nil {
			return out, false, e
		}
		for _, row := range checks {
			if linkedTree != "" && row.Proof.Tree != "" && row.Proof.Tree != linkedTree {
				return out, false, errors.New("experimental observation tree differs from linked Builder receipt")
			}
		}
		out.Judgment, out.Checks = j, checks
		for _, check := range checks {
			out.outcomes = append(out.outcomes, check.Outcome())
		}
		out.KnowledgeRelation = "unverified-relative-time"
		graph, e := s.Verify(st.PlanID)
		if e != nil {
			return out, false, e
		}
		if slices.Contains(graph, id) {
			out.KnowledgeRelation = "in-frozen-knowledge"
		}
	default:
		return out, false, errors.New("requires verified experimental or single-artifact observation")
	}
	return out, true, nil
}

func artifactMeta(id evidence.Digest, req artifactRequest, r artifactReceipt, c experiment.Contract) map[string]any {
	return map[string]any{
		"result": id, "request": r.Request, "open": req.Open, "builder_close": req.Close, "builder_submission": req.Builder,
		"contract": req.Contract, "commit": req.Commit, "tree": req.Tree,
		"oracle": req.Oracle, "executions": r.Executions, "judgment": requiredJudgment(c, r.Checks),
		"scope": "single-artifact", "assessment": "not-submitted", "integrity": "verified-saved-claims", "knowledge_relation": "bound-selected-review-stage",
	}
}

// Parse every flag once and reject irrelevant selectors before I/O or
// dispatch. Launcher is the only optional argument to artifact-observe.
func artifactFlags(command string, args []string) error {
	required := map[string]bool{"store": false, "id": false}
	optional := map[string]bool{}
	if command == "artifact-observe" {
		required["repo"] = false
		required["checker"] = false
		required["allow-evaluator"] = false
		optional["launcher"] = false
	} else if command != "artifact-inspect" {
		return errors.New("unknown artifact command")
	}
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			return errors.New("invalid artifact selector")
		}
		key, value, has := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(args[i], "-"), "-"), "=")
		seen, needed := required[key]
		if !needed {
			var ok bool
			seen, ok = optional[key]
			if !ok {
				return errors.New("unexpected artifact selector")
			}
		}
		if seen {
			return errors.New("duplicate artifact selector")
		}
		if key == "allow-evaluator" {
			if has && value != "true" {
				return errors.New("explicit evaluator authorization required")
			}
		} else {
			if !has {
				i++
				if i >= len(args) || len(args[i]) == 0 || args[i][0] == '-' {
					return errors.New("missing artifact selector value")
				}
				value = args[i]
			}
			if value == "" {
				return errors.New("empty artifact selector")
			}
		}
		if needed {
			required[key] = true
		} else {
			optional[key] = true
		}
	}
	for _, seen := range required {
		if !seen {
			return errors.New("missing required artifact selector")
		}
	}
	return nil
}

func roleArtifactCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	command := args[0]
	if e := artifactFlags(command, args[1:]); e != nil {
		return e
	}
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "private evidence store")
	id := f.String("id", "", "selected review open, artifact result or attempt digest")
	repo := f.String("repo", "", "trusted repository containing exact imported artifact")
	checker := f.String("checker", "", "absolute pinned checker path")
	launcher := f.String("launcher", "", "absolute pinned isolation launcher")
	allow := f.Bool("allow-evaluator", false, "explicit one-time authorization")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected artifact arguments")
	}
	s := evidence.Store{Dir: *dir}
	root := evidence.Digest(*id)
	if _, e := s.Verify(root); e != nil {
		return e
	}
	enc := json.NewEncoder(out)
	if command == "artifact-inspect" {
		n, e := s.Get(root)
		if e != nil {
			return e
		}
		if n.Kind == artifactRequestKind {
			var req artifactRequest
			if _, e := roleGet(s, root, artifactRequestKind, &req); e != nil {
				return e
			}
			st, e := loadRoleOpen(s, req.Open, 1)
			if e != nil {
				return e
			}
			if _, e := readArtifactRequest(s, st, root); e != nil {
				return e
			}
			return enc.Encode(map[string]any{"request": root, "open": req.Open, "builder_close": req.Close, "builder_submission": req.Builder, "contract": req.Contract, "commit": req.Commit, "tree": req.Tree, "oracle": req.Oracle, "scope": "single-artifact", "state": "attempt-only", "judgment": "unknown", "assessment": "not-submitted", "integrity": "verified-saved-claims"})
		}
		var r artifactReceipt
		if _, e := roleGet(s, root, artifactResultKind, &r); e != nil {
			return e
		}
		var req artifactRequest
		if _, e := roleGet(s, r.Request, artifactRequestKind, &req); e != nil {
			return e
		}
		st, e := loadRoleOpen(s, req.Open, 1)
		if e != nil {
			return e
		}
		r, req, e = readArtifactReceipt(s, st, root)
		if e != nil {
			return e
		}
		return enc.Encode(artifactMeta(root, req, r, st.Contract))
	}
	if !*allow {
		return errors.New("artifact observation requires explicit evaluator authorization")
	}
	st, e := loadRoleOpen(s, root, 1)
	if e != nil {
		return e
	}
	commit, e := selectedBuilder(st)
	if e != nil {
		return e
	}
	g := harness.Git{Repo: *repo}
	tree, e := harness.GitTree(ctx, g, commit)
	if e != nil || harness.ResolveGitCommit(ctx, g, st.Plan.Base) != nil || !harness.Descendant(ctx, g, st.Plan.Base, commit) {
		return errors.New("cannot verify selected artifact commit/tree and strict frozen-base lineage")
	}
	// When an explicit structured controller receipt exists, repeat its
	// import verification from actual Git before running the checker. A
	// structurally valid but fabricated imported DAG must not substitute a
	// different tree or allowlisted diff in the real execution path.
	if b := st.Submissions["builder"]; b.Evidence != "" {
		r, grant, e := boundBuilderReceipt(s, st, b)
		if e != nil {
			return e
		}
		if r.Artifact.Tree != tree {
			return errors.New("selected artifact tree differs from explicitly linked Builder receipt")
		}
		if e := harness.VerifyBuilderCommit(ctx, g, grant.Base, grant.BaseTree, *r.Artifact, grant.Paths); e != nil {
			return fmt.Errorf("linked Builder import verification: %w", e)
		}
	}
	c := st.Contract
	runtime := harness.WithRuntime(ctx, harness.Runtime{Checker: *checker, Launcher: *launcher, Allowed: true})
	oracle, e := harness.PrepareOracle(runtime, harness.External{Checker: c.Oracle.Checker, Launcher: c.Oracle.Launcher, Mode: c.Oracle.Mode, Environment: c.Oracle.Environment, TimeoutSeconds: c.Budget.TimeoutSeconds})
	if e != nil {
		return e
	}
	nonce, e := newWorkerNonce()
	if e != nil {
		return e
	}
	if e = s.PreflightPut([]evidence.Digest{root}, 4096); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	req := artifactRequest{Open: root, Close: st.Open.Previous, Builder: st.IDs["builder"], Contract: evidence.Digest(st.Plan.Experiment), Commit: commit, Tree: tree, Oracle: c.Oracle, Nonce: nonce, Started: time.Now().UTC().Format(time.RFC3339Nano)}
	request, e := rolePut(s, artifactRequestKind, []evidence.Digest{root}, req)
	if e != nil {
		return e
	}
	// Exact ancestry plus worst-case escaped facts fit in one bounded node.
	// If the writable reservation fails, only the attempt record remains.
	if e := s.PreflightPut([]evidence.Digest{request}, 1<<20); e != nil {
		return fmt.Errorf("artifact attempt %s not started: %w", request, e)
	}
	r := artifactReceipt{Request: request, Checks: []experiment.CheckObservation{}}
	for _, check := range c.Checks {
		row := experiment.CheckObservation{Check: check.ID, Status: counterfactual.Unknown, Reason: "execution-deadline"}
		if ctx.Err() == nil {
			row = experiment.ObserveCheck(runtime, g, commit, c.Hypothesis.ControlPath, check, oracle)
			r.Executions++
		}
		r.Checks = append(r.Checks, row)
	}
	r.Finished = time.Now().UTC().Format(time.RFC3339Nano)
	result, e := rolePut(s, artifactResultKind, []evidence.Digest{request}, r)
	if e != nil {
		return fmt.Errorf("artifact attempt %s has no terminal record: %w", request, e)
	}
	if _, _, e = readArtifactReceipt(s, st, result); e != nil {
		return fmt.Errorf("recorded artifact result %s is inconsistent: %w", result, e)
	}
	return enc.Encode(artifactMeta(result, req, r, c))
}
