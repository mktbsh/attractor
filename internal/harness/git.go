package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Git runs only fixed plumbing commands in a user-selected, trusted local repository.
type Git struct{ Repo string }

func (g Git) command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "--literal-pathspecs", "-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-C", g.Repo}, args...)...)
	// Do not inherit environment-based Git repository/config overrides.
	for _, k := range []string{"PATH", "HOME", "TMPDIR", "SystemRoot"} {
		if v, ok := os.LookupEnv(k); ok {
			c.Env = append(c.Env, k+"="+v)
		}
	}
	c.Env = append(c.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_LAZY_FETCH=1")
	return c
}
func (g Git) call(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	c := g.command(ctx, args...)
	out, e := c.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = c.Start(); e != nil {
		return nil, e
	}
	b, e := readLimited(out)
	if e != nil {
		cancel()
	}
	w := c.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e != nil {
		return nil, e
	}
	return b, w
}
func (g Git) commit(ctx context.Context, sha string) error {
	if !oidRE.MatchString(sha) {
		return errors.New("need full lowercase commit SHA")
	}
	b, e := g.call(ctx, "cat-file", "-t", sha)
	if e != nil || string(b) != "commit\n" {
		return fmt.Errorf("cannot verify commit %s", sha)
	}
	resolved, e := g.call(ctx, "rev-parse", "--verify", sha+"^{commit}")
	if e != nil || strings.TrimSpace(string(resolved)) != sha {
		return errors.New("not a full commit object ID")
	}
	return nil
}
func (g Git) ancestor(ctx context.Context, a, b string) bool {
	_, e := g.call(ctx, "merge-base", "--is-ancestor", a, b)
	return e == nil
}
func (g Git) blob(ctx context.Context, sha, p string) ([]byte, string, error) {
	b, e := g.call(ctx, "ls-tree", "--full-tree", "-z", sha, "--", p)
	if e != nil {
		return nil, "", e
	}
	if len(b) == 0 {
		return nil, "missing-file", nil
	}
	hdr, _, ok := bytes.Cut(b, []byte("\t"))
	h := strings.Fields(string(hdr))
	if !ok || len(h) != 3 || !oidRE.MatchString(h[2]) {
		return nil, "", errors.New("cannot read tree")
	}
	if (h[0] != "100644" && h[0] != "100755") || h[1] != "blob" {
		return nil, "not-regular-file", nil
	}
	b, e = g.call(ctx, "cat-file", "blob", h[2])
	return b, "", e
}
func (g Git) changedOnly(ctx context.Context, a, b, p string) bool {
	v, e := g.call(ctx, "diff-tree", "--no-commit-id", "--no-renames", "--ignore-submodules=none", "--name-only", "-r", "-z", a, b)
	return e == nil && string(v) == p+"\x00"
}

// Fork prepares an isolated, detached working tree for each independently chosen strategy.
// It does not launch any agent, pay for a model, or modify the source checkout.
func (g Git) Fork(ctx context.Context, sha, dir string, ids []string) error {
	if len(ids) < 1 || len(ids) > 32 {
		return errors.New("expected 1..32 distinct strategies")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !unique(seen, id) {
			return errors.New("invalid/duplicate strategy")
		}
	}
	if e := g.commit(ctx, sha); e != nil {
		return e
	}
	root, e := filepath.Abs(dir)
	if e != nil {
		return e
	}
	if e = os.Mkdir(root, 0700); e != nil {
		return fmt.Errorf("destination must be new: %w", e)
	}
	for _, id := range ids {
		if _, e = g.call(ctx, "worktree", "add", "--detach", filepath.Join(root, id), sha); e != nil {
			return fmt.Errorf("fork %s: %w; keep earlier worktrees in %s", id, e, root)
		}
	}
	return nil
}
func writeNew(file string, b []byte) error {
	dir := filepath.Dir(file)
	f, e := os.CreateTemp(dir, ".attractor-stage-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if _, e = io.Copy(f, bytes.NewReader(b)); e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	return os.Link(n, file)
}
