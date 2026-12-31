package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
)

func workerCommand(t *testing.T, s evidence.Store, args ...string) (map[string]any, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	e := roleCLI(context.Background(), append(args, "-store", s.Dir), &out, &errOut)
	var result map[string]any
	if e == nil {
		if e = json.Unmarshal(out.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
	}
	return result, e
}
func workerFixture(t *testing.T) (evidence.Store, evidence.Digest) {
	s := evidence.Store{Dir: t.TempDir()}
	p := fixturePlan(t, s, "worker")
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", p, "", &o)
	st, e := loadRoleOpen(s, o.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	v, e := expectedView(st, "navigator")
	if e != nil {
		t.Fatal(e)
	}
	id, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	return s, id
}
func TestPinnedRoleWorkerGrantRunReceiptAndBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native worker execution is Linux-only")
	}
	s, view := workerFixture(t)
	root := t.TempDir()
	program := filepath.Join(root, "worker")
	body := []byte(`#!/bin/sh
set -eu
test "$PWD" = "$HOME"
test "$HOME" = "$TMPDIR"
case "$PWD" in /tmp/attractor-role-worker-*/scratch) ;; *) exit 1;; esac
test ! -e .git
test -z "${OPENAI_API_KEY-}"
test -z "${ATTRACTOR_BINARY-}"
test "$(find . -type f | wc -l)" -eq 0
test "$ATTRACTOR_ROLE_WORKER_PROTOCOL" = 1
cat
`)
	if e := os.WriteFile(program, body, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("OPENAI_API_KEY", "dummy-not-real")
	t.Setenv("ATTRACTOR_BINARY", "dummy")
	t.Setenv("TMPDIR", s.Dir)
	hash := workerDigest(body)
	grantArgs := []string{"worker-grant", "-id", string(view), "-worker-sha256", hash, "-operator", "test-operator", "-timeout-seconds", "1", "-output-bytes", "8192"}
	n := fileCount(t, s)
	if _, e := workerCommand(t, s, grantArgs...); e == nil || fileCount(t, s) != n {
		t.Fatal("unapproved grant")
	}
	exceeds := append([]string(nil), grantArgs...)
	exceeds[8] = "2"
	if _, e := workerCommand(t, s, append(exceeds, "-allow")...); e == nil || fileCount(t, s) != n {
		t.Fatal("over-budget grant")
	}
	g, e := workerCommand(t, s, append(grantArgs, "-allow")...)
	if e != nil {
		t.Fatal(e)
	}
	grant := g["grant"].(string)
	n = fileCount(t, s)
	args := []string{"worker-run", "-id", grant, "-worker", program}
	if _, e = workerCommand(t, s, args...); e == nil || fileCount(t, s) != n {
		t.Fatal("unapproved run")
	}
	if e = os.WriteFile(program, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, append(args, "-allow")...); e == nil || fileCount(t, s) != n {
		t.Fatal("tampered executable")
	}
	if e = os.WriteFile(program, body, 0700); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(root, "linked-worker")
	if e = os.Symlink(program, link); e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, "worker-run", "-id", grant, "-worker", link, "-allow"); e == nil || fileCount(t, s) != n {
		t.Fatal("symlink executable accepted")
	}
	var stored workerGrant
	if _, e = roleGet(s, evidence.Digest(grant), "role-worker-grant", &stored); e != nil {
		t.Fatal(e)
	}
	stored.TimeoutSeconds = 2
	badGrant, e := rolePut(s, "role-worker-grant", []evidence.Digest{view}, stored)
	if e != nil {
		t.Fatal(e)
	}
	n = fileCount(t, s)
	if _, e = workerCommand(t, s, "worker-run", "-id", string(badGrant), "-worker", program, "-allow"); e == nil || fileCount(t, s) != n {
		t.Fatal("imported over-budget grant accepted")
	}
	if _, e = workerCommand(t, s, append(args, "-allow", "-id", grant)...); e == nil || fileCount(t, s) != n {
		t.Fatal("duplicate selector")
	}
	r, e := workerCommand(t, s, append(args, "-allow")...)
	if e != nil {
		t.Fatal(e)
	}
	if r["status"] != "completed" || r["assessment"] != "not-submitted" || r["isolation"] != "none-trusted-local" || r["receipt"] == nil {
		t.Fatal(r)
	}
	if r["worker_sha256"] != hash || r["brief_sha256"] == nil || r["view"] != string(view) {
		t.Fatal("incomplete inspected provenance", r)
	}
	if r["stdout_base64"] != nil {
		t.Fatal("raw data in notification")
	}
	receipt := r["receipt"].(string)
	check, e := workerCommand(t, s, "worker-inspect", "-id", receipt)
	if e != nil || !reflect.DeepEqual(check, r) {
		t.Fatal(check, e)
	}
	output := filepath.Join(root, "export")
	if _, e = workerCommand(t, s, "worker-export", "-id", receipt, "-out", output); e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(output)
	if e != nil {
		t.Fatal(e)
	}
	want, e := workerBrief(s, view, 1)
	if e != nil || !bytes.Equal(actual, want) {
		t.Fatal("exact projected bytes differ", e)
	}
	st, e := os.Stat(output)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("private export mode", e)
	}
	if _, e = workerCommand(t, s, "worker-export", "-id", receipt, "-out", output); e == nil {
		t.Fatal("overwrote export")
	}
	second, e := workerCommand(t, s, append(args, "-allow")...)
	if e != nil || second["receipt"] == r["receipt"] {
		t.Fatal("fresh explicit attempt not distinct", second, e)
	}
	var rec workerReceipt
	if _, e = roleGet(s, evidence.Digest(receipt), "role-worker-receipt", &rec); e != nil {
		t.Fatal(e)
	}
	rec.StdoutSHA256 = strings.Repeat("a", 64)
	forged, e := rolePut(s, "role-worker-receipt", []evidence.Digest{rec.Grant}, rec)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, "worker-inspect", "-id", string(forged)); e == nil {
		t.Fatal("rehashed forged output accepted")
	}
}
func TestWorkerFailuresStayUnknown(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native worker execution is Linux-only")
	}
	for _, tc := range []struct{ name, script, want string }{{"deadline", "sleep 10", "deadline-or-cancel"}, {"output", "head -c 8192 /dev/zero", "output-limit"}, {"combined", "head -c 200 /dev/zero; head -c 200 /dev/zero >&2", "output-limit"}, {"error", "exit 7", "process-error"}} {
		t.Run(tc.name, func(t *testing.T) {
			s, view := workerFixture(t)
			path := filepath.Join(t.TempDir(), "worker")
			body := []byte("#!/bin/sh\n" + tc.script + "\n")
			if e := os.WriteFile(path, body, 0700); e != nil {
				t.Fatal(e)
			}
			g, e := workerCommand(t, s, "worker-grant", "-id", string(view), "-worker-sha256", workerDigest(body), "-operator", "test", "-timeout-seconds", "1", "-output-bytes", "256", "-allow")
			if e != nil {
				t.Fatal(e)
			}
			r, e := workerCommand(t, s, "worker-run", "-id", g["grant"].(string), "-worker", path, "-allow")
			if e != nil {
				t.Fatal(e)
			}
			if r["status"] != "unknown" || r["reason"] != tc.want {
				t.Fatal(r)
			}
			id := r["receipt"].(string)
			if _, e = workerCommand(t, s, "worker-inspect", "-id", id); e != nil {
				t.Fatal(e)
			}
			if _, e = workerCommand(t, s, "worker-export", "-id", id, "-out", filepath.Join(t.TempDir(), "result")); e == nil {
				t.Fatal("failed worker exported as candidate")
			}
		})
	}
}

func TestWorkerRejectsArtifactRoleBeforeGrant(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	p := fixturePlan(t, s, "artifact-worker")
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", p, "", &o)
	input := filepath.Join(t.TempDir(), "empty.json")
	if e := os.WriteFile(input, []byte(`{"submissions":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		var a roleAdvance
		perform(t, s, "advance", o.Open, input, &a)
		o.Open = a.Open
	}
	st, e := loadRoleOpen(s, o.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	v, e := expectedView(st, "builder")
	if e != nil {
		t.Fatal(e)
	}
	id, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	n := fileCount(t, s)
	if _, e := workerCommand(t, s, "worker-grant", "-id", string(id), "-worker-sha256", strings.Repeat("a", 64), "-operator", "fixture", "-timeout-seconds", "1", "-output-bytes", "256", "-allow"); e == nil || fileCount(t, s) != n {
		t.Fatal("artifact role grant accepted")
	}
}
