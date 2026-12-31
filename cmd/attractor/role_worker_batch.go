package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// A batch is narrowly scoped to the complementary stage-two text roles.
// It does not advance the stage, accept a declaration, or grant a worker
// any new capability beyond its individual verified grant.
type workerBatchPlan struct {
	Schema         int               `json:"schema"`
	Open           evidence.Digest   `json:"open"`
	Grants         []evidence.Digest `json:"grants"`
	Parallelism    int               `json:"parallelism"`
	TimeoutSeconds int               `json:"timeout_seconds"`
}
type workerBatchAttempt struct {
	Plan    evidence.Digest `json:"plan"`
	Nonce   string          `json:"nonce"`
	Started string          `json:"started_at"`
}
type workerBatchRow struct {
	Role    rp.Role         `json:"role"`
	Grant   evidence.Digest `json:"grant"`
	Receipt evidence.Digest `json:"receipt"`
	Status  string          `json:"status"`
	Reason  string          `json:"reason"`
}
type workerBatchResult struct {
	Attempt  evidence.Digest  `json:"attempt"`
	Finished string           `json:"finished_at"`
	Rows     []workerBatchRow `json:"rows"`
}
type batchInput struct {
	Schema  int         `json:"schema"`
	Workers []batchPath `json:"workers"`
}
type batchPath struct {
	Grant evidence.Digest `json:"grant"`
	Path  string          `json:"path"`
}

const batchAttemptBytes = 2048
const batchFinalBytes = 8192

var batchRoles = [...]rp.Role{"theorist", "foresight"}

func batchPlanParents(p workerBatchPlan) []evidence.Digest {
	return append([]evidence.Digest{p.Open}, p.Grants...)
}
func validateBatchPlan(s evidence.Store, p workerBatchPlan) ([2]workerGrant, error) {
	var out [2]workerGrant
	if p.Schema != 1 || len(p.Grants) != len(batchRoles) || p.Parallelism < 1 || p.Parallelism > 2 || p.TimeoutSeconds < 1 || p.TimeoutSeconds > 60 {
		return out, errors.New("invalid stage-two batch shape or bounds")
	}
	st, e := loadRoleOpen(s, p.Open, 1)
	if e != nil {
		return out, e
	}
	if st.Open.Stage != 2 {
		return out, errors.New("worker batch requires exactly stage two")
	}
	if p.Grants[0] == p.Grants[1] {
		return out, errors.New("duplicate batch grant")
	}
	for i, role := range batchRoles {
		g, _, e := readWorkerGrant(s, p.Grants[i])
		if e != nil {
			return out, e
		}
		var v rp.View
		n, e := roleGet(s, g.View, "role-view", &v)
		if e != nil {
			return out, e
		}
		if !slices.Equal(n.Parents, []evidence.Digest{p.Open}) || v.Assignment.Role != role {
			return out, errors.New("batch requires both distinct ordered grants for the exact selected stage: theorist, foresight")
		}
		out[i] = g
	}
	return out, nil
}
func readBatchPlan(s evidence.Store, id evidence.Digest) (workerBatchPlan, [2]workerGrant, error) {
	var p workerBatchPlan
	n, e := roleGet(s, id, "role-worker-batch-plan", &p)
	if e != nil {
		return p, [2]workerGrant{}, e
	}
	if !slices.Equal(n.Parents, batchPlanParents(p)) {
		return p, [2]workerGrant{}, errors.New("worker batch plan parents differ")
	}
	gs, e := validateBatchPlan(s, p)
	return p, gs, e
}
func readBatchAttempt(s evidence.Store, id evidence.Digest) (workerBatchAttempt, workerBatchPlan, error) {
	var a workerBatchAttempt
	var p workerBatchPlan
	n, e := roleGet(s, id, "role-worker-batch-attempt", &a)
	if e != nil {
		return a, p, e
	}
	decoded, err := hex.DecodeString(a.Nonce)
	if err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != a.Nonce || !slices.Equal(n.Parents, []evidence.Digest{a.Plan}) {
		return a, p, errors.New("invalid batch attempt provenance")
	}
	if _, e = time.Parse(time.RFC3339Nano, a.Started); e != nil {
		return a, p, errors.New("invalid batch attempt clock")
	}
	p, _, e = readBatchPlan(s, a.Plan)
	return a, p, e
}
func batchResultParents(r workerBatchResult) []evidence.Digest {
	out := []evidence.Digest{r.Attempt}
	for _, row := range r.Rows {
		if row.Receipt != "" {
			out = append(out, row.Receipt)
		}
	}
	return out
}

