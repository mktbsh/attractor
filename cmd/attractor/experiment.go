package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	"github.com/mktbsh/attractor/internal/harness"
	"io"
	"os"
)

func experimentCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("experiment commands: seal, run, verify, replay, reproduce")
	}
	f := flag.NewFlagSet("experiment "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "private evidence store")
	repo := f.String("repo", ".", "trusted local Git repository")
	id := f.String("id", "", "contract/result digest")
	contract := f.String("contract", "", "unsealed contract JSON")
	binding := f.String("bindings", "", "trial bindings JSON")
	allow := f.Bool("allow-evaluator", false, "explicitly authorize a pinned executable evaluator")
	checker := f.String("checker", "", "absolute checker path")
	launcher := f.String("launcher", "", "absolute isolation launcher path")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 || *dir == "" {
		return errors.New("experiment requires -store and typed flags")
	}
	s := evidence.Store{Dir: *dir}
	g := harness.Git{Repo: *repo}
	runtime := harness.WithRuntime(ctx, harness.Runtime{Checker: *checker, Launcher: *launcher, Allowed: *allow})
	enc := json.NewEncoder(out)
	switch args[0] {
	case "seal":
		if *contract == "" {
			return errors.New("seal requires -contract")
		}
		raw, e := readSource(*contract)
		if e != nil {
			return e
		}
		c, e := experiment.ParseContract(raw)
		if e != nil {
			return e
		}
		cid, e := experiment.Seal(s, c)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"contract": cid})
	case "run":
		if *id == "" || *binding == "" || !*allow {
			return errors.New("run requires -id, -bindings, -allow-evaluator")
		}
		raw, e := readSource(*binding)
		if e != nil {
			return e
		}
		b, e := experiment.ParseBinding(raw)
		if e != nil {
			return e
		}
		res, e := experiment.Run(runtime, s, g, evidence.Digest(*id), b, "")
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"result": res})
	case "verify":
		if *id == "" {
			return errors.New("requires -id")
		}
		r, e := experiment.Inspect(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		return enc.Encode(r)
	case "replay":
		if *id == "" {
			return errors.New("requires -id")
		}
		r, e := experiment.Replay(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		return enc.Encode(r)
	case "reproduce":
		if *id == "" || !*allow {
			return errors.New("reproduce requires -id and -allow-evaluator")
		}
		r, e := experiment.Reproduce(runtime, s, g, evidence.Digest(*id))
		if e != nil {
			return e
		}
		summary, e := experiment.Replay(s, r)
		if e != nil {
			return e
		}
		return enc.Encode(summary)
	default:
		return fmt.Errorf("unknown experiment command %q", args[0])
	}
}
func readSource(path string) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return nil, errors.New("expected bounded regular JSON file")
	}
	f, e := harness.OpenRegularInput(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() || !os.SameFile(st, s) {
		return nil, errors.New("expected regular JSON file")
	}
	b, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil {
		return nil, e
	}
	if len(b) > 1<<20 {
		return nil, errors.New("source too large")
	}
	return b, nil
}
