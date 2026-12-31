package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/mktbsh/attractor/internal/harness"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const usage = `attractor — evaluate independent Git worldlines
  calibration seal|observe|dispatch|report (see examples/calibration)
  benchmark seal|report|import-harbor (see README)
  evidence export|verify-pack|restore (private exact-root transfer)
  experiment seal|run|verify|replay|reproduce (see README)
  capsule seal|grant|run|inspect (see README)
  role seal|open|view|draft|observation|submit|close|advance|progress|inspect (see README)
  role artifact-observe|artifact-inspect (explicit scoped artifact observation)
  role worker-grant|worker-run|worker-inspect|worker-export|worker-draft (explicit local trusted worker only)
  role worker-batch-seal|worker-batch-run|worker-batch-inspect (explicit stage-2 cohort)
  role worker-builder-grant|worker-builder-run|worker-builder-inspect|worker-builder-export|worker-builder-verify (trusted local artifact)
  memory propose|approve|resolve (see README)
  trajectory analyze | concept propose|approve|resolve|assess (see README)
  seal    -plan FILE -out DIR
  extend  -repo DIR -receipt FILE -slot NEW_INTERVENTION.json -out DIR
  brief   -plan SEALED_PLAN -strategy ID
  dispatch -repo DIR -plan SEALED_PLAN -strategy ID -adapter ABS_PATH -out NEW_DIR -allow-agent
  provider -repo DIR -plan SEALED_PLAN -strategy ID -provider codex|claude -binary ABS_PATH -out NEW_DIR -allow-provider
  fork    -repo DIR -base FULL_SHA -out NEW_DIR strategy-a strategy-b
  run     -repo DIR -plan SEALED_PLAN -bindings FILE -evidence DIR
  replay  -repo DIR -receipt FILE
  propose -repo DIR -receipt FILE -concept FILE -why TEXT

