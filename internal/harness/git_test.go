package harness

import (
	"context"
	"path/filepath"
	"testing"
)

func TestExactSHA256ObjectID(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q", "--object-format=sha256")
	put(t, filepath.Join(repo, "testfile"), "x")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	sha := git(t, repo, "rev-parse", "HEAD")
	if len(sha) != 64 {
		t.Fatal("expected SHA256")
	}
	g := Git{repo}
	must(t, g.commit(context.Background(), sha))
	if e := g.commit(context.Background(), sha[:40]); e == nil {
		t.Fatal("abbreviated SHA accepted")
	}
}
func TestInterventionDetectsChangedGitlinkDespiteConfig(t *testing.T) {
	g, _, _ := fixture(t)
	dir := g.Repo
	first := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+first+",linked")
	git(t, dir, "commit", "-qm", "with gitlink")
	base := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "config", "diff.ignoreSubmodules", "all")
	git(t, dir, "update-index", "--cacheinfo", "160000,"+base+",linked")
	put(t, filepath.Join(dir, "app.json"), "{\"port\":443}")
	git(t, dir, "add", "app.json")
	git(t, dir, "commit", "-qm", "both changed")
	head := git(t, dir, "rev-parse", "HEAD")
	if g.changedOnly(context.Background(), base, head, "app.json") {
		t.Fatal("additional gitlink change hidden")
	}
}
