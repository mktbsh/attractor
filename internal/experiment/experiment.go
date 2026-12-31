package experiment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	"reflect"
	"strings"
	"time"
)

type Request struct {
	Attempt  string          `json:"attempt_id"`
	Contract evidence.Digest `json:"contract"`
	Binding  Binding         `json:"binding"`
}
type Execution struct {
	Source     string          `json:"source"`
	Prior      evidence.Digest `json:"prior,omitempty"`
	Oracle     Oracle          `json:"oracle"`
	Started    string          `json:"started_at"`
	Finished   string          `json:"finished_at"`
	Executions int             `json:"executions"`
}
type Recorded struct {
	Proof       TrialProof            `json:"proof"`
	Check       string                `json:"check"`
	Status      counterfactual.Status `json:"status"`
	Reason      string                `json:"reason,omitempty"`
	ValueSHA256 string                `json:"value_sha256,omitempty"`
	Facts       []harness.Fact        `json:"facts,omitempty"`
	Executed    bool                  `json:"executed"`
}
type Result struct {
	Request      evidence.Digest   `json:"request"`
	Execution    evidence.Digest   `json:"execution"`
	Observations []evidence.Digest `json:"observations"`
}
type TrialSummary struct {
	Trial      Trial      `json:"trial"`
	Assessment string     `json:"assessment"`
	Checks     []Recorded `json:"checks"`
}
type Summary struct {
	Contract            evidence.Digest        `json:"contract"`
	Result              evidence.Digest        `json:"result"`
	Executions          int                    `json:"executions"`
	Trials              []TrialSummary         `json:"trials"`
	Verdict             counterfactual.Verdict `json:"hypothesis_verdict"`
	Prior               evidence.Digest        `json:"prior,omitempty"`
	ChangedObservations int                    `json:"changed_observations,omitempty"`
}

func Seal(s evidence.Store, c Contract) (evidence.Digest, error) {
	if e := c.Validate(); e != nil {
		return "", e
	}
	return put(s, "contract", nil, c)
}
func Run(ctx context.Context, s evidence.Store, g harness.Git, id evidence.Digest, b Binding, prior evidence.Digest) (evidence.Digest, error) {
	var c Contract
	if node, e := get(s, id, "contract", &c); e != nil {
		return "", e
	} else if len(node.Parents) != 0 {
		return "", errors.New("contract must be root")
	}
	if e := c.Validate(); e != nil {
		return "", e
	}
	slots, e := normalize(c, b)
	if e != nil {
		return "", e
	}
	b = Binding{Trials: slots}
	p, e := proof(ctx, g, c, slots)
	if e != nil {
		return "", e
	}
	if prior != "" {
		if e := preflight(s, prior, len(p)*len(c.Checks)); e != nil {
			return "", e
		}
		prev, e := Verify(s, prior)
		if e != nil {
			return "", e
		}
		var old Result
		if _, e = get(s, prior, "result", &old); e != nil {
			return "", e
		}
		var oldReq Request
		if _, e = get(s, old.Request, "request", &oldReq); e != nil {
			return "", e
		}
		if !reflect.DeepEqual(oldReq.Binding, b) {
			return "", errors.New("reproduction assignment mismatch")
		}
		if prev.Contract != id {
			return "", errors.New("reproduction contract mismatch")
		}
	}
	// Account before any executable is called. Preparation itself does not invoke candidate code.
	oracle, e := harness.PrepareOracle(ctx, harness.External{Checker: c.Oracle.Checker, Launcher: c.Oracle.Launcher, Mode: c.Oracle.Mode, Environment: c.Oracle.Environment, TimeoutSeconds: c.Budget.TimeoutSeconds})
	if e != nil {
		return "", e
	}
	parents := []evidence.Digest{id}
	if prior != "" {
		parents = append(parents, prior)
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return "", e
	}
	rid, e := put(s, "request", parents, Request{Attempt: hex.EncodeToString(nonce[:]), Contract: id, Binding: b})
	if e != nil {
		return "", e
	}
	execution := Execution{Source: "operator-authorized-executable", Prior: prior, Oracle: c.Oracle, Started: time.Now().UTC().Format(time.RFC3339Nano)}
	observations := []evidence.Digest{}
	for _, trial := range p {
		for _, check := range c.Checks {
			record := Recorded{Proof: trial, Check: check.ID, Status: counterfactual.Unknown, Reason: trial.Reason}
			if trial.Valid {
				if ctx.Err() != nil {
					record.Reason = "execution-deadline"
				} else if execution.Executions >= c.Budget.MaxExecutions {
					record.Reason = "execution-budget"
				} else {
					record.Executed = true
					execution.Executions++
					o := oracle(ctx, g, trial.Trial.Commit, harness.Check{ID: check.ID, Path: c.Hypothesis.ControlPath, Equals: payload(check.Expected)})
					record.Status = counterfactual.Status(o.Status)
					record.Reason = o.Reason
					record.ValueSHA256 = o.ValueSHA256
					record.Facts = o.Facts
					if record.Status == counterfactual.Fail && record.ValueSHA256 != digestExpected(!check.Expected) {
						record.Status = counterfactual.Unknown
						record.Reason = "nonboolean-outcome"
						record.ValueSHA256 = ""
					}
				}
			}
			oid, e := put(s, "observation", []evidence.Digest{rid}, record)
			if e != nil {
				return "", e
			}
			observations = append(observations, oid)
		}
	}
	execution.Finished = time.Now().UTC().Format(time.RFC3339Nano)
	eid, e := put(s, "execution", []evidence.Digest{rid}, execution)
	if e != nil {
		return "", e
	}
	parents = append([]evidence.Digest{rid, eid}, observations...)
	return put(s, "result", parents, Result{Request: rid, Execution: eid, Observations: observations})
}

