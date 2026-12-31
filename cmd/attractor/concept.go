package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/mktbsh/attractor/internal/concept"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
	"io"
	"reflect"
	"strings"
)

func decodeTyped(b []byte, v any) error {
	if e := evidence.ValidateJSON(b); e != nil {
		return e
	}
	if e := strictShape(b, reflect.TypeOf(v).Elem()); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func strictShape(b []byte, t reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return errors.New("null typed input")
	}
	switch t.Kind() {
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if e := json.Unmarshal(b, &obj); e != nil {
			return e
		}
		seen := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			key := tag[0]
			seen[key] = true
			raw, ok := obj[key]
			if !ok {
				if len(tag) > 1 && tag[1] == "omitempty" {
					continue
				}
				return fmt.Errorf("missing field %s", key)
			}
			if e := strictShape(raw, f.Type); e != nil {
				return e
			}
		}
		for k := range obj {
			if !seen[k] {
				return fmt.Errorf("unknown field %s", k)
			}
		}
	case reflect.Slice:
		var a []json.RawMessage
		if e := json.Unmarshal(b, &a); e != nil {
			return e
		}
		for _, x := range a {
			if e := strictShape(x, t.Elem()); e != nil {
				return e
			}
		}
	}
	return nil
}
func conceptCLI(_ context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("concept commands: propose, approve, resolve, assess")
	}
	f := flag.NewFlagSet("concept "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "evidence store")
	id := f.String("id", "", "proposal/approval digest")
	input := f.String("input", "", "proposal JSON")
	operator := f.String("operator", "", "human operator label")
	allow := f.Bool("allow", false, "explicit approval")
	result := f.String("result", "", "verified experiment result")
	world := f.String("world", "", "trial world")
	arm := f.String("arm", "", "trial arm")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("store required")
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	switch args[0] {
	case "propose":
		raw, e := readSource(*input)
		if e != nil {
			return e
		}
		var proposal concept.Proposal
		if e = decodeTyped(raw, &proposal); e != nil {
			return e
		}
		summ, e := experiment.Replay(s, proposal.Evidence)
		if e != nil {
			return e
		}
		if proposal.Concept.Scope != "contract:"+string(summ.Contract) {
			return errors.New("concept scope must bind exact experiment contract")
		}
		d, e := concept.Propose(s, proposal)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"proposal": d})
	case "approve":
		d, e := concept.Approve(s, evidence.Digest(*id), *operator, *allow)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]evidence.Digest{"approval": d})
	case "resolve":
		c, e := concept.Resolve(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		return enc.Encode(c)
	case "assess":
		c, e := concept.Resolve(s, evidence.Digest(*id))
		if e != nil {
			return e
		}
		summ, e := experiment.Replay(s, evidence.Digest(*result))
		if e != nil {
			return e
		}
		facts := []concept.Fact{}
		factValues := map[string]string{}
		ambiguous := map[string]bool{}
		appendFact := func(id, value string) {
			if old, ok := factValues[id]; ok && old != value {
				ambiguous[id] = true
			}
			factValues[id] = value
		}
		found := false
		for _, t := range summ.Trials {
			if t.Trial.World == *world && string(t.Trial.Arm) == *arm {
				found = true
				for _, o := range t.Checks {
					if o.Status == "unknown" {
						continue
					}
					appendFact("check-"+o.Check, string(o.Status))
					for _, f := range o.Facts {
						if strings.HasPrefix(f.ID, "check-") {
							return errors.New("checker fact collides with reserved outcome namespace")
						}
						appendFact(f.ID, f.Value)
					}
				}
			}
		}
		if !found {
			return errors.New("trial not in verified result")
		}
		relevant, e := concept.ReferencedFacts(c)
		if e != nil {
			return e
		}
		for id, value := range factValues {
			if !ambiguous[id] && relevant[id] {
				facts = append(facts, concept.Fact{ID: id, Value: value})
			}
		}
		assessment, e := concept.Assess(c, "contract:"+string(summ.Contract), facts)
		if e != nil {
			return e
		}
		return enc.Encode(struct {
			Approval   string             `json:"approval"`
			Result     string             `json:"result"`
			World      string             `json:"world"`
			Arm        string             `json:"arm"`
			Assessment concept.Assessment `json:"assessment"`
		}{*id, *result, *world, *arm, assessment})
	default:
		return errors.New("unknown concept command")
	}
}
