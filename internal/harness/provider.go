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
	"strconv"
	"strings"
	"time"
)

type Provider struct {
	Name           string
	Binary         string
	Budget         float64 // Claude's estimated USD cap, NOT exact billed cost.
	MaxTurns       int
	TimeoutSeconds int
	AllowProvider  bool
}

func (p Provider) Validate() error {
	if !p.AllowProvider {
		return errors.New("explicit -allow-provider required: model use may incur charges")
	}
	if !filepath.IsAbs(p.Binary) {
		return errors.New("provider binary must be absolute")
	}
	s, e := os.Stat(p.Binary)
	if e != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0111 == 0 {
		return errors.New("provider binary is not executable")
	}
	if p.TimeoutSeconds < 1 || p.TimeoutSeconds > 120 {
		return errors.New("provider deadline must be 1..120 seconds")
	}
	switch p.Name {
	case "codex":
		if p.Budget != 0 || p.MaxTurns != 0 {
			return errors.New("Codex CLI does not expose a hard spend or turn cap here; use provider-side budget and timeout")
		}
	case "claude":
		if !(p.Budget > 0 && p.Budget <= 100) || p.MaxTurns < 1 || p.MaxTurns > 50 {
			return errors.New("Claude requires estimated budget 0<USD<=100 and max-turns 1..50")
		}
	default:
		return errors.New("unsupported provider")
	}
	return nil
}
func (p Provider) args() []string {
	if p.Name == "codex" {
		return []string{"-a", "never", "exec", "--sandbox", "workspace-write", "--ephemeral", "--ignore-user-config", "--json", "-"}
	}
	return []string{"-p", "--restricted", "--disallowedTools", "mcp__*", "--output-format", "json", "--permission-mode", "dontAsk", "--allowedTools", "Read,Edit,Write,Glob,Grep", "--tools", "Read,Edit,Write,Glob,Grep", "--max-turns", strconv.Itoa(p.MaxTurns), "--max-budget-usd", strconv.FormatFloat(p.Budget, 'f', -1, 64), "--strict-mcp-config", "--mcp-config", "{}"}
}
func ProviderDispatch(ctx context.Context, g Git, p Plan, id, out, control string, provider Provider) (Bindings, error) {
	if e := provider.Validate(); e != nil {
		return nil, e
	}
	if e := verifyPrior(ctx, g, p); e != nil {
		return nil, e
	}
	base, e := dispatchBase(ctx, g, p, id, control)
	if e != nil {
		return nil, e
	}
	// Built-in provider clients use a worktree for edits but external isolation remains essential.
	brief, e := p.brief(id, "Only edit assigned checkout. Leave the diff uncommitted for operator review. Do not alter the evaluator, commit, push, promote or deploy.")
	if e != nil {
		return nil, e
	}
	payload, e := Encode(brief)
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
	prompt := append([]byte("Implement the following sealed experiment brief. Do not contact others or spend using additional services.\n"), payload...)
	run, cancel := context.WithTimeout(ctx, time.Duration(provider.TimeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(run, provider.Binary, provider.args()...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(prompt)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	configureProcess(cmd)
	cmd.WaitDelay = time.Second
	// Allow only client auth/config locations already set by the operator; no generic inherited credentials.
	keys := []string{"PATH", "HOME", "TMPDIR"}
	if provider.Name == "codex" {
		keys = append(keys, "CODEX_HOME", "OPENAI_API_KEY")
	} else {
		keys = append(keys, "CLAUDE_CONFIG_DIR", "ANTHROPIC_API_KEY")
	}
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	if e = cmd.Run(); e != nil {
		return nil, fmt.Errorf("provider exited without accepted result; checkout preserved: %w", e)
	}
	work := Git{Repo: dir}
	head, e := work.call(ctx, "rev-parse", "HEAD")
	if e != nil || strings.TrimSpace(string(head)) != base {
		return nil, errors.New("provider changed HEAD; manual review required")
	}
	// Automatically commit nothing. Result can include credentials or ignored files; review first.
	return Bindings{id: "unavailable:no-commit"}, nil
}
