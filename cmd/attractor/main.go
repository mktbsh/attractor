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
	"time"
)

const usage = `attractor — evaluate independent Git worldlines
  seal    -plan FILE -out DIR
  extend  -repo DIR -receipt FILE -slot NEW_INTERVENTION.json -out DIR
  brief   -plan SEALED_PLAN -strategy ID
  dispatch -repo DIR -plan SEALED_PLAN -strategy ID -adapter ABS_PATH -out NEW_DIR -allow-agent
  fork    -repo DIR -base FULL_SHA -out NEW_DIR strategy-a strategy-b
  run     -repo DIR -plan SEALED_PLAN -bindings FILE -evidence DIR
  replay  -repo DIR -receipt FILE
  propose -repo DIR -receipt FILE -concept FILE -why TEXT

All outputs except fork are JSON. run exit 0 means evidence recorded, NOT acceptance.
replay exit 0 means the evidence reproduced (including failures). No command merges.`

func cli(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd := args[0]
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		fmt.Fprintln(out, usage)
		return nil
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errOut)
	repo := f.String("repo", ".", "trusted local Git repository")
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
		file, e := harness.Extend(ctx, g(), *receipt, *slot, *outDir)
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
		binding, e := harness.Dispatch(ctx, g(), p, *id, *adapter, *dest, *ctrl)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(binding)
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
		r, e := harness.Run(ctx, g(), p, ids)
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
			r, e := harness.Verify(ctx, g(), *receipt)
			if e != nil {
				return e
			}
			return json.NewEncoder(out).Encode(r)
		}
		p, e := harness.Propose(ctx, g(), *receipt, spec, why)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(p)
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if e := cli(ctx, os.Args[1:], os.Stdout, os.Stderr); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