// preflight refuses a replay chain that would overflow bounded evidence capacity
// before invoking a checker. A conservative bound reserves 64 KiB for
// every existing and prospective typed experiment node, covering escaped facts.
func preflight(s evidence.Store, prior evidence.Digest, observations int) error {
	graph, e := s.Verify(prior)
	if e != nil {
		return e
	}
	if len(graph)+observations+3 > 2048 {
		return errors.New("reproduction would exceed evidence node budget")
	}
	if (len(graph)+observations+3)*65536 > 64<<20 {
		return errors.New("reproduction exceeds conservative evidence byte budget")
	}
	n := 0
	cur := prior
	for cur != "" {
		n++
		var r Result
		if _, e = get(s, cur, "result", &r); e != nil {
			return e
		}
		var ex Execution
		if _, e = get(s, r.Execution, "execution", &ex); e != nil {
			return e
		}
		cur = ex.Prior
	}
	if n >= 32 {
		return errors.New("reproduction would exceed max result chain")
	}
	return nil
}
func Reproduce(ctx context.Context, s evidence.Store, g harness.Git, prior evidence.Digest) (evidence.Digest, error) {
	if _, e := Verify(s, prior); e != nil {
		return "", e
	}
	var r Result
	if _, e := get(s, prior, "result", &r); e != nil {
		return "", e
	}
	var req Request
	if _, e := get(s, r.Request, "request", &req); e != nil {
		return "", e
	}
	return Run(ctx, s, g, req.Contract, req.Binding, prior)
}
func readResult(s evidence.Store, id evidence.Digest) (Contract, Request, Execution, []Recorded, error) {
	var c Contract
	var req Request
	var ex Execution
	var r Result
	n, e := get(s, id, "result", &r)
	if e != nil {
		return c, req, ex, nil, e
	}
	expected := append([]evidence.Digest{r.Request, r.Execution}, r.Observations...)
	if !reflect.DeepEqual(n.Parents, expected) {
		return c, req, ex, nil, errors.New("result provenance mismatch")
	}
	rq, e := get(s, r.Request, "request", &req)
	if e != nil {
		return c, req, ex, nil, e
	}
	exNode, e := get(s, r.Execution, "execution", &ex)
	if e != nil {
		return c, req, ex, nil, e
	}
	if !reflect.DeepEqual(exNode.Parents, []evidence.Digest{r.Request}) {
		return c, req, ex, nil, errors.New("execution provenance mismatch")
	}
	parents := []evidence.Digest{req.Contract}
	if ex.Prior != "" {
		parents = append(parents, ex.Prior)
	}
	if !reflect.DeepEqual(rq.Parents, parents) {
		return c, req, ex, nil, errors.New("request provenance mismatch")
	}
	cn, e := get(s, req.Contract, "contract", &c)
	if e != nil {
		return c, req, ex, nil, e
	}
	if len(req.Attempt) != 32 {
		return c, req, ex, nil, errors.New("invalid attempt id")
	}
	if _, e = hex.DecodeString(req.Attempt); e != nil {
		return c, req, ex, nil, errors.New("invalid attempt id")
	}
	if len(cn.Parents) != 0 {
		return c, req, ex, nil, errors.New("contract must be root")
	}
	if e = c.Validate(); e != nil {
		return c, req, ex, nil, e
	}
	normalized, e := normalize(c, req.Binding)
	if e != nil || !reflect.DeepEqual(normalized, req.Binding.Trials) {
		return c, req, ex, nil, errors.New("invalid frozen cohort")
	}
	if !reflect.DeepEqual(ex.Oracle, c.Oracle) || ex.Source != "operator-authorized-executable" {
		return c, req, ex, nil, errors.New("oracle identity mismatch")
	}
	started, a := time.Parse(time.RFC3339Nano, ex.Started)
	finished, b := time.Parse(time.RFC3339Nano, ex.Finished)
	if a != nil || b != nil || finished.Before(started) {
		return c, req, ex, nil, errors.New("invalid claimed execution times")
	}
	if len(r.Observations) != len(normalized)*len(c.Checks) {
		return c, req, ex, nil, errors.New("incomplete cohort")
	}
	records := []Recorded{}
	executed := 0
	for i, oid := range r.Observations {
		var o Recorded
		on, e := get(s, oid, "observation", &o)
		if e != nil {
			return c, req, ex, nil, e
		}
		if !reflect.DeepEqual(on.Parents, []evidence.Digest{r.Request}) || o.Proof.Trial != normalized[i/len(c.Checks)] || o.Check != c.Checks[i%len(c.Checks)].ID {
			return c, req, ex, nil, errors.New("observation assignment mismatch")
		}
		if i%len(c.Checks) > 0 && !reflect.DeepEqual(o.Proof, records[len(records)-1].Proof) {
			return c, req, ex, nil, errors.New("inconsistent trial proof")
		}
		if o.Proof.Valid && (!oidRE.MatchString(o.Proof.Tree) || o.Proof.Reason != "") {
			return c, req, ex, nil, errors.New("invalid proof")
		}
		if !o.Proof.Valid && strings.TrimSpace(o.Proof.Reason) == "" {
			return c, req, ex, nil, errors.New("missing proof reason")
		}
		if o.Proof.Trial.Commit == "" && o.Proof.Valid {
			return c, req, ex, nil, errors.New("valid proof without commit")
		}
		seenFacts := map[string]bool{}
		if len(o.Facts) > 32 {
			return c, req, ex, nil, errors.New("too many observation facts")
		}
		for _, fact := range o.Facts {
			if !idRE.MatchString(fact.ID) || seenFacts[fact.ID] || !textOK(fact.Value, 256) {
				return c, req, ex, nil, errors.New("invalid observation fact")
			}
			seenFacts[fact.ID] = true
		}
		if !o.Executed && (o.ValueSHA256 != "" || len(o.Facts) > 0) {
			return c, req, ex, nil, errors.New("unexecuted observation has measured claims")
		}
		if !o.Proof.Valid && o.Executed {
			return c, req, ex, nil, errors.New("unproven trial executed")
		}
		switch o.Status {
		case counterfactual.Pass, counterfactual.Fail:
			if (o.Status == counterfactual.Pass && o.Reason != "") || (o.Status == counterfactual.Fail && strings.TrimSpace(o.Reason) == "") {
				return c, req, ex, nil, errors.New("verdict reason inconsistent")
			}
			if !o.Executed || !shaRE.MatchString(o.ValueSHA256) {
				return c, req, ex, nil, errors.New("invalid measured observation")
			}
			want := c.Checks[i%len(c.Checks)].Expected
			if o.ValueSHA256 != digestExpected(want) && o.ValueSHA256 != digestExpected(!want) {
				return c, req, ex, nil, errors.New("nonboolean measured value")
			}
			if (o.Status == counterfactual.Pass) != (o.ValueSHA256 == digestExpected(want)) {
				return c, req, ex, nil, errors.New("verdict differs from frozen expectation")
			}
		case counterfactual.Unknown:
			if strings.TrimSpace(o.Reason) == "" {
				return c, req, ex, nil, errors.New("unknown without reason")
			}
		default:
			return c, req, ex, nil, errors.New("invalid observation status")
		}
		if o.Executed {
			executed++
		}
		records = append(records, o)
	}
	if e := validateStoredProofs(c, records); e != nil {
		return c, req, ex, nil, e
	}
	if executed != ex.Executions || executed > c.Budget.MaxExecutions {
		return c, req, ex, nil, errors.New("execution budget/evidence mismatch")
	}
	return c, req, ex, records, nil
}