func inspectBatchResult(s evidence.Store, id evidence.Digest) (workerBatchResult, workerBatchAttempt, workerBatchPlan, error) {
	var r workerBatchResult
	var a workerBatchAttempt
	var p workerBatchPlan
	n, e := roleGet(s, id, "role-worker-batch-result", &r)
	if e != nil {
		return r, a, p, e
	}
	a, p, e = readBatchAttempt(s, r.Attempt)
	if e != nil {
		return r, a, p, e
	}
	start, _ := time.Parse(time.RFC3339Nano, a.Started)
	end, e := time.Parse(time.RFC3339Nano, r.Finished)
	if e != nil || end.Before(start) || len(r.Rows) != len(batchRoles) || !slices.Equal(n.Parents, batchResultParents(r)) {
		return r, a, p, errors.New("invalid batch result framing")
	}
	var previousEnd time.Time
	notRunSeen := false
	nonces := map[string]bool{}
	// Stored timestamps are diagnostic claims, not trusted clocks. Still
	// reject internal contradictions in chronology and serial ordering.
	for i, row := range r.Rows {
		if row.Role != batchRoles[i] || row.Grant != p.Grants[i] {
			return r, a, p, errors.New("batch result roster differs from sealed plan")
		}
		if row.Receipt == "" {
			if row.Status != "not-run" || row.Reason != "deadline-or-cancel" {
				return r, a, p, errors.New("missing worker receipt must be explicit cancelled not-run")
			}
			notRunSeen = true
			continue
		}
		if p.Parallelism == 1 && notRunSeen {
			return r, a, p, errors.New("serial batch cannot launch after cancelled slot")
		}
		rec, _, e := inspectWorker(s, row.Receipt)
		if e != nil {
			return r, a, p, e
		}
		if nonces[rec.RunNonce] || rec.Attempt != r.Attempt || rec.Grant != row.Grant || rec.Status != row.Status || rec.Reason != row.Reason {
			return r, a, p, errors.New("worker receipt does not belong to selected batch attempt and role")
		}
		nonces[rec.RunNonce] = true
		rs, _ := time.Parse(time.RFC3339Nano, rec.Started)
		re, _ := time.Parse(time.RFC3339Nano, rec.Finished)
		if rs.Before(start) || re.After(end) || (p.Parallelism == 1 && !previousEnd.IsZero() && rs.Before(previousEnd)) {
			return r, a, p, errors.New("inconsistent worker batch chronology")
		}
		previousEnd = re
	}
	return r, a, p, nil
}
func batchReport(id evidence.Digest, r workerBatchResult, a workerBatchAttempt, p workerBatchPlan) map[string]any {
	completed, unknown, notRun := 0, 0, 0
	for _, row := range r.Rows {
		switch row.Status {
		case "completed":
			completed++
		case "unknown":
			unknown++
		case "not-run":
			notRun++
		}
	}
	return map[string]any{"batch_plan": a.Plan, "batch_attempt": r.Attempt, "batch_result": id, "open": p.Open, "parallelism": p.Parallelism, "timeout_seconds": p.TimeoutSeconds, "started_at": a.Started, "finished_at": r.Finished, "rows": r.Rows, "completed": completed, "unknown": unknown, "not_run": notRun, "separation": "procedural-unverified", "isolation": "none-trusted-local", "integrity": "verified-saved-claims", "assessment": "not-submitted", "usage": rp.Usage{}}
}

