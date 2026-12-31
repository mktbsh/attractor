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
	"github.com/mktbsh/attractor/internal/experiment"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func builderGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	c := exec.Command("/usr/bin/git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
	b, e := c.CombinedOutput()
	if e != nil {
		t.Fatal(args, string(b), e)
	}
	return strings.TrimSpace(string(b))
}
func builderFixture(t *testing.T) (evidence.Store, evidence.Digest, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	repo := filepath.Join(dir, "source")
	if e := os.Mkdir(repo, 0700); e != nil {
		t.Fatal(e)
	}
	builderGit(t, repo, "init", "--quiet", "--template=")
	for name, value := range map[string]string{"a.txt": "old-history-marker\n", "b.txt": "unchanged\n"} {
		if e := os.WriteFile(filepath.Join(repo, name), []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	builderGit(t, repo, "add", ".")
	builderGit(t, repo, "commit", "-qm", "private older commit")
	old := builderGit(t, repo, "rev-parse", "HEAD")
	if e := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("base\n"), 0600); e != nil {
		t.Fatal(e)
	}
	builderGit(t, repo, "commit", "-qam", "approved source")
	base := builderGit(t, repo, "rev-parse", "HEAD")
	// Deliberately private config and dirty working tree must not transfer.
	builderGit(t, repo, "config", "fixture.private", "not-worker-input")
	builderGit(t, repo, "remote", "add", "origin", "https://example.invalid/private")
	if e := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty-original\n"), 0600); e != nil {
		t.Fatal(e)
	}
	s := evidence.Store{Dir: filepath.Join(dir, "store")}
	plan := fixturePlan(t, s, "builder")
	var p rp.Plan
	if _, e := roleGet(s, plan, "role-plan", &p); e != nil {
		t.Fatal(e)
	}
	var c experiment.Contract
	if _, e := roleGet(s, evidence.Digest(p.Experiment), "contract", &c); e != nil {
		t.Fatal(e)
	}
	c.Base = base
	exp, e := experiment.Seal(s, c)
	if e != nil {
		t.Fatal(e)
	}
	p.Base = base
	p.Experiment = string(exp)
	p.Scope = "contract:" + string(exp)
	for i := range p.Assignments {
		p.Assignments[i].Budget.Seconds = 10
	}
	plan, e = rolePut(s, "role-plan", planParents(p), p)
	if e != nil {
		t.Fatal(e)
	}
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", plan, "", &o)
	input := batchFile(t, map[string]any{"submissions": []evidence.Digest{}})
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
	view, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
	if e != nil {
		t.Fatal(e)
	}
	return s, view, repo, base, old
}
func builderGrantAndWorker(t *testing.T, s evidence.Store, view evidence.Digest, repo, script string) (evidence.Digest, string) {
	t.Helper()
	body := []byte("#!/bin/sh\nset -eu\n" + script + "\n")
	worker := filepath.Join(t.TempDir(), "worker")
	if e := os.WriteFile(worker, body, 0700); e != nil {
		t.Fatal(e)
	}
	path := batchFile(t, map[string]any{"paths": []string{"a.txt"}})
	g, e := workerCommand(t, s, "worker-builder-grant", "-id", string(view), "-repo", repo, "-input", path, "-worker-sha256", workerDigest(body), "-operator", "fixture", "-timeout-seconds", "5", "-output-bytes", "2048", "-allow")
	if e != nil {
		t.Fatal(e)
	}
	return evidence.Digest(g["grant"].(string)), worker
}
func TestBuilderCandidateExactDirectParentAndManualImport(t *testing.T) {
	s, view, repo, base, old := builderFixture(t)
	baseTree := builderGit(t, repo, "rev-parse", base+"^{tree}")
	t.Setenv("OPENAI_API_KEY", "dummy-not-real")
	t.Setenv("GIT_DIR", "not-forwarded")
	// Confirm only the selected source commit is present, private config and
	// remote aren't transferred, and the source's dirty file is not read.
	script := "test -z \"${OPENAI_API_KEY-}\"\ntest -z \"${GIT_DIR-}\"\ntest \"$(cat a.txt)\" = base\ntest \"$(git rev-list --count HEAD)\" = 1\ntest \"$(git rev-parse HEAD^{tree})\" = " + baseTree + "\n! git cat-file -e " + base + " 2>/dev/null\n! git cat-file -e " + old + " 2>/dev/null\ntest -z \"$(git remote)\"\n! git config --get fixture.private\nprintf 'candidate\\n' > a.txt\nprintf 'sensitive stdout marker'\n"
	grant, path := builderGrantAndWorker(t, s, view, repo, script)
	// Do not leave the deliberately bogus caller Git override set for the
	// fixture's own Git commands. Worker gets no override regardless.
	n := fileCount(t, s)
	if _, e := workerCommand(t, s, "worker-builder-run", "-id", string(grant), "-repo", repo, "-worker", path); e == nil || fileCount(t, s) != n {
		t.Fatal("builder launched without allow")
	}
	r, e := workerCommand(t, s, "worker-builder-run", "-id", string(grant), "-repo", repo, "-worker", path, "-allow")
	if e != nil {
		t.Fatal(e)
	}
	if r["status"] != "candidate-recorded" || r["assessment"] != "not-submitted" {
		t.Fatal(r)
	}
	if fileCount(t, s) != n+1 {
		t.Fatal("unexpected writes")
	}
	rid := r["builder_receipt"].(string)
	raw, e := os.ReadFile(filepath.Join(s.Dir, rid+".json"))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(raw, []byte("sensitive stdout marker")) || r["stdout_base64"] != nil {
		t.Fatal("raw output retained")
	}
	if data, e := os.ReadFile(filepath.Join(repo, "a.txt")); e != nil || string(data) != "dirty-original\n" {
		t.Fatal("source checkout changed", e)
	}
	t.Setenv("GIT_DIR", filepath.Join(repo, ".git"))
	if builderGit(t, repo, "rev-parse", "HEAD") != base {
		t.Fatal("source ref modified")
	}
	if _, e = workerCommand(t, s, "worker-builder-verify", "-id", rid, "-repo", repo); e == nil {
		t.Fatal("candidate was unexpectedly present in source")
	}
	bundle := filepath.Join(t.TempDir(), "candidate.bundle")
	ex, e := workerCommand(t, s, "worker-builder-export", "-id", rid, "-out", bundle)
	if e != nil || !reflect.DeepEqual(r, ex) {
		t.Fatal(ex, e)
	}
	bundleRaw, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(bundleRaw, []byte("approved source")) || !bytes.Contains(bundleRaw, []byte("Attractor approved prerequisite")) {
		t.Fatal("unredacted original prerequisite metadata")
	}
	st, e := os.Stat(bundle)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("private bundle export", e)
	}
	if _, e = workerCommand(t, s, "worker-builder-export", "-id", rid, "-out", bundle); e == nil {
		t.Fatal("overwrote bundle")
	}
	// Explicit operator import into a separate fixture clone.
	clone := filepath.Join(t.TempDir(), "destination")
	// Clear GIT_DIR entirely for the independent clone operation.
	t.Setenv("GIT_DIR", "")
	cmd := exec.Command("/usr/bin/git", "clone", "-q", "--no-local", repo, clone)
	// Use fixed env since the source deliberately has no credentials.
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	t.Setenv("GIT_DIR", filepath.Join(clone, ".git"))
	builderGit(t, clone, "bundle", "verify", bundle)
	builderGit(t, clone, "fetch", bundle, "refs/heads/attractor-candidate:refs/heads/review-candidate")
	commit := r["candidate_commit"].(string)
	if builderGit(t, clone, "rev-parse", "refs/heads/review-candidate") != commit || builderGit(t, clone, "rev-parse", commit+"^") != base {
		t.Fatal("wrong imported lineage")
	}
	v, e := workerCommand(t, s, "worker-builder-verify", "-id", rid, "-repo", clone)
	if e != nil || v["git_verification"] != "verified-imported-candidate" {
		t.Fatal(v, e)
	}
	if builderGit(t, clone, "show", commit+":a.txt") != "candidate" {
		t.Fatal("wrong artifact bytes")
	}
	if _, e = workerCommand(t, s, "worker-builder-inspect", "-id", rid); e != nil {
		t.Fatal(e)
	}
	var saved builderReceipt
	if _, e = roleGet(s, evidence.Digest(rid), "role-builder-receipt", &saved); e != nil {
		t.Fatal(e)
	}
	saved.Artifact.BundleSHA256 = strings.Repeat("0", 64)
	forged, e := rolePut(s, "role-builder-receipt", []evidence.Digest{saved.Grant}, saved)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, "worker-builder-inspect", "-id", string(forged)); e == nil {
		t.Fatal("tampered bundle digest accepted")
	}

	// A Builder receipt is not a role submission and cannot be used as a
	// text worker declaration. Future explicit submit remains separate.
	if _, e = workerCommand(t, s, "worker-draft", "-id", rid); e == nil {
		t.Fatal("artifact receipt implicitly projected as declaration")
	}
}
func TestBuilderRejectsOutsidePathsModesLinksAndFailure(t *testing.T) {
	for name, script := range map[string]string{
		"outside":      "echo changed > b.txt",
		"new":          "echo changed > new.txt",
		"removed":      "rm a.txt",
		"symlink":      "rm a.txt; ln -s b.txt a.txt",
		"mode":         "chmod +x a.txt; echo changed > a.txt",
		"no-change":    ":",
		"bad-metadata": "rm -rf .git; ln -s b.txt .git; echo changed > a.txt",
		"nonzero":      "echo changed > a.txt; exit 7",
		"fifo":         "rm a.txt; mkfifo a.txt",
		"overflow":     "echo changed > a.txt; head -c 4096 /dev/zero",
		"large-file":   "head -c 1048577 /dev/zero > a.txt",
	} {
		t.Run(name, func(t *testing.T) {
			s, view, repo, _, _ := builderFixture(t)
			g, w := builderGrantAndWorker(t, s, view, repo, script)
			r, e := workerCommand(t, s, "worker-builder-run", "-id", string(g), "-repo", repo, "-worker", w, "-allow")
			if e != nil {
				t.Fatal(e)
			}
			if r["status"] != "unknown" || r["candidate_commit"] != nil {
				t.Fatal(r)
			}
			if _, e = workerCommand(t, s, "worker-builder-export", "-id", r["builder_receipt"].(string), "-out", filepath.Join(t.TempDir(), "bad")); e == nil {
				t.Fatal("invalid artifact exported")
			}
		})
	}
}
func TestBuilderReadOnlyAndTamper(t *testing.T) {
	s, view, repo, _, _ := builderFixture(t)
	g, w := builderGrantAndWorker(t, s, view, repo, "echo changed > a.txt")
	n := fileCount(t, s)
	if e := os.WriteFile(w, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := workerCommand(t, s, "worker-builder-run", "-id", string(g), "-repo", repo, "-worker", w, "-allow"); e == nil || fileCount(t, s) != n {
		t.Fatal("tampered worker executed")
	}
	var grant builderGrant
	if _, e := roleGet(s, g, "role-builder-grant", &grant); e != nil {
		t.Fatal(e)
	}
	grant.BaseTree = strings.Repeat("a", len(grant.BaseTree))
	bad, e := rolePut(s, "role-builder-grant", []evidence.Digest{view}, grant)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, "worker-builder-run", "-id", string(bad), "-repo", repo, "-worker", w, "-allow"); e == nil {
		t.Fatal("forged source tree accepted")
	}
	var v rp.View
	node, e := roleGet(s, view, "role-view", &v)
	if e != nil {
		t.Fatal(e)
	}
	if len(node.Parents) != 1 {
		t.Fatal("fixture")
	}
	// No executable stdout is interpreted as an authorization or judgment.
}