External plans require -allow-evaluator and -checker ABS_PATH (and -launcher for isolation).\nAll outputs except fork are JSON. run exit 0 means evidence recorded, NOT acceptance.
replay exit 0 means the evidence reproduced (including failures). No command merges.`

func cli(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd := args[0]
	if cmd == "calibration" {
		return calibrationCLI(args[1:], out, errOut)
	}
	if cmd == "benchmark" {
		return benchmarkCLI(args[1:], out, errOut)
	}
	if cmd == "role" {
		return roleCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "memory" {
		return memoryCLI(args[1:], out, errOut)
	}
	if cmd == "trajectory" {
		return trajectoryCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "concept" {
		return conceptCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "capsule" {
		return capsuleCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "evidence" {
		return evidencePackCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "experiment" {
		return experimentCLI(ctx, args[1:], out, errOut)
	}
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		fmt.Fprintln(out, usage)
		return nil
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errOut)
	repo := f.String("repo", ".", "trusted local Git repository")
	allowEval := f.Bool("allow-evaluator", false, "authorize executing a pinned external evaluator")
	checker := f.String("checker", "", "absolute trusted executable path")
	launcher := f.String("launcher", "", "absolute isolation launcher path")
	withEvaluator := func(ctx context.Context) context.Context {
		return harness.WithRuntime(ctx, harness.Runtime{Checker: *checker, Launcher: *launcher, Allowed: *allowEval})
	}
	g := func() harness.Git { return harness.Git{Repo: *repo} }
	switch cmd {
	case "extend":
		receipt := f.String("receipt", "", "verified prior receipt")
		slot := f.String("slot", "", "new intervention JSON")
		outDir := f.String("out", "", "plan store")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || *outDir == "" {
			return errors.New("extend needs -out, -receipt and -slot")
		}
		file, e := harness.Extend(withEvaluator(ctx), g(), *receipt, *slot, *outDir)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(map[string]string{"plan": file})
	case "seal":
		file := f.String("plan", "", "draft plan")
		dir := f.String("out", "", "plan store")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || *dir == "" || *file == "" {
			return errors.New("seal needs -plan and -out")
		}
		var p harness.Plan
		if _, e := harness.Load(*file, &p); e != nil {
			return e
		}
		frozen, e := harness.Seal(*dir, p)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(map[string]string{"plan": frozen})
	case "brief":
		file := f.String("plan", "", "sealed plan")
		id := f.String("strategy", "", "strategy")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		p, e := harness.OpenPlan(*file)
		if e != nil {
			return e
		}
		b, e := p.Brief(*id)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(b)
	case "dispatch":
		file := f.String("plan", "", "sealed plan")
		id := f.String("strategy", "", "slot")
		adapter := f.String("adapter", "", "absolute trusted executable")
		dest := f.String("out", "", "new workspace root")
		ctrl := f.String("control-commit", "", "intervention control commit")
		allow := f.Bool("allow-agent", false, "authorize one invocation")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || !*allow || *dest == "" {
			return errors.New("dispatch requires explicit -allow-agent and new -out")
		}
		p, e := harness.OpenPlan(*file)
		if e != nil {
			return e
		}
		binding, e := harness.Dispatch(withEvaluator(ctx), g(), p, *id, *adapter, *dest, *ctrl)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(binding)
	case "provider":
		file := f.String("plan", "", "sealed plan")
		id := f.String("strategy", "", "slot")
		name := f.String("provider", "", "codex or claude")
		binary := f.String("binary", "", "absolute CLI executable")
		dest := f.String("out", "", "new worktree root")
		ctrl := f.String("control-commit", "", "fixed control SHA")
		allow := f.Bool("allow-provider", false, "explicitly authorize potentially paid provider invocation")
		budget := f.Float64("budget-usd", 0, "Claude estimated USD cap (not hard bill cap)")
		turns := f.Int("max-turns", 0, "Claude max turns")
		deadline := f.Int("timeout-seconds", 60, "provider deadline")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || *dest == "" {
			return errors.New("provider requires a new -out")
		}
		p, e := harness.OpenPlan(*file)
		if e != nil {
			return e
		}
		ids, e := harness.ProviderDispatch(withEvaluator(ctx), g(), p, *id, *dest, *ctrl, harness.Provider{Name: *name, Binary: *binary, Budget: *budget, MaxTurns: *turns, TimeoutSeconds: *deadline, AllowProvider: *allow})
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(map[string]any{"worktree": *dest + "/" + *id, "status": "pending-human-commit", "bindings": ids})
	case "fork":
		base := f.String("base", "", "full base SHA")
		dest := f.String("out", "", "new worktree directory")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if *dest == "" {
			return errors.New("-out required")
		}
		return g().Fork(ctx, *base, *dest, f.Args())
	case "run":
		file := f.String("plan", "", "sealed plan")
		bind := f.String("bindings", "", "strategy/commit map")
		dir := f.String("evidence", "", "private evidence directory")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || *file == "" || *bind == "" || *dir == "" {
			return errors.New("run needs -plan, -bindings and -evidence")
		}
		p, e := harness.OpenPlan(*file)
		if e != nil {
			return e
		}
		var ids harness.Bindings
		if _, e := harness.Load(*bind, &ids); e != nil {
			return e
		}
		r, e := harness.Run(withEvaluator(ctx), g(), p, ids)
		if e != nil {
			return e
		}
		receipt, e := harness.Save(*dir, r)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(struct {
			Receipt  string `json:"receipt"`
			Findings int    `json:"attractor_candidates"`
		}{receipt, len(r.Candidates)})
	case "replay", "propose":
		receipt := f.String("receipt", "", "evidence file")
		var spec, why string
		if cmd == "propose" {
			f.StringVar(&spec, "concept", "", "proposed concept JSON")
			f.StringVar(&why, "why", "", "rationale")
		}
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 || *receipt == "" {
			return errors.New("-receipt required")
		}
		if cmd == "replay" {
			r, e := harness.Verify(withEvaluator(ctx), g(), *receipt)
			if e != nil {
				return e
			}
			return json.NewEncoder(out).Encode(r)
		}
		p, e := harness.Propose(withEvaluator(ctx), g(), *receipt, spec, why)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(p)
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if e := cli(ctx, os.Args[1:], os.Stdout, os.Stderr); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
