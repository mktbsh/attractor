//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

type batchFixtureData struct {
	s     evidence.Store
	p     workerBatchPlan
	input batchInput
	dir   string
	views [2]evidence.Digest
}

func batchFixture(t *testing.T, scripts [2]string, parallelism, wall int) batchFixtureData {
	t.Helper()
	dir := t.TempDir()
	s := evidence.Store{Dir: filepath.Join(dir, "store")}
	id := fixturePlan(t, s, "batch")
	var p rp.Plan
	if _, e := roleGet(s, id, "role-plan", &p); e != nil {
		t.Fatal(e)
	}
	for i := range p.Assignments {
		p.Assignments[i].Budget.Seconds = 20
	}
	id, e := rolePut(s, "role-plan", planParents(p), p)
	if e != nil {
		t.Fatal(e)
	}
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", id, "", &o)
	empty := filepath.Join(dir, "empty.json")
	if e = os.WriteFile(empty, []byte(`{"submissions":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	var a roleAdvance
	perform(t, s, "advance", o.Open, empty, &a)
	st, e := loadRoleOpen(s, a.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	bf := batchFixtureData{s: s, dir: dir, p: workerBatchPlan{Schema: 1, Open: a.Open, Parallelism: parallelism, TimeoutSeconds: wall, Grants: []evidence.Digest{}}, input: batchInput{Schema: 1}}
	for i, role := range batchRoles {
		v, e := expectedView(st, role)
		if e != nil {
			t.Fatal(e)
		}
		view, e := rolePut(s, "role-view", []evidence.Digest{a.Open}, v)
		if e != nil {
			t.Fatal(e)
		}
		bf.views[i] = view
		path := filepath.Join(dir, string(role)+"-worker")
		// Each fixture writes only within its own private workdir or the
		// test-specific marker directory embedded in the trusted script.
		body := []byte("#!/bin/sh\nset -eu\n" + strings.ReplaceAll(scripts[i], "MARKER", shellQuoteTest(filepath.Join(dir, string(role)+"-started"))) + "\n")
		if e = os.WriteFile(path, body, 0700); e != nil {
			t.Fatal(e)
		}
		g, e := workerCommand(t, s, "worker-grant", "-id", string(view), "-worker-sha256", workerDigest(body), "-operator", "fixture", "-timeout-seconds", "10", "-output-bytes", "4096", "-allow")
		if e != nil {
			t.Fatal(e)
		}
		gid := evidence.Digest(g["grant"].(string))
		bf.p.Grants = append(bf.p.Grants, gid)
		bf.input.Workers = append(bf.input.Workers, batchPath{Grant: gid, Path: path})
	}
	return bf
}
func batchFile(t *testing.T, v any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "batch.json")
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	return path
}
func batchSeal(t *testing.T, b batchFixtureData) evidence.Digest {
	t.Helper()
	m, e := workerCommand(t, b.s, "worker-batch-seal", "-id", string(b.p.Open), "-input", batchFile(t, b.p))
	if e != nil {
		t.Fatal(e)
	}
	return evidence.Digest(m["batch_plan"].(string))
}
func batchRun(t *testing.T, b batchFixtureData, plan evidence.Digest) (evidence.Digest, map[string]any) {
	t.Helper()
	m, e := workerCommand(t, b.s, "worker-batch-run", "-id", string(plan), "-input", batchFile(t, b.input), "-allow")
	if e != nil {
		t.Fatal(e)
	}
	return evidence.Digest(m["batch_result"].(string)), m
}
func TestBatchPairedProcessProvenanceAndNoSubmission(t *testing.T) {
	// The trusted fixtures expose start markers only to the operator and
	// assert they do not see the other fixture's private file. Timing
	// windows below establish overlap, not independent identities.
	b := batchFixture(t, [2]string{
		"test \"$PWD\" = \"$HOME\"; test -z \"${OPENAI_API_KEY-}\"; test ! -e peer; touch own; touch MARKER; sleep 0.2; cat",
		"test \"$PWD\" = \"$HOME\"; test -z \"${OPENAI_API_KEY-}\"; test ! -e own; touch peer; touch MARKER; sleep 0.2; cat",
	}, 2, 5)
	t.Setenv("OPENAI_API_KEY", "dummy")
	plan := batchSeal(t, b)
	n := fileCount(t, b.s)
	if _, e := workerCommand(t, b.s, "worker-batch-run", "-id", string(plan), "-input", batchFile(t, b.input)); e == nil || fileCount(t, b.s) != n {
		t.Fatal("batch run without authorization")
	}
	rid, report := batchRun(t, b, plan)
	if report["completed"] != float64(2) || report["assessment"] != "not-submitted" || fileCount(t, b.s) != n+4 {
		t.Fatal(report)
	}
	r, a, p, e := inspectBatchResult(b.s, rid)
	if e != nil {
		t.Fatal(e)
	}
	if p.Open != b.p.Open || a.Plan != plan {
		t.Fatal("wrong batch provenance")
	}
	var receipts [2]workerReceipt
	for i, row := range r.Rows {
		rec, body, e := inspectWorker(b.s, row.Receipt)
		if e != nil {
			t.Fatal(e)
		}
		receipts[i] = rec
		if rec.Attempt != r.Attempt || rec.Grant != b.p.Grants[i] || rec.View != b.views[i] {
			t.Fatal(rec)
		}
		expected, e := workerBrief(b.s, b.views[i], 10)
		if e != nil || !bytes.Equal(body, expected) {
			t.Fatal("role projection changed")
		}
	}
	// Timestamps observe dispatch windows, not CPU time.
	start1, _ := time.Parse(time.RFC3339Nano, receipts[0].Started)
	end1, _ := time.Parse(time.RFC3339Nano, receipts[0].Finished)
	start2, _ := time.Parse(time.RFC3339Nano, receipts[1].Started)
	end2, _ := time.Parse(time.RFC3339Nano, receipts[1].Finished)
	if !start1.Before(end2) || !start2.Before(end1) {
		t.Fatal("parallel worker windows did not overlap")
	}
	got, e := workerCommand(t, b.s, "worker-batch-inspect", "-id", string(rid))
	if e != nil || !reflect.DeepEqual(got, report) {
		t.Fatal(got, e)
	}
	attempt, e := workerCommand(t, b.s, "worker-batch-inspect", "-id", string(r.Attempt))
	if e != nil || attempt["state"] != "attempt-only" || attempt["batch_result"] != nil {
		t.Fatal(attempt, e)
	}
	rid2, _ := batchRun(t, b, plan)
	if rid2 == rid {
		t.Fatal("repeat reused attempt")
	}
	r2, _, _, e := inspectBatchResult(b.s, rid2)
	if e != nil {
		t.Fatal(e)
	}
	r.Rows[0].Receipt = r2.Rows[0].Receipt
	forged, e := rolePut(b.s, "role-worker-batch-result", batchResultParents(r), r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, b.s, "worker-batch-inspect", "-id", string(forged)); e == nil {
		t.Fatal("receipt from unrelated batch accepted")
	}
}
func TestBatchPreflightsAllGrantsAndExactSelections(t *testing.T) {
	b := batchFixture(t, [2]string{"touch MARKER; cat", "touch MARKER; cat"}, 2, 5)
	n := fileCount(t, b.s)
	bad := b.p
	bad.Grants = []evidence.Digest{b.p.Grants[0], b.p.Grants[0]}
	for _, bad := range []workerBatchPlan{bad, {Schema: 1, Open: b.p.Open, Grants: []evidence.Digest{b.p.Grants[1], b.p.Grants[0]}, Parallelism: 2, TimeoutSeconds: 5}, {Schema: 1, Open: b.p.Open, Grants: b.p.Grants, Parallelism: 3, TimeoutSeconds: 5}, {Schema: 1, Open: b.p.Open, Grants: b.p.Grants, Parallelism: 2, TimeoutSeconds: 61}} {
		if _, e := workerCommand(t, b.s, "worker-batch-seal", "-id", string(b.p.Open), "-input", batchFile(t, bad)); e == nil || fileCount(t, b.s) != n {
			t.Fatal("invalid batch sealed")
		}
	}
	plan := batchSeal(t, b)
	n = fileCount(t, b.s)
	if e := os.WriteFile(b.input.Workers[1].Path, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := workerCommand(t, b.s, "worker-batch-run", "-id", string(plan), "-input", batchFile(t, b.input), "-allow"); e == nil || fileCount(t, b.s) != n {
		t.Fatal("bad second worker launched batch")
	}
	if _, e := os.Stat(filepath.Join(b.dir, "theorist-started")); !os.IsNotExist(e) {
		t.Fatal("first worker launched before second pin")
	}
	if _, e := workerCommand(t, b.s, "worker-batch-run", "-id", string(plan), "-id", string(plan), "-input", batchFile(t, b.input), "-allow"); e == nil {
		t.Fatal("duplicate batch selector")
	}
}
func TestBatchRetainsMixedFailureAndDeadline(t *testing.T) {
	t.Run("mixed", func(t *testing.T) {
		b := batchFixture(t, [2]string{"exit 7", "echo ok"}, 2, 5)
		id, report := batchRun(t, b, batchSeal(t, b))
		if report["completed"] != float64(1) || report["unknown"] != float64(1) {
			t.Fatal(report)
		}
		r, _, _, e := inspectBatchResult(b.s, id)
		if e != nil {
			t.Fatal(e)
		}
		if r.Rows[0].Reason != "process-error" || r.Rows[1].Status != "completed" {
			t.Fatal(r)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		b := batchFixture(t, [2]string{"touch MARKER; sleep 10", "touch MARKER; echo ok"}, 1, 1)
		id, report := batchRun(t, b, batchSeal(t, b))
		if report["unknown"] != float64(1) || report["not_run"] != float64(1) {
			t.Fatal(report)
		}
		r, _, _, e := inspectBatchResult(b.s, id)
		if e != nil {
			t.Fatal(e)
		}
		if r.Rows[0].Reason != "deadline-or-cancel" || r.Rows[1].Receipt != "" {
			t.Fatal(r)
		}
		if _, e = os.Stat(filepath.Join(b.dir, "foresight-started")); !os.IsNotExist(e) {
			t.Fatal("queued role launched after deadline")
		}
	})
}
func TestBatchActualSIGTERMRetainsBothTerminalSlots(t *testing.T) {
	b := batchFixture(t, [2]string{"printf '%s\\n' \"$$\" > MARKER; sleep 30", "printf '%s\\n' \"$$\" > MARKER; sleep 30"}, 2, 20)
	plan := batchSeal(t, b)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(bin, "-test.run=^TestRoleWorkerCLIChild$", "--", "role", "worker-batch-run", "-store", b.s.Dir, "-id", string(plan), "-input", batchFile(t, b.input), "-allow")
	cmd.Env = append(os.Environ(), "ATTRACTOR_TEST_ROLE_WORKER_CLI=1")
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var pids [2]int
	defer func() {
		_ = cmd.Process.Kill()
		for _, pid := range pids {
			if pid > 1 {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}
	}()
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		for i, role := range batchRoles {
			if pids[i] != 0 {
				continue
			}
			raw, e := os.ReadFile(filepath.Join(b.dir, string(role)+"-started"))
			if e == nil {
				pids[i], _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			}
		}
		if pids[0] > 1 && pids[1] > 1 {
			break
		}
		select {
		case e = <-done:
			t.Fatal("batch exited before signal", e, errs.String())
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pids[0] <= 1 || pids[1] <= 1 {
		t.Fatal("both workers did not launch")
	}
	if e = cmd.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e != nil {
			t.Fatal("no terminal result", e, errs.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("batch cancellation timed out")
	}
	var report map[string]any
	if e = json.Unmarshal(out.Bytes(), &report); e != nil {
		t.Fatal(e, out.String())
	}
	if report["unknown"] != float64(2) || report["completed"] != float64(0) || report["not_run"] != float64(0) {
		t.Fatal(report)
	}
	rid := evidence.Digest(report["batch_result"].(string))
	r, _, _, e := inspectBatchResult(b.s, rid)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range r.Rows {
		if row.Reason != "deadline-or-cancel" {
			t.Fatal(r)
		}
	}
	for i, pid := range pids {
		alive, e := workerPIDExecuting(pid)
		if e != nil || alive {
			t.Fatal("worker still executing", pid, e)
		}
		pids[i] = 0
	}
}

func TestWorkerBatchStandaloneReceiptMustNotPrecedeAttempt(t *testing.T) {
	b := batchFixture(t, [2]string{"cat", "cat"}, 2, 5)
	plan := batchSeal(t, b)
	rid, _ := batchRun(t, b, plan)
	r, a, _, e := inspectBatchResult(b.s, rid)
	if e != nil {
		t.Fatal(e)
	}
	rec, _, e := inspectWorker(b.s, r.Rows[0].Receipt)
	if e != nil {
		t.Fatal(e)
	}
	candidate := workerCandidate{Schema: 1, View: rec.View, Role: "theorist", Statement: "fixture claim", Falsifier: "opposite"}
	data, e := json.Marshal(candidate)
	if e != nil {
		t.Fatal(e)
	}
	setCandidateBytes(&rec, data)
	// Positive control proves this candidate would normally project a draft.
	valid, e := rolePut(b.s, "role-worker-receipt", workerReceiptParents(rec), rec)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, b.s, "worker-draft", "-id", string(valid)); e != nil {
		t.Fatal("positive control", e)
	}
	start, _ := time.Parse(time.RFC3339Nano, a.Started)
	rec.Started = start.Add(-time.Second).Format(time.RFC3339Nano)
	rec.Finished = start.Add(-time.Millisecond).Format(time.RFC3339Nano)
	bad, e := rolePut(b.s, "role-worker-receipt", workerReceiptParents(rec), rec)
	if e != nil {
		t.Fatal(e)
	}
	n := fileCount(t, b.s)
	for _, cmd := range []string{"worker-inspect", "worker-draft"} {
		if _, e = workerCommand(t, b.s, cmd, "-id", string(bad)); e == nil || fileCount(t, b.s) != n {
			t.Fatal("rehashed pre-attempt receipt accepted", cmd, e)
		}
	}
}
