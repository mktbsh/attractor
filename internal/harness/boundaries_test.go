package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceSurvivesRollback(t *testing.T) {
	g, p, ids := fixture(t)
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	file, e := Save(t.TempDir(), r)
	must(t, e)
	git(t, g.Repo, "checkout", "--detach", ids["configure"])
	git(t, g.Repo, "checkout", "--detach", p.Base)
	_, e = Verify(ctx, g, file)
	must(t, e)
}
func TestArtifactBoundaries(t *testing.T) {
	g, p, ids := fixture(t)
	dir := g.Repo
	git(t, dir, "checkout", "--detach", ids["cache"])
	put(t, filepath.Join(dir, "large.json"), strings.Repeat("x", limit+1))
	must(t, os.Symlink("app.json", filepath.Join(dir, "link.json")))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "boundaries")
	sha := git(t, dir, "rev-parse", "HEAD")
	for _, tc := range []struct{ p, s, r string }{{"missing", "fail", "missing-file"}, {"link.json", "fail", "not-regular-file"}, {"large.json", "unknown", "unreadable-or-over-limit"}} {
		c := p.Checks[0]
		c.Path = tc.p
		o := evaluate(context.Background(), g, sha, c)
		if o.Status != tc.s || o.Reason != tc.r {
			t.Fatalf("%+v", o)
		}
	}
}
func TestDispatchRejectsUncommittedAndRelative(t *testing.T) {
	g, p, _ := fixture(t)
	if _, e := Dispatch(context.Background(), g, p, "cache", "echo", filepath.Join(t.TempDir(), "out"), ""); e == nil {
		t.Fatal("relative command")
	}
	adapter := filepath.Join(t.TempDir(), "worker")
	must(t, os.WriteFile(adapter, []byte("#!/bin/sh\nprintf x > uncommitted\n"), 0700))
	dir := filepath.Join(t.TempDir(), "out")
	if _, e := Dispatch(context.Background(), g, p, "cache", adapter, dir, ""); e == nil {
		t.Fatal("uncommitted result accepted")
	}
	if _, e := os.Stat(filepath.Join(dir, "cache", "uncommitted")); e != nil {
		t.Fatal("failed checkout was lost")
	}
}
