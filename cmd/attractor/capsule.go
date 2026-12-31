package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"github.com/mktbsh/attractor/internal/capsule"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	"io"
)

func capsuleCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("capsule commands: seal grant run inspect")
	}
	f := flag.NewFlagSet("capsule "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "private evidence store")
	id := f.String("id", "", "capsule/grant/receipt digest")
	source := f.String("spec", "", "capsule spec")
	op := f.String("operator", "", "operator label")
	repo := f.String("repo", ".", "trusted local Git repository")
	program := f.String("program", "", "absolute pinned program")
	runtime := f.String("runtime", "", "absolute pinned prlimit-compatible executable")
	deps := f.String("dependencies", "", "absolute dependency directory")
	allow := f.Bool("allow", false, "authorize exactly this grant or execution")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 || *dir == "" {
		return errors.New("requires store and typed flags")
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	switch args[0] {
	case "seal":
		raw, e := readSource(*source)
		if e != nil {
			return e
		}
		c, e := capsule.Parse(raw)
		if e != nil {
			return e
		}
		d, e := capsule.Seal(s, c)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"capsule": d})
	case "grant":
		g, e := capsule.GrantCapsule(s, evidence.Digest(*id), *op, *allow)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"grant": g})
	case "run":
		r, e := capsule.Run(ctx, s, harness.Git{Repo: *repo}, evidence.Digest(*id), capsule.Runtime{Program: *program, Runtime: *runtime, DependencyDir: *deps, Allow: *allow})
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"receipt": r})
	case "inspect":
		r, e := capsule.Inspect(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		return enc.Encode(r)
	default:
		return errors.New("unknown capsule command")
	}
}
