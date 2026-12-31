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

// Dispatch invokes a single operator-authorized, locally trusted adapter executable.
// Worktrees isolate edits, not processes. Use an external sandbox for untrusted agents.
func Dispatch(ctx context.Context, g Git, p Plan, id, adapter, out, control string) (Bindings, error) {
	if !filepath.IsAbs(adapter) {
		return nil, errors.New("adapter must be an absolute executable path")
	}
	info, e := os.Stat(adapter)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return nil, errors.New("adapter not executable")
	}
	if e := verifyPrior(ctx, g, p); e != nil {
		return nil, e
	}
	brief, e := p.Brief(id)
	if e != nil {
		return nil, e
	}
	base, e := dispatchBase(ctx, g, p, id, control)
	if e != nil {
		return nil, e
	}
	if e = g.Fork(ctx, base, out, []string{id}); e != nil {
		return nil, e
	}
	dir, e := filepath.Abs(filepath.Join(out, id))
	if e != nil {
		return nil, e
	}
	b, e := Encode(brief)
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, adapter)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(b)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "ATTRACTOR_PROTOCOL=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	configureProcess(cmd)
	cmd.WaitDelay = time.Second
	if e = cmd.Run(); e != nil {
		return nil, fmt.Errorf("adapter failed, checkout preserved: %w", e)
	}
	work := Git{Repo: dir}
	head, e := work.call(ctx, "rev-parse", "HEAD")
	sha := strings.TrimSpace(string(head))
	if e != nil || !oidRE.MatchString(sha) || sha == base || !work.ancestor(ctx, base, sha) {
		return nil, errors.New("adapter must create a descendant commit")
	}
	dirty, e := work.call(ctx, "status", "--porcelain=v1", "--untracked-files=normal")
	if e != nil || len(dirty) != 0 {
		return nil, errors.New("adapter left dirty or unreadable worktree; not accepted")
	}
	return Bindings{id: sha}, nil
}
func dispatchBase(ctx context.Context, g Git, p Plan, id, control string) (string, error) {
	if _, e := p.Brief(id); e != nil {
		return "", e
	}
	var e error
	if p.Prior != nil {
		if id != p.Slots[len(p.Slots)-1].Strategy {
			return "", errors.New("follow-up dispatch only permits its new intervention slot")
		}
		fixed := p.Prior.Fixed[p.Slots[len(p.Slots)-1].Intervention.Control]
		if control != fixed {
			return "", errors.New("control-commit must match sealed prior binding")
		}
	}
	base := p.Base
	for _, s := range p.Slots {
		if s.Strategy != id {
			continue
		}
		if s.Intervention == nil && control != "" {
			return "", errors.New("control only allowed for intervention")
		}
		if s.Intervention != nil {
			if e = g.commit(ctx, control); e != nil || !g.ancestor(ctx, p.Base, control) {
				return "", errors.New("intervention requires a valid -control-commit")
			}
			base = control
		}
	}
	return base, nil
}
