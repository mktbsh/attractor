package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkScript(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "judge")
	must(t, os.WriteFile(p, []byte("#!/bin/sh\n"+s+"\n"), 0700))
	return p
}
func contractFor(t *testing.T, p string) *External {
	t.Helper()
	b, e := os.ReadFile(p)
	must(t, e)
	return &External{Checker: digest(b), Mode: "trusted-local", Environment: "fixture-v1", TimeoutSeconds: 3}
}
func TestExternalLifecycle(t *testing.T) {
	g, p, ids := fixture(t)
	path := checkScript(t, `test ! -e "$1/.git" || exit 1
if grep -q '443' "$1/app.json";then printf '{"value":443,"signal":"measured","facts":[{"id":"port","value":"443"}]}';else printf '{"value":8080,"signal":"contract","facts":[{"id":"port","value":"8080"}]}';fi`)
	p.External = contractFor(t, path)
	ctx := WithRuntime(context.Background(), Runtime{Checker: path, Allowed: true})
	if _, e := Run(context.Background(), g, p, ids); e == nil {
		t.Fatal("unapproved execution")
	}
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	if r.Evaluator != executableEvaluator || len(r.Candidates) != 1 || len(r.Candidates[0].ConstraintEvidence) != 1 || r.Candidates[0].ConstraintEvidence[0].Value != "8080" || r.Comparisons[0].Outcome != "recovered" || r.Lines[0].Checks[0].ValueSHA256 == "" {
		t.Fatal(r)
	}
	file, e := Save(t.TempDir(), r)
	must(t, e)
	_, e = Verify(ctx, g, file)
	must(t, e)
	if _, e = Verify(context.Background(), g, file); e == nil {
		t.Fatal("unauthorized replay")
	}
	must(t, os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0700))
	if _, e = Run(ctx, g, p, ids); e == nil {
		t.Fatal("mutated executable accepted")
	}
}
func TestExternalUnknownAndSnapshot(t *testing.T) {
	g, p, ids := fixture(t)
	for _, tc := range []struct{ script, reason string }{{"exit 1", "evaluator-exit"}, {"printf nonsense", "evaluator-protocol"}, {"printf '{\"value\":1,\"signal\":\"test\",\"facts\":[{\"id\":\"a\",\"value\":\"1\"},{\"id\":\"a\",\"value\":\"2\"}]}'", "evaluator-protocol"}, {"head -c 1048577 /dev/zero", "evaluator-output-limit"}, {"sleep 4", "evaluator-timeout"}} {
		t.Run(tc.reason, func(t *testing.T) {
			path := checkScript(t, tc.script)
			x := contractFor(t, path)
			x.TimeoutSeconds = 1
			ctx := WithRuntime(context.Background(), Runtime{Checker: path, Allowed: true})
			pin, e := getRuntime(ctx, x)
			must(t, e)
			o := runExecutable(ctx, g, ids["cache"], p.Checks[0], *x, pin)
			if o.Status != "unknown" || o.Reason != tc.reason {
				t.Fatalf("%+v", o)
			}
		})
	}
	git(t, g.Repo, "checkout", "--detach", ids["cache"])
	must(t, os.Symlink("app.json", filepath.Join(g.Repo, "link")))
	git(t, g.Repo, "add", "link")
	git(t, g.Repo, "commit", "-qm", "link")
	path := checkScript(t, "exit 99")
	x := contractFor(t, path)
	ctx := WithRuntime(context.Background(), Runtime{Checker: path, Allowed: true})
	pin, e := getRuntime(ctx, x)
	must(t, e)
	o := runExecutable(ctx, g, git(t, g.Repo, "rev-parse", "HEAD"), p.Checks[0], *x, pin)
	if o.Reason != "snapshot-error" {
		t.Fatal(o)
	}
}
func TestIsolationLauncherNoImplicitFallback(t *testing.T) {
	g, p, ids := fixture(t)
	path := checkScript(t, `printf '{"value":443,"signal":"pass"}'`)
	launcher := checkScript(t, "exit 42")
	b, e := os.ReadFile(launcher)
	must(t, e)
	x := contractFor(t, path)
	x.Mode = "external-isolation"
	x.Launcher = digest(b)
	ctx := WithRuntime(context.Background(), Runtime{Checker: path, Allowed: true})
	if _, e = getRuntime(ctx, x); e == nil {
		t.Fatal("missing launcher")
	}
	ctx = WithRuntime(context.Background(), Runtime{Checker: path, Launcher: launcher, Allowed: true})
	pin, e := getRuntime(ctx, x)
	must(t, e)
	o := runExecutable(ctx, g, ids["cache"], p.Checks[0], *x, pin)
	if o.Reason != "evaluator-exit" {
		t.Fatal("fallback or bad status", o)
	}
}
func TestProvidersRequireAuthorizationAndLeaveReview(t *testing.T) {
	g, p, _ := fixture(t)
	for _, name := range []string{"codex", "claude"} {
		bin := checkScript(t, `printf '%s\n' "$@" > args.txt
cat > input.txt
printf edited > result.txt`)
		provider := Provider{Name: name, Binary: bin, TimeoutSeconds: 10}
		if name == "claude" {
			provider.Budget = 0.01
			provider.MaxTurns = 2
		}
		out := filepath.Join(t.TempDir(), "worldline")
		if _, e := ProviderDispatch(context.Background(), g, p, "cache", out, "", provider); e == nil {
			t.Fatal("provider ran without approval")
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("workspace created before approval")
		}
		provider.AllowProvider = true
		ids, e := ProviderDispatch(context.Background(), g, p, "cache", out, "", provider)
		must(t, e)
		if ids["cache"] != "unavailable:no-commit" {
			t.Fatal(ids)
		}
		dir := filepath.Join(out, "cache")
		b, e := os.ReadFile(filepath.Join(dir, "args.txt"))
		must(t, e)
		args := string(b)
		if name == "codex" && (!strings.Contains(args, "workspace-write") || !strings.Contains(args, "never")) {
			t.Fatal(args)
		}
		if name == "claude" && (!strings.Contains(args, "--max-budget-usd") || !strings.Contains(args, "dontAsk") || !strings.Contains(args, "--restricted") || !strings.Contains(args, "mcp__*")) {
			t.Fatal(args)
		}
		if git(t, dir, "rev-parse", "HEAD") != p.Base {
			t.Fatal("unexpected commit")
		}
		b, e = os.ReadFile(filepath.Join(dir, "input.txt"))
		must(t, e)
		if !strings.Contains(string(b), "cache") || strings.Contains(string(b), "Commit your result") || !strings.Contains(string(b), "Leave the diff uncommitted") {
			t.Fatal("missing plan")
		}
	}
}
