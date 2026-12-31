package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/mktbsh/attractor/internal/benchmark"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
)

const benchmarkHelp = "benchmark seal -store DIR -input PLAN.json | report -store DIR -id PLAN -trials OBSERVATIONS.jsonl | import-harbor -store DIR -id PLAN -input result.json -arm ID -repeat N"

func benchmarkCLI(args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New(benchmarkHelp)
	}
	op := args[0]
	f := flag.NewFlagSet("benchmark "+op, flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "operator-owned evidence directory")
	var input, id, trials, arm string
	var rep int
	switch op {
	case "seal":
		f.StringVar(&input, "input", "", "plan JSON")
	case "report":
		f.StringVar(&id, "id", "", "sealed plan digest")
		f.StringVar(&trials, "trials", "", "trusted observation JSONL")
	case "import-harbor":
		f.StringVar(&id, "id", "", "sealed plan digest")
		f.StringVar(&input, "input", "", "single-step Harbor v1 trial result.json")
		f.StringVar(&arm, "arm", "", "planned harness ID")
		f.IntVar(&rep, "repeat", 0, "1-based planned repetition")
	default:
		return errors.New(benchmarkHelp)
	}
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New(benchmarkHelp)
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	if op == "seal" {
		b, e := readSource(input)
		if e != nil {
			return e
		}
		var p benchmark.Plan
		if e = decodeTyped(b, &p); e != nil {
			return e
		}
		if e = p.Validate(); e != nil {
			return e
		}
		raw, e := json.Marshal(p)
		if e != nil {
			return e
		}
		root, e := s.Put(evidence.Node{Schema: 1, Kind: "benchmark-plan-v1", Payload: raw})
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"plan": root, "trials": 2 * len(p.Tasks) * p.Repetitions})
	}
	n, e := s.Get(evidence.Digest(id))
	if e != nil {
		return e
	}
	if n.Kind != "benchmark-plan-v1" || len(n.Parents) != 0 {
		return errors.New("not a standalone benchmark plan")
	}
	var p benchmark.Plan
	if e = decodeTyped(n.Payload, &p); e != nil {
		return e
	}
	if e = p.Validate(); e != nil {
		return e
	}
	if op == "import-harbor" {
		b, e := readSource(input)
		if e != nil {
			return e
		}
		t, e := benchmark.ImportHarbor(p, id, arm, rep, b)
		if e != nil {
			return e
		}
		return enc.Encode(t)
	}
	rows, e := benchmarkRows(trials, 2*len(p.Tasks)*p.Repetitions)
	if e != nil {
		return e
	}
	r, e := benchmark.Compare(p, id, rows)
	if e != nil {
		return e
	}
	return enc.Encode(r)
}
func benchmarkRows(path string, maxRows int) ([]benchmark.Trial, error) {
	const maxSize = 16 << 20
	if path == "" {
		return nil, errors.New("missing -trials")
	}
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > maxSize {
		return nil, errors.New("expected bounded regular JSONL file")
	}
	f, e := harness.OpenRegularInput(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st2, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !st2.Mode().IsRegular() || !os.SameFile(st, st2) {
		return nil, errors.New("trial file changed")
	}
	lr := &io.LimitedReader{R: f, N: maxSize + 1}
	scan := bufio.NewScanner(lr)
	var rows []benchmark.Trial
	line := 0
	for scan.Scan() {
		line++
		b := bytes.TrimSpace(scan.Bytes())
		if len(b) == 0 {
			continue
		}
		if len(rows) == maxRows {
			return nil, errors.New("too many trials for sealed cohort")
		}
		var t benchmark.Trial
		if e = decodeTyped(b, &t); e != nil {
			return nil, fmt.Errorf("JSONL line %d: %w", line, e)
		}
		rows = append(rows, t)
	}
	if lr.N == 0 {
		return nil, errors.New("file grew beyond limit")
	}
	return rows, scan.Err()
}
