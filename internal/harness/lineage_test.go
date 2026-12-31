package harness

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestKnownDependenceNotCorroboration(t *testing.T) {
	g, p, ids := fixture(t)
	p.Slots = p.Slots[:2]
	delete(ids, "configure")
	ctx := context.Background()
	first := ids["cache"]
	ids["cache"] = p.Base
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	if len(r.Candidates) != 0 || r.Lines[0].Assessment != "unknown" {
		t.Fatal("unmodified base counted")
	}
	ids["cache"] = first
	git(t, g.Repo, "checkout", "--detach", first)
	put(t, filepath.Join(g.Repo, "different"), "different tree")
	git(t, g.Repo, "add", ".")
	git(t, g.Repo, "commit", "-qm", "derivative")
	ids["retry"] = git(t, g.Repo, "rev-parse", "HEAD")
	r, e = Run(ctx, g, p, ids)
	must(t, e)
	if len(r.Candidates) != 0 {
		t.Fatal("dependent distinct tree counted")
	}
}
func TestFollowupLocksControls(t *testing.T) {
	g, p, ids := fixture(t)
	treatment := p.Slots[2]
	after := ids["configure"]
	delete(ids, "configure")
	p.Slots = p.Slots[:2]
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	dir := t.TempDir()
	receipt, e := Save(dir, r)
	must(t, e)
	slot := filepath.Join(dir, "new.json")
	b, e := Encode(treatment)
	must(t, e)
	put(t, slot, string(b))
	fp, e := Extend(ctx, g, receipt, slot, dir)
	must(t, e)
	next, e := OpenPlan(fp)
	must(t, e)
	if len(next.Prior.Fixed) != 2 || next.Prior.Receipt+".json" != filepath.Base(receipt) {
		t.Fatal(next.Prior)
	}
	ids["configure"] = after
	follow, e := Run(ctx, g, next, ids)
	must(t, e)
	if follow.Comparisons[0].Outcome != "recovered" {
		t.Fatal(follow.Comparisons)
	}
	ids["cache"], ids["retry"] = ids["retry"], ids["cache"]
	if _, e = Run(ctx, g, next, ids); e == nil {
		t.Fatal("control substitution accepted")
	}
}
func TestRepoSubdirStable(t *testing.T) {
	g, p, ids := fixture(t)
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	sub := filepath.Join(g.Repo, "nested")
	must(t, os.Mkdir(sub, 0700))
	r2, e := Run(ctx, Git{sub}, p, ids)
	must(t, e)
	if !reflect.DeepEqual(r, r2) {
		t.Fatal("subdir changed observations")
	}
}

func TestExplicitNoResultPreservesCohort(t *testing.T) {
	g, p, ids := fixture(t)
	ids["retry"] = "unavailable:timeout"
	r, e := Run(context.Background(), g, p, ids)
	must(t, e)
	o := r.Lines[1].Checks[0]
	if len(r.Lines) != 3 || o.Status != "unknown" || o.Reason != "unavailable:timeout" || len(r.Candidates) != 0 {
		t.Fatal(r)
	}
	dir := t.TempDir()
	f, e := Save(dir, r)
	must(t, e)
	_, e = Verify(context.Background(), g, f)
	must(t, e)
}
