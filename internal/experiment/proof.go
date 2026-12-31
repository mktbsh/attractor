package experiment

import (
	"context"
	"errors"
	"fmt"
	"github.com/mktbsh/attractor/internal/counterfactual"
	"github.com/mktbsh/attractor/internal/harness"
)

type TrialProof struct {
	Trial  Trial  `json:"trial"`
	Tree   string `json:"tree,omitempty"`
	Valid  bool   `json:"valid"`
	Reason string `json:"reason,omitempty"`
}

func proof(ctx context.Context, g harness.Git, c Contract, trials []Trial) ([]TrialProof, error) {
	if e := harness.ResolveGitCommit(ctx, g, c.Base); e != nil {
		return nil, e
	}
	byWorld := map[string]World{}
	seenHist := map[string]bool{}
	seenTrees := map[string]bool{}
	// The fixed baseline worlds must have disjoint post-base history and distinct trees.
	for _, w := range c.Worlds {
		byWorld[w.ID] = w
		if e := harness.ResolveGitCommit(ctx, g, w.Baseline); e != nil {
			return nil, e
		}
		if !harness.Descendant(ctx, g, c.Base, w.Baseline) {
			return nil, errors.New("world baseline is not a descendant")
		}
		tree, e := harness.GitTree(ctx, g, w.Baseline)
		if e != nil {
			return nil, e
		}
		if seenTrees[tree] {
			return nil, errors.New("baseline trees are not distinct")
		}
		seenTrees[tree] = true
		history, e := harness.GitHistory(ctx, g, c.Base, w.Baseline)
		if e != nil || len(history) == 0 {
			return nil, errors.New("baseline history unavailable")
		}
		for _, sha := range history {
			if seenHist[sha] {
				return nil, errors.New("baseline histories overlap")
			}
			seenHist[sha] = true
		}
	}
	h := c.Hypothesis
	treated := map[string]string{}
	for _, t := range trials {
		if t.Arm == counterfactual.Treatment {
			treated[t.World] = t.Commit
		}
	}
	result := make([]TrialProof, 0, len(trials))
	for _, t := range trials {
		p := TrialProof{Trial: t, Reason: "missing-trial"}
		if t.Commit != "" {
			if e := harness.ResolveGitCommit(ctx, g, t.Commit); e != nil {
				p.Reason = "unavailable-commit"
				result = append(result, p)
				continue
			}
			tree, e := harness.GitTree(ctx, g, t.Commit)
			if e != nil {
				p.Reason = "unavailable-tree"
				result = append(result, p)
				continue
			}
			p.Tree = tree
			w := byWorld[t.World]
			from, e := harness.BlobDigest(ctx, g, w.Baseline, h.ControlPath)
			if e != nil || from != h.From {
				p.Reason = "baseline-variable-mismatch"
				result = append(result, p)
				continue
			}
			value, e := harness.BlobDigest(ctx, g, t.Commit, h.ControlPath)
			if e != nil {
				p.Reason = "missing-variable"
				result = append(result, p)
				continue
			}
			baseMode, be := harness.FileMode(ctx, g, w.Baseline, h.ControlPath)
			mode, me := harness.FileMode(ctx, g, t.Commit, h.ControlPath)
			if be != nil || me != nil || baseMode != mode {
				p.Reason = "variable-mode-mismatch"
				result = append(result, p)
				continue
			}
			switch t.Arm {
			case counterfactual.Baseline:
				p.Valid = t.Commit == w.Baseline && value == h.From
			case counterfactual.Treatment:
				p.Valid = t.Commit != w.Baseline && harness.Descendant(ctx, g, w.Baseline, t.Commit) && harness.ChangedOnly(ctx, g, w.Baseline, t.Commit, h.ControlPath) && value == h.To
			case counterfactual.Sham:
				p.Valid = t.Commit != w.Baseline && harness.Descendant(ctx, g, w.Baseline, t.Commit) && harness.ChangedOnly(ctx, g, w.Baseline, t.Commit, h.ShamPath) && value == h.From
			case counterfactual.Revert:
				parent := treated[t.World]
				baseTree, e := harness.GitTree(ctx, g, w.Baseline)
				p.Valid = e == nil && parent != "" && parent != t.Commit && harness.Descendant(ctx, g, parent, t.Commit) && tree == baseTree && value == h.From
			default:
				return nil, fmt.Errorf("unknown arm %s", t.Arm)
			}
			if p.Valid {
				p.Reason = ""
			} else {
				p.Reason = "manipulation-or-lineage-mismatch"
			}
		}
		result = append(result, p)
	}
	// Revert may only count when treatment itself passed its manipulation proof.
	okTreat := map[string]bool{}
	for _, p := range result {
		if p.Trial.Arm == counterfactual.Treatment {
			okTreat[p.Trial.World] = p.Valid
		}
	}
	for i := range result {
		if result[i].Trial.Arm == counterfactual.Revert && !okTreat[result[i].Trial.World] {
			result[i].Valid = false
			result[i].Reason = "treatment-proof-invalid"
		}
	}
	return result, nil
}