func TestBuilderNoWorkerGitStateInterpreted(t *testing.T) {
	s, view, repo, _, _ := builderFixture(t)
	marker := filepath.Join(t.TempDir(), "hook-was-run")
	script := "mkdir -p .git/hooks; printf '#!/bin/sh\n touch " + shellQuoteTest(marker) + "\n' > .git/hooks/post-commit; chmod +x .git/hooks/post-commit; git config core.hooksPath .git/hooks; echo changed > a.txt"
	g, w := builderGrantAndWorker(t, s, view, repo, script)
	r, e := workerCommand(t, s, "worker-builder-run", "-id", string(g), "-repo", repo, "-worker", w, "-allow")
	if e != nil || r["status"] != "candidate-recorded" {
		t.Fatal(r, e)
	}
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("worker provided hook executed")
	}
}
func TestBuilderActualSIGTERMNoCandidate(t *testing.T) {
	s, view, repo, _, _ := builderFixture(t)
	marker := filepath.Join(t.TempDir(), "pid")
	script := "echo changed > a.txt; printf '%s\n' \"$$\" > " + shellQuoteTest(marker) + "; sleep 30"
	g, w := builderGrantAndWorker(t, s, view, repo, script)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(bin, "-test.run=^TestRoleWorkerCLIChild$", "--", "role", "worker-builder-run", "-store", s.Dir, "-id", string(g), "-repo", repo, "-worker", w, "-allow")
	cmd.Env = append(os.Environ(), "ATTRACTOR_TEST_ROLE_WORKER_CLI=1")
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	pid := 0
	defer func() {
		_ = cmd.Process.Kill()
		if pid > 1 {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}()
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		raw, e := os.ReadFile(marker)
		if e == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			if pid > 1 {
				break
			}
		}
		select {
		case e = <-done:
			t.Fatal("builder exited before signal", e, errs.String())
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid <= 1 {
		t.Fatal("worker did not launch")
	}
	if e = cmd.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e != nil {
			t.Fatal(e, errs.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("builder cancellation hung")
	}
	var r map[string]any
	if e = json.Unmarshal(out.Bytes(), &r); e != nil {
		t.Fatal(e, out.String())
	}
	if r["status"] != "unknown" || r["candidate_commit"] != nil || r["process_reason"] != "deadline-or-cancel" {
		t.Fatal(r)
	}
	alive, e := workerPIDExecuting(pid)
	if e != nil || alive {
		t.Fatal("worker remained executing", pid, e)
	}
	pid = 0
}

func TestBuilderHistoricalGrantCannotRerun(t *testing.T) {
	archive := filepath.Join("..", "..", "dogfood", "builder", "driver")
	s := evidence.Store{Dir: archive}
	rid := "fb8f94fff25f1ad334691f1fe3fd2f35464bd28921998c437145e698992ca193"
	r, e := workerCommand(t, s, "worker-builder-inspect", "-id", rid)
	if e != nil || r["status"] != "candidate-recorded" {
		t.Fatal(r, e)
	}
	if _, e = workerCommand(t, s, "worker-builder-run", "-id", r["grant"].(string), "-repo", t.TempDir(), "-worker", filepath.Join(t.TempDir(), "absent"), "-allow"); e == nil || !strings.Contains(e.Error(), "historical builder grant") {
		t.Fatal("v1 grant may execute", e)
	}
}
