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
	"github.com/mktbsh/attractor/internal/trajectory"
	"io"
	"reflect"
)

type trajectoryPoint struct {
	Checkpoint string          `json:"checkpoint"`
	Result     evidence.Digest `json:"result"`
	World      string          `json:"world"`
	Arm        string          `json:"arm"`
	Commit     string          `json:"commit"`
}
type trajectoryTrack struct {
	ID     string            `json:"id"`
	Points []trajectoryPoint `json:"points"`
}
type trajectorySpec struct {
	Fact   string            `json:"fact"`
	Base   string            `json:"base"`
	Tracks []trajectoryTrack `json:"tracks"`
}
type trajectoryRecord struct {
	Spec         trajectorySpec    `json:"spec"`
	Observations trajectory.Input  `json:"observations"`
	Analysis     trajectory.Result `json:"analysis"`
}

func trajectoryCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("trajectory commands: analyze, inspect")
	}
	f := flag.NewFlagSet("trajectory "+args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "evidence store")
	input := f.String("input", "", "trajectory specification JSON")
	repo := f.String("repo", ".", "trusted Git repo")
	id := f.String("id", "", "record digest")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("store required")
	}
	s := evidence.Store{Dir: *dir}
	enc := json.NewEncoder(out)
	switch args[0] {
	case "analyze":
		b, e := readSource(*input)
		if e != nil {
			return e
		}
		var spec trajectorySpec
		if e = decodeTyped(b, &spec); e != nil {
			return e
		}
		input, parents, e := collectTrajectory(ctx, s, harness.Git{Repo: *repo}, spec, true)
		if e != nil {
			return e
		}
		analysis, e := trajectory.Analyze(input)
		if e != nil {
			return e
		}
		p, e := json.Marshal(trajectoryRecord{spec, input, analysis})
		if e != nil {
			return e
		}
		root, e := s.Put(evidence.Node{Schema: 1, Kind: "trajectory", Parents: parents, Payload: p})
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"trajectory": root, "analysis": analysis})
	case "inspect":
		n, e := s.Get(evidence.Digest(*id))
		if e != nil {
			return e
		}
		if n.Kind != "trajectory" {
			return errors.New("not trajectory evidence")
		}
		if _, e = s.Verify(evidence.Digest(*id)); e != nil {
			return e
		}
		var record trajectoryRecord
		if e = decodeTyped(n.Payload, &record); e != nil {
			return e
		}
		input, parents, e := collectTrajectory(ctx, s, harness.Git{}, record.Spec, false)
		if e != nil {
			return e
		}
		a, e := trajectory.Analyze(input)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(a, record.Analysis) || !reflect.DeepEqual(input, record.Observations) || !reflect.DeepEqual(parents, n.Parents) {
			return errors.New("inconsistent saved trajectory")
		}
		return enc.Encode(a)
	default:
		return errors.New("unknown trajectory command")
	}
}
func collectTrajectory(ctx context.Context, s evidence.Store, g harness.Git, spec trajectorySpec, checkGit bool) (trajectory.Input, []evidence.Digest, error) {
	in := trajectory.Input{Fact: spec.Fact}
	parents := []evidence.Digest{}
	seen := map[evidence.Digest]bool{}
	cache := map[evidence.Digest]experiment.Summary{}
	if len(spec.Tracks) < 2 || len(spec.Tracks) > 16 {
		return in, nil, errors.New("require 2..16 tracks")
	}
	if checkGit {
		if e := harness.ResolveGitCommit(ctx, g, spec.Base); e != nil {
			return in, nil, e
		}
	}
	var commonContract evidence.Digest
	var roster map[string]string
	var commonGrid []string
	seenCommit := map[string]string{}
	seenWorld := map[string]string{}
	seenHist := map[string]string{}
	for ti, t := range spec.Tracks {
		if len(t.Points) < 2 || len(t.Points) > 32 {
			return in, nil, errors.New("require 2..32 ordered points")
		}
		track := trajectory.Track{ID: t.ID}
		previous := spec.Base
		world := ""
		seenArms := map[evidence.Digest]map[string]bool{}
		grid := []string{}
		seenLabels := map[string]bool{}
		for pi, p := range t.Points {
			if p.Checkpoint == "" || len(p.Checkpoint) > 128 || seenLabels[p.Checkpoint] {
				return in, nil, errors.New("invalid repeated checkpoint label")
			}
			seenLabels[p.Checkpoint] = true
			grid = append(grid, p.Checkpoint)
			if p.Commit != "" {
				if prior, exists := seenCommit[p.Commit]; exists && prior != t.ID {
					return in, nil, errors.New("tracks reuse a commit")
				}
				seenCommit[p.Commit] = t.ID
			}
			observed := trajectory.Point{Commit: p.Commit, Status: "unknown"}
			if p.Commit != "" && checkGit {
				if p.Commit == previous || harness.ResolveGitCommit(ctx, g, p.Commit) != nil || !harness.Descendant(ctx, g, previous, p.Commit) {
					return in, nil, errors.New("trajectory does not follow strict Git ancestry")
				}
				h, e := harness.GitHistory(ctx, g, previous, p.Commit)
				if e != nil {
					return in, nil, e
				}
				for _, sha := range h {
					if before, ok := seenHist[sha]; ok && before != t.ID {
						return in, nil, errors.New("post-base track histories overlap")
					}
					seenHist[sha] = t.ID
				}
				previous = p.Commit
			}
			if p.Result != "" {
				arms := seenArms[p.Result]
				if arms == nil {
					arms = map[string]bool{}
					seenArms[p.Result] = arms
				}
				if arms[p.Arm] || (p.Arm == "treatment" && arms["revert"]) {
					return in, nil, errors.New("checkpoint contradicts saved arm order")
				}
				arms[p.Arm] = true
				if t.ID != p.World {
					return in, nil, errors.New("track ID must equal assigned experiment world")
				}
				if pi == 0 && p.Arm != "baseline" {
					return in, nil, errors.New("first measured baseline slot must use frozen baseline arm")
				}
				if pi > 0 && p.Arm == "baseline" {
					return in, nil, errors.New("baseline arm may only occupy first slot")
				}
				if world != "" && world != p.World {
					return in, nil, errors.New("checkpoint crosses assigned world")
				}
				if prior, exists := seenWorld[p.World]; exists && prior != t.ID {
					return in, nil, errors.New("multiple tracks use same assigned world")
				}
				world = p.World
				seenWorld[p.World] = t.ID
				if p.Commit == "" || p.World == "" || p.Arm == "" {
					return in, nil, errors.New("evidence checkpoint needs exact assignment")
				}
				summ, ok := cache[p.Result]
				if !ok {
					var e error
					summ, e = experiment.Replay(s, p.Result)
					if e != nil {
						return in, nil, e
					}
					cache[p.Result] = summ
				}
				var contract experiment.Contract
				n, e := s.Get(summ.Contract)
				if e != nil {
					return in, nil, e
				}
				if n.Kind != "contract" || decodeTyped(n.Payload, &contract) != nil || contract.Base != spec.Base {
					return in, nil, errors.New("trajectory base differs from experiment contract")
				}
				if commonContract == "" {
					commonContract = summ.Contract
					roster = map[string]string{}
					for _, world := range contract.Worlds {
						roster[world.ID] = world.Baseline
					}
				} else if commonContract != summ.Contract {
					return in, nil, errors.New("cannot compare outcomes from different contracts")
				}
				found := false
				for _, trial := range summ.Trials {
					if trial.Trial.World == p.World && string(trial.Trial.Arm) == p.Arm && trial.Trial.Commit == p.Commit {
						for _, check := range trial.Checks {
							if check.Check == spec.Fact {
								if checkGit && check.Proof.Tree != "" {
									tree, e := harness.GitTree(ctx, g, p.Commit)
									if e != nil || tree != check.Proof.Tree {
										return in, nil, errors.New("saved observation tree differs from Git object")
									}
								}
								observed.Status = trajectory.Status(check.Status)
								observed.Evidence = string(p.Result)
								found = true
							}
						}
					}
				}
				if !found {
					return in, nil, fmt.Errorf("checkpoint does not match verified result %s", p.Result)
				}
				if !seen[p.Result] {
					seen[p.Result] = true
					parents = append(parents, p.Result)
				}
			} else if p.World != "" || p.Arm != "" {
				return in, nil, errors.New("missing checkpoint must not claim result assignment")
			}
			track.Points = append(track.Points, observed)
		}
		if ti == 0 {
			commonGrid = grid
		} else if !reflect.DeepEqual(grid, commonGrid) {
			return in, nil, errors.New("trajectory needs one explicitly aligned common checkpoint grid; use unknown slots")
		}
		in.Tracks = append(in.Tracks, track)
	}
	if len(roster) != len(spec.Tracks) {
		return in, nil, errors.New("trajectory must retain complete experiment roster")
	}
	for _, track := range spec.Tracks {
		fixed, ok := roster[track.ID]
		if !ok {
			return in, nil, errors.New("trajectory track outside roster")
		}
		if track.Points[0].Commit != "" && track.Points[0].Commit != fixed {
			return in, nil, errors.New("first checkpoint does not match frozen baseline")
		}
		if checkGit && track.Points[0].Commit == "" {
			// Missing observations do not relax the frozen world baseline.
			// The first later known commit must still descend from it.
			for _, point := range track.Points[1:] {
				if point.Commit == "" {
					continue
				}
				if point.Commit == fixed || !harness.Descendant(ctx, g, fixed, point.Commit) {
					return in, nil, errors.New("trajectory checkpoint does not descend from frozen baseline")
				}
				break
			}
		}
	}
	if len(parents) == 0 {
		return in, nil, errors.New("trajectory needs at least one verified result")
	}
	if len(parents) > 128 {
		return in, nil, errors.New("too many trajectory parents")
	}
	return in, parents, nil
}