func readBatchInput(path string, out any) error {
	b, e := readSource(path)
	if e != nil {
		return e
	}
	if e = roleDecode(b, out); e != nil {
		return errors.New("invalid exact batch JSON input")
	}
	return nil
}

type batchRunItem struct {
	g     workerGrant
	brief []byte
	pin   harness.PinnedWorker
}

// Prepare every grant, projection and executable before saving the attempt,
// so a bad second binding cannot cause a first launch. No supplied worker
// arguments or inherited environment are supported.
func prepareBatch(s evidence.Store, id evidence.Digest, p workerBatchPlan, gs [2]workerGrant, input batchInput) ([2]batchRunItem, error) {
	var items [2]batchRunItem
	if input.Schema != 1 || len(input.Workers) != len(batchRoles) {
		return items, errors.New("batch needs explicit exact worker bindings")
	}
	childSizes := []int{}
	for i, ref := range p.Grants {
		if input.Workers[i].Grant != ref {
			return items, errors.New("batch worker bindings differ from ordered grants")
		}
		g, brief, e := readWorkerGrant(s, ref)
		if e != nil {
			return items, e
		}
		if g != gs[i] {
			return items, errors.New("batch grant changed")
		}
		pin, e := harness.PinWorker(input.Workers[i].Path, g.WorkerSHA256)
		if e != nil {
			return items, e
		}
		items[i] = batchRunItem{g, brief, pin}
		childSizes = append(childSizes, 2*g.OutputBytes+16384)
	}
	if e := s.PreflightFanout(id, batchAttemptBytes, childSizes, batchFinalBytes); e != nil {
		return items, e
	}
	return items, nil
}
func runWorkerBatch(ctx context.Context, s evidence.Store, id evidence.Digest, p workerBatchPlan, items [2]batchRunItem, errOut io.Writer) (evidence.Digest, workerBatchResult, workerBatchAttempt, error) {
	var r workerBatchResult
	var a workerBatchAttempt
	if e := ctx.Err(); e != nil {
		return "", r, a, e
	}
	nonce, e := newWorkerNonce()
	if e != nil {
		return "", r, a, e
	}
	scheduledAt := time.Now()
	a = workerBatchAttempt{Plan: id, Nonce: nonce, Started: scheduledAt.UTC().Format(time.RFC3339Nano)}
	aid, e := rolePut(s, "role-worker-batch-attempt", []evidence.Digest{id}, a)
	if e != nil {
		return "", r, a, e
	}
	if _, e = fmt.Fprintf(errOut, "Batch attempt: %s\n", aid); e != nil {
		return "", r, a, fmt.Errorf("batch attempt %s not launched; could not report attempt ID", aid)
	}
	// The deadline covers dispatch and execution; bounded worker pipe
	// cleanup plus local persistence may finish slightly afterward.
	run, cancel := context.WithDeadline(ctx, scheduledAt.Add(time.Duration(p.TimeoutSeconds)*time.Second))
	defer cancel()
	r = workerBatchResult{Attempt: aid, Rows: make([]workerBatchRow, len(batchRoles))}
	var errs [2]error
	for i, role := range batchRoles {
		r.Rows[i] = workerBatchRow{Role: role, Grant: p.Grants[i], Status: "not-run", Reason: "deadline-or-cancel"}
	}
	launch := func(i int) {
		if run.Err() != nil {
			return
		}
		item := items[i]
		rid, rec, e := runPinnedRoleWorker(run, s, p.Grants[i], item.g, item.brief, item.pin, aid)
		if e != nil {
			if rid == "" && rec.Grant == "" && (errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded)) {
				return
			}
			// The program may have run, but a receipt could not be saved.
			// Do not construct a false terminal report. Preserve the
			// immutable attempt and any other actual saved receipts.
			errs[i] = e
			return
		}
		r.Rows[i] = workerBatchRow{Role: batchRoles[i], Grant: p.Grants[i], Receipt: rid, Status: rec.Status, Reason: rec.Reason}
	}
	if p.Parallelism == 1 {
		for i := range batchRoles {
			launch(i)
			if errs[i] != nil {
				break
			}
		}
	} else {
		var wg sync.WaitGroup
		for i := range batchRoles {
			wg.Add(1)
			go func() { defer wg.Done(); launch(i) }()
		}
		wg.Wait()
	}
	for _, e := range errs {
		if e != nil {
			return "", r, a, fmt.Errorf("batch attempt %s is unfinalized after worker or evidence error", aid)
		}
	}
	r.Finished = time.Now().UTC().Format(time.RFC3339Nano)
	rid, e := rolePut(s, "role-worker-batch-result", batchResultParents(r), r)
	if e != nil {
		return "", r, a, fmt.Errorf("batch attempt %s is unfinalized; cannot save terminal result: %w", aid, e)
	}
	if _, _, _, e = inspectBatchResult(s, rid); e != nil {
		return "", r, a, fmt.Errorf("batch result %s saved, but inconsistent recorded timing or provenance: %w", rid, e)
	}
	return rid, r, a, nil
}

