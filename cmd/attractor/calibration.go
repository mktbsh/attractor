package main

import (
	"encoding/json"
	"errors"
	"flag"
	"github.com/mktbsh/attractor/internal/benchmark"
	"github.com/mktbsh/attractor/internal/calibration"
	"github.com/mktbsh/attractor/internal/evidence"
	"io"
)

const calibrationHelp = "calibration seal -store DIR -input CONTRACT | observe -store DIR -contract ID -role positive|negative -binding JSON -trace GO-TEST-JSON | dispatch -store DIR -contract ID -positive LOG -negative LOG | report -store DIR -contract ID [-ticket ID] -trials JSONL (exactly one-task benchmark v1)"

func calPut(s evidence.Store, kind string, parents []evidence.Digest, value any) (evidence.Digest, error) {
	data, e := json.Marshal(value)
	if e != nil {
		return "", e
	}
	return s.Put(evidence.Node{Schema: 1, Kind: kind, Parents: parents, Payload: data})
}
func calRead(path string, to any) error {
	b, e := readSource(path)
	if e != nil {
		return e
	}
	return decodeTyped(b, to)
}
func calPlan(s evidence.Store, c calibration.Contract) (benchmark.Plan, error) {
	var p benchmark.Plan
	if e := c.Validate(); e != nil {
		return p, e
	}
	n, e := s.Get(evidence.Digest(c.Plan))
	if e != nil {
		return p, e
	}
	if n.Kind != "benchmark-plan-v1" || len(n.Parents) != 0 {
		return p, errors.New("expected a standalone benchmark v1 plan")
	}
	if e = decodeTyped(n.Payload, &p); e != nil {
		return p, e
	}
	if e = p.Validate(); e != nil {
		return p, e
	}
	// Each v1 task already carries its own grader and source-input digest.
	if len(p.Tasks) != 1 || p.Tasks[0].ID != c.Task || p.Tasks[0].Grader != c.Checker || p.Environment != c.CalibrationEnvironment || p.Tasks[0].Input != c.Negative {
		return p, errors.New("expected one task, exact environment, grader and unimplemented task input")
	}
	return p, nil
}
func calContract(s evidence.Store, id string) (calibration.Contract, benchmark.Plan, error) {
	var c calibration.Contract
	var p benchmark.Plan
	n, e := s.Get(evidence.Digest(id))
	if e != nil {
		return c, p, e
	}
	if n.Kind != "go-calibration-contract-v1" || len(n.Parents) != 1 {
		return c, p, errors.New("expected calibration contract")
	}
	if e = decodeTyped(n.Payload, &c); e != nil {
		return c, p, e
	}
	if string(n.Parents[0]) != c.Plan {
		return c, p, errors.New("wrong benchmark parent")
	}
	p, e = calPlan(s, c)
	return c, p, e
}

type calObservation struct {
	Binding calibration.Binding `json:"binding"`
	Role    string              `json:"role"`
	Trace   string              `json:"go_test_json"`
}

// Only bounded control transcripts are archived. No user or agent prompts.
func calObserve(s evidence.Store, id, role, observation string, c calibration.Contract) (calibration.Control, error) {
	var v calibration.Control
	n, e := s.Get(evidence.Digest(observation))
	if e != nil {
		return v, e
	}
	if n.Kind != "go-calibration-observation-v1" || len(n.Parents) != 1 || string(n.Parents[0]) != id {
		return v, errors.New("control observation has wrong parent")
	}
	var o calObservation
	if e = decodeTyped(n.Payload, &o); e != nil {
		return v, e
	}
	if o.Role != role || len(o.Trace) > 256<<10 {
		return v, errors.New("wrong role or oversized control trace")
	}
	return calibration.Assess(c, id, o.Binding, role, []byte(o.Trace))
}
func calDispatch(s evidence.Store, id, pos, neg string, c calibration.Contract) (bool, []calibration.Control, error) {
	p, e := calObserve(s, id, "positive", pos, c)
	if e != nil {
		return false, nil, e
	}
	n, e := calObserve(s, id, "negative", neg, c)
	if e != nil {
		return false, nil, e
	}
	return p.Verified && n.Verified && p.Trace != n.Trace, []calibration.Control{p, n}, nil
}

type calTicket struct {
	Positive string `json:"positive"`
	Negative string `json:"negative"`
}

