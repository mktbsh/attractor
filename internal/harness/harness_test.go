package harness

import (
	"context"
	"encoding/json"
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
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false"}, args...)...)
	b, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %v %s", args, e, b)
	}
	return strings.TrimSpace(string(b))
}
func put(t *testing.T, file, s string) { t.Helper(); must(t, os.WriteFile(file, []byte(s), 0600)) }
func fixture(t *testing.T) (Git, Plan, Bindings) {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	put(t, filepath.Join(repo, "app.json"), "{\"port\":8080}")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	base := git(t, repo, "rev-parse", "HEAD")
	g := Git{repo}
	dst := filepath.Join(t.TempDir(), "lines")
	must(t, g.Fork(context.Background(), base, dst, []string{"cache", "retry"}))
	ids := Bindings{}
	for _, a := range []string{"cache", "retry"} {
		dir := filepath.Join(dst, a)
		put(t, filepath.Join(dir, "approach.txt"), a)
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-qm", a)
		ids[a] = git(t, dir, "rev-parse", "HEAD")
	}
	control := filepath.Join(dst, "cache")
	put(t, filepath.Join(control, "app.json"), "{\"port\":443}")
	git(t, control, "commit", "-qam", "one path")
	ids["configure"] = git(t, control, "rev-parse", "HEAD")
	p := Plan{Schema: 1, Task: "Observe port contract", Base: base, Checks: []Check{{"port", "app.json", "/port", json.RawMessage("443")}}, Concepts: []Concept{{"common-port", 1, "Configurations disagree with the service contract", "port", 2, "A passing independent configuration breaks universality"}}, Slots: []Slot{{"cache", "Cache", nil}, {"retry", "Retry", nil}, {"configure", "Set port", &Intervention{"cache", "app.json", "port mismatch causes failure"}}}}
	return g, p, ids
}
func TestLifecycle(t *testing.T) {
	g, p, ids := fixture(t)
	ctx := context.Background()
	dir := t.TempDir()
	file, e := Seal(dir, p)
	must(t, e)
	locked, e := OpenPlan(file)
	must(t, e)
	if _, e = locked.Brief("nope"); e == nil {
		t.Fatal("unknown brief")
	}
	r, e := Run(ctx, g, locked, ids)
	must(t, e)
	if len(r.Candidates) != 1 || len(r.Candidates[0].Strategies) != 2 || len(r.Comparisons) != 1 || r.Comparisons[0].Outcome != "recovered" {
		t.Fatalf("%+v / %+v", r.Candidates, r.Comparisons)
	}
	receipt, e := Save(dir, r)
	must(t, e)
	again, e := Save(dir, r)
	must(t, e)
	if receipt != again {
		t.Fatal("not idempotent")
	}
	_, e = Verify(ctx, g, receipt)
	must(t, e)
	c := p.Concepts[0]
	c.Version++
	b, _ := Encode(c)
	spec := filepath.Join(dir, "next.json")
	put(t, spec, string(b))
	proposal, e := Propose(ctx, g, receipt, spec, "Refine terms")
	must(t, e)
	if proposal.Status != "pending-human-review" || proposal.Replaces != 1 {
		t.Fatal(proposal)
	}
	put(t, receipt, "{}")
	if _, e = Verify(ctx, g, receipt); e == nil {
		t.Fatal("tamper accepted")
	}
	put(t, file, "{}")
	if _, e = OpenPlan(file); e == nil {
		t.Fatal("plan tamper accepted")
	}
}
func TestNoFalseSignals(t *testing.T) {
	g, p, ids := fixture(t)
	ids["retry"] = strings.Repeat("1", 40)
	r, e := Run(context.Background(), g, p, ids)
	must(t, e)
	if len(r.Candidates) != 0 || r.Lines[1].Assessment != "unknown" {
		t.Fatal(r)
	}
	p.Slots[2].Intervention.Path = "unrelated.txt"
	r, e = Run(context.Background(), g, p, ids)
	must(t, e)
	if r.Comparisons[0].Outcome != "unknown" {
		t.Fatal(r.Comparisons)
	}
	delete(ids, "retry")
	if _, e = p.Bind(ids); e == nil {
		t.Fatal("missing slot accepted")
	}
}
func TestDuplicateTreeDoesNotCount(t *testing.T) {
	g, p, ids := fixture(t)
	git(t, g.Repo, "checkout", "--detach", ids["cache"])
	git(t, g.Repo, "commit", "-qm", "alias", "--allow-empty")
	ids["retry"] = git(t, g.Repo, "rev-parse", "HEAD")
	r, e := Run(context.Background(), g, p, ids)
	must(t, e)
	if len(r.Candidates) != 0 {
		t.Fatal(r.Candidates)
	}
}
func TestValidationAndPointers(t *testing.T) {
	for _, p := range []string{"../x", ".git/config", "a/.git/b", "/a", "a:b", "x/../b", "."} {
		if validPath(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"a", "/~", "/~3"} {
		if validPointer(p) {
			t.Fatal(p)
		}
	}
	var obj any
	must(t, decode([]byte(`{"~key/":[1,null]}`), &obj))
	v, ok := pointer(obj, "/~0key~1/1")
	if !ok || v != nil {
		t.Fatal("RFC 6901 escaping/null")
	}
	for _, p := range []string{"/~0key~1/01", "/~0key~1/-", "/missing"} {
		if _, ok := pointer(obj, p); ok {
			t.Fatal(p)
		}
	}
	if decode([]byte("1 2"), &obj) == nil {
		t.Fatal("trailing value")
	}
	if _, e := readLimited(strings.NewReader(strings.Repeat("a", limit+1))); e == nil {
		t.Fatal("unbounded input")
	}
}