func roleWorkerBatchCLI(ctx context.Context, s evidence.Store, command string, root evidence.Digest, input string, allow bool, out, errOut io.Writer) error {
	enc := json.NewEncoder(out)
	switch command {
	case "worker-batch-seal":
		var p workerBatchPlan
		if e := readBatchInput(input, &p); e != nil {
			return e
		}
		if p.Open != root {
			return errors.New("batch input open differs from explicit selection")
		}
		if _, e := validateBatchPlan(s, p); e != nil {
			return e
		}
		id, e := rolePut(s, "role-worker-batch-plan", batchPlanParents(p), p)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"batch_plan": id, "open": p.Open, "grants": p.Grants, "parallelism": p.Parallelism, "timeout_seconds": p.TimeoutSeconds})
	case "worker-batch-run":
		if !allow {
			return errors.New("batch run requires explicit authorization")
		}
		p, gs, e := readBatchPlan(s, root)
		if e != nil {
			return e
		}
		var b batchInput
		if e = readBatchInput(input, &b); e != nil {
			return e
		}
		items, e := prepareBatch(s, root, p, gs, b)
		if e != nil {
			return e
		}
		id, r, a, e := runWorkerBatch(ctx, s, root, p, items, errOut)
		if e != nil {
			return e
		}
		return enc.Encode(batchReport(id, r, a, p))
	case "worker-batch-inspect":
		n, e := s.Get(root)
		if e != nil {
			return e
		}
		switch n.Kind {
		case "role-worker-batch-plan":
			p, _, e := readBatchPlan(s, root)
			if e != nil {
				return e
			}
			return enc.Encode(map[string]any{"batch_plan": root, "open": p.Open, "grants": p.Grants, "parallelism": p.Parallelism, "timeout_seconds": p.TimeoutSeconds, "state": "sealed", "integrity": "verified-saved-claims"})
		case "role-worker-batch-attempt":
			a, p, e := readBatchAttempt(s, root)
			if e != nil {
				return e
			}
			// An immutable attempt root alone says nothing about whether a
			// terminal result exists elsewhere. Never scan for one.
			return enc.Encode(map[string]any{"batch_plan": a.Plan, "batch_attempt": root, "open": p.Open, "state": "attempt-only", "integrity": "verified-saved-claims", "assessment": "not-submitted"})
		case "role-worker-batch-result":
			r, a, p, e := inspectBatchResult(s, root)
			if e != nil {
				return e
			}
			return enc.Encode(batchReport(root, r, a, p))
		default:
			return errors.New("expected exact batch plan, attempt, or result digest")
		}
	}
	return errors.New("unknown worker batch command")
}