func calReady(s evidence.Store, id, ticket string, c calibration.Contract) error {
	n, e := s.Get(evidence.Digest(ticket))
	if e != nil {
		return e
	}
	if n.Kind != "go-calibration-dispatch-v1" || len(n.Parents) != 3 || n.Parents[0] != evidence.Digest(id) {
		return errors.New("expected dispatch ticket bound to this contract")
	}
	var v calTicket
	if e = decodeTyped(n.Payload, &v); e != nil {
		return e
	}
	if string(n.Parents[1]) != v.Positive || string(n.Parents[2]) != v.Negative {
		return errors.New("wrong dispatch ticket parents")
	}
	yes, _, e := calDispatch(s, id, v.Positive, v.Negative, c)
	if e != nil {
		return e
	}
	if !yes {
		return errors.New("invalid dispatch controls")
	}
	return nil
}
func calibrationCLI(args []string, out, errOut io.Writer) error {
	if len(args) < 1 {
		return errors.New(calibrationHelp)
	}
	op := args[0]
	f := flag.NewFlagSet("calibration "+op, flag.ContinueOnError)
	f.SetOutput(errOut)
	store := f.String("store", "", "operator-owned store")
	var id, input, role, binding, trace, pos, neg, ticket, rows string
	if op != "seal" {
		f.StringVar(&id, "contract", "", "sealed contract digest")
	}
	switch op {
	case "seal":
		f.StringVar(&input, "input", "", "contract JSON")
	case "observe":
		f.StringVar(&role, "role", "", "positive or negative")
		f.StringVar(&binding, "binding", "", "operator binding JSON")
		f.StringVar(&trace, "trace", "", "redacted controller-owned go test -json trace")
	case "dispatch":
		f.StringVar(&pos, "positive", "", "positive observation digest")
		f.StringVar(&neg, "negative", "", "negative observation digest")
	case "report":
		f.StringVar(&ticket, "ticket", "", "dispatch ticket retained before trial dispatch")
		f.StringVar(&rows, "trials", "", "native signed-off operator rows; per-row ticket required")
	default:
		return errors.New(calibrationHelp)
	}
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *store == "" || f.NArg() != 0 {
		return errors.New(calibrationHelp)
	}
	s := evidence.Store{Dir: *store}
	enc := json.NewEncoder(out)
	if op == "seal" {
		var c calibration.Contract
		if e := calRead(input, &c); e != nil {
			return e
		}
		if _, e := calPlan(s, c); e != nil {
			return e
		}
		digest, e := calPut(s, "go-calibration-contract-v1", []evidence.Digest{evidence.Digest(c.Plan)}, c)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"contract": digest})
	}
	c, p, e := calContract(s, id)
	if e != nil {
		return e
	}
	switch op {
	case "observe":
		var b calibration.Binding
		if e = calRead(binding, &b); e != nil {
			return e
		}
		data, e := readSource(trace)
		if e != nil {
			return e
		}
		if len(data) > 256<<10 {
			return errors.New("control trace too large")
		}
		v, e := calibration.Assess(c, id, b, role, data)
		if e != nil {
			return e
		}
		o, e := calPut(s, "go-calibration-observation-v1", []evidence.Digest{evidence.Digest(id)}, calObservation{b, role, string(data)})
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"observation": o, "control": v})
	case "dispatch":
		ok, controls, e := calDispatch(s, id, pos, neg, c)
		if e != nil {
			return e
		}
		var result *evidence.Digest
		if ok {
			t, e := calPut(s, "go-calibration-dispatch-v1", []evidence.Digest{evidence.Digest(id), evidence.Digest(pos), evidence.Digest(neg)}, calTicket{pos, neg})
			if e != nil {
				return e
			}
			result = &t
		}
		return enc.Encode(map[string]any{"ready": ok, "ticket": result, "controls": controls})
	default:
		if ticket != "" {
			if e = calReady(s, id, ticket, c); e != nil {
				return e
			}
		}
		v, e := benchmarkRows(rows, 2*p.Repetitions)
		if e != nil {
			return e
		}
		// Validate original identities, placements and dimensions first; never turn
		// a malformed submission into a legitimate unknown record by rewriting it.
		if _, e = benchmark.Compare(p, c.Plan, v); e != nil {
			return e
		}
		for i := range v {
			if ticket == "" || v[i].Dispatch != ticket {
				v[i].Outcome = "unverified"
				v[i].Gap = "missing-calibration-ticket"
			}
		}
		r, e := benchmark.Compare(p, c.Plan, v)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"calibration_contract": id, "dispatch_ticket": ticket, "report": r})
	}
}