// Verify proves the stored graph and typed receipt relationships. It never calls Git or a checker.
// It cannot establish third-party authenticity, isolation or truth of a claimed execution.
func Verify(s evidence.Store, id evidence.Digest) (Summary, error) {
	if _, e := s.Verify(id); e != nil {
		return Summary{}, e
	}
	return verifyResult(s, id, 0, map[string]bool{})
}
func verifyResult(s evidence.Store, id evidence.Digest, depth int, attempts map[string]bool) (Summary, error) {
	if depth > 32 {
		return Summary{}, errors.New("reproduction chain exceeds 32")
	}
	c, req, ex, rr, e := readResult(s, id)
	if e != nil {
		return Summary{}, e
	}
	if attempts[req.Attempt] {
		return Summary{}, errors.New("duplicate attempt identity in reproduction chain")
	}
	attempts[req.Attempt] = true
	result := Summary{Contract: req.Contract, Result: id, Executions: ex.Executions, Prior: ex.Prior}
	worlds := []counterfactual.World{}
	byWorld := map[string]int{}
	for _, w := range c.Worlds {
		byWorld[w.ID] = len(worlds)
		worlds = append(worlds, counterfactual.World{ID: w.ID, Trials: map[counterfactual.Arm]counterfactual.Status{}})
	}
	for i, t := range req.Binding.Trials {
		ts := TrialSummary{Trial: t, Assessment: "eligible-for-human-review"}
		unknown, failed := false, false
		for j, check := range c.Checks {
			o := rr[i*len(c.Checks)+j]
			ts.Checks = append(ts.Checks, o)
			if check.Required {
				if o.Status == counterfactual.Unknown {
					unknown = true
				}
				if o.Status == counterfactual.Fail {
					failed = true
				}
			}
			if check.ID == c.Hypothesis.Outcome {
				worlds[byWorld[t.World]].Trials[t.Arm] = o.Status
			}
		}
		if unknown {
			ts.Assessment = "unknown"
		} else if failed {
			ts.Assessment = "failed"
		}
		result.Trials = append(result.Trials, ts)
	}
	result.Verdict, e = counterfactual.Evaluate(worlds)
	if e != nil {
		return Summary{}, e
	}
	if ex.Prior != "" {
		if _, e := verifyResult(s, ex.Prior, depth+1, attempts); e != nil {
			return Summary{}, e
		}
		_, oldReq, _, old, e := readResult(s, ex.Prior)
		if e != nil {
			return Summary{}, e
		}
		if oldReq.Contract != req.Contract || !reflect.DeepEqual(oldReq.Binding, req.Binding) || len(old) != len(rr) {
			return Summary{}, errors.New("reproduction changed frozen contract or assignments")
		}
		for i := range old {
			if !reflect.DeepEqual(old[i], rr[i]) {
				result.ChangedObservations++
			}
		}
	}
	return result, nil
}

