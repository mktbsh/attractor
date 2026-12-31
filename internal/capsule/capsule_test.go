//go:build linux

package capsule

import (
	"context"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func putFile(t *testing.T, p, s string) { t.Helper(); must(t, os.WriteFile(p, []byte(s), 0700)) }
func git(t *testing.T, d string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", d, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false"}, args...)...)
	o, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %v %s", args, e, o)
	}
	return strings.TrimSpace(string(o))
}
func setup(t *testing.T, body string) (Capsule, Runtime, evidence.Store, harness.Git) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	putFile(t, filepath.Join(repo, "data"), "committed")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	sha := git(t, repo, "rev-parse", "HEAD")
	putFile(t, filepath.Join(repo, "data"), "dirty")
	tmp := t.TempDir()
	program := filepath.Join(tmp, "program")
	prog := "#!/bin/sh\n" + body + "\n"
	putFile(t, program, prog)
	rt, e := exec.LookPath("prlimit")
	if e != nil {
		t.Skip("requires util-linux prlimit")
	}
	rt, e = filepath.EvalSymlinks(rt)
	must(t, e)
	blob, e := os.ReadFile(rt)
	must(t, e)
	dep := filepath.Join(tmp, "data")
	must(t, os.Mkdir(dep, 0700))
	putFile(t, filepath.Join(dep, "expected"), "reviewed")
	c := Capsule{Schema: 1, Task: "fixture", Commit: sha, Mode: "trusted-local", ProgramSHA256: hash([]byte(prog)), RuntimeSHA256: hash(blob), RuntimeArgv: []string{}, Dependencies: []File{{"expected", hash([]byte("reviewed"))}}, Capabilities: []string{"trusted-native", "snapshot-read", "scratch-write"}, Limits: Limits{3, 1024, 2, 256 << 20, 1 << 20, 64}}
	return c, Runtime{Program: program, Runtime: rt, DependencyDir: dep, Allow: true}, evidence.Store{Dir: filepath.Join(tmp, "store")}, harness.Git{Repo: repo}
}
func TestCapsuleActualLimitsAndSnapshot(t *testing.T) {
	c, rt, s, g := setup(t, `test "$(cat "$1/data")" = committed
test ! -e "$1/.git"
test "$(cat "$3/expected")" = reviewed
test "$(ulimit -t)" = 2
test "$(ulimit -v)" = 262144
test "$(ulimit -n)" = 64
test "$(ulimit -f)" = 2048
test "${CAP_TEST_SECRET-unset}" = unset
printf approved`)
	t.Setenv("CAP_TEST_SECRET", "dummy")
	id, e := Seal(s, c)
	must(t, e)
	if _, e = GrantCapsule(s, id, "operator", false); e == nil {
		t.Fatal("unapproved grant")
	}
	grant, e := GrantCapsule(s, id, "operator", true)
	must(t, e)
	rt.Allow = false
	if _, e = Run(context.Background(), s, g, grant, rt); e == nil {
		t.Fatal("unapproved run")
	}
	rt.Allow = true
	res, e := Run(context.Background(), s, g, grant, rt)
	must(t, e)
	r, e := Inspect(s, res)
	must(t, e)
	if r.Status != "completed" || r.Isolation != "none-trusted-local" || r.OutputSHA256 != hash([]byte("approved")) {
		t.Fatal(r)
	}
}
func TestCapsuleFailClosed(t *testing.T) {
	c, rt, s, g := setup(t, "exit 0")
	c.Mode = "untrusted"
	id, e := Seal(s, c)
	must(t, e)
	if _, e = GrantCapsule(s, id, "operator", true); e == nil {
		t.Fatal("untrusted grant accepted")
	}
	c.Mode = "trusted-local"
	id, e = Seal(s, c)
	must(t, e)
	grant, e := GrantCapsule(s, id, "operator", true)
	must(t, e)
	putFile(t, filepath.Join(rt.DependencyDir, "expected"), "tampered")
	if _, e = Run(context.Background(), s, g, grant, rt); e == nil {
		t.Fatal("tampered dependency executed")
	}
}
func TestCapsuleBoundedOutputAndDeadline(t *testing.T) {
	for _, tc := range []struct{ prog, reason string }{{"head -c 4096 /dev/zero", "output-limit"}, {"sleep 10", "deadline"}} {
		t.Run(tc.reason, func(t *testing.T) {
			c, rt, s, g := setup(t, tc.prog)
			c.Limits.WallSeconds = 1
			id, e := Seal(s, c)
			must(t, e)
			grant, e := GrantCapsule(s, id, "operator", true)
			must(t, e)
			res, e := Run(context.Background(), s, g, grant, rt)
			must(t, e)
			r, e := Inspect(s, res)
			must(t, e)
			if r.Status != "unknown" || r.Reason != tc.reason {
				t.Fatal(r)
			}
		})
	}
}