type Integrity struct {
	Result   evidence.Digest `json:"result"`
	Contract evidence.Digest `json:"contract"`
	Nodes    int             `json:"nodes"`
	Status   string          `json:"integrity"`
}

func Inspect(s evidence.Store, id evidence.Digest) (Integrity, error) {
	graph, e := s.Verify(id)
	if e != nil {
		return Integrity{}, e
	}
	r, e := verifyResult(s, id, 0, map[string]bool{})
	if e != nil {
		return Integrity{}, e
	}
	return Integrity{Result: id, Contract: r.Contract, Nodes: len(graph), Status: "verified-saved-claims"}, nil
}
func Replay(s evidence.Store, id evidence.Digest) (Summary, error) { return Verify(s, id) }
func ParseContract(raw []byte) (Contract, error) {
	var c Contract
	if len(raw) > 1<<20 {
		return c, errors.New("contract too large")
	}
	if e := readStrict(raw, &c); e != nil {
		return c, e
	}
	return c, c.Validate()
}
func ParseBinding(raw []byte) (Binding, error) {
	var b Binding
	if len(raw) > 1<<20 {
		return b, errors.New("binding too large")
	}
	return b, readStrict(raw, &b)
}
func digestExpected(v bool) string      { h := sha256.Sum256(payload(v)); return hex.EncodeToString(h[:]) }
func (s Summary) JSON() ([]byte, error) { return json.MarshalIndent(s, "", "  ") }
func (s Summary) String() string        { return fmt.Sprintf("%s (%d executions)", s.Result, s.Executions) }

func validateStoredProofs(c Contract, rr []Recorded) error {
	seenTrees := map[string]bool{}
	for i := 0; i < len(rr); i += 4 * len(c.Checks) {
		baseline := rr[i].Proof
		treatment := rr[i+len(c.Checks)].Proof
		sham := rr[i+2*len(c.Checks)].Proof
		revert := rr[i+3*len(c.Checks)].Proof
		if baseline.Valid {
			if seenTrees[baseline.Tree] {
				return errors.New("stored baselines repeat tree")
			}
			seenTrees[baseline.Tree] = true
		}
		for _, arm := range []TrialProof{treatment, sham} {
			if arm.Valid && (!baseline.Valid || arm.Trial.Commit == baseline.Trial.Commit || arm.Tree == baseline.Tree) {
				return errors.New("stored intervention repeats or lacks baseline")
			}
		}
		if treatment.Valid && sham.Valid && (treatment.Trial.Commit == sham.Trial.Commit || treatment.Tree == sham.Tree) {
			return errors.New("stored treatment and sham overlap")
		}
		if revert.Valid && (!baseline.Valid || !treatment.Valid || revert.Tree != baseline.Tree || revert.Trial.Commit == treatment.Trial.Commit || revert.Trial.Commit == baseline.Trial.Commit) {
			return errors.New("stored revert does not match baseline")
		}
	}
	return nil
}
