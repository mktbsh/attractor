package harness

import (
	"sort"
)

func sortFacts(f []Fact) { sort.Slice(f, func(i, j int) bool { return f[i].ID < f[j].ID }) }

// A common fact must be independently emitted with identical ID/value by every
// counted failing strategy. It is a candidate constraint, never inferred cause.
func commonFacts(lines []Line, strategies []string, check string) []Fact {
	chosen := map[string]bool{}
	for _, s := range strategies {
		chosen[s] = true
	}
	counts := map[Fact]int{}
	for _, l := range lines {
		if !chosen[l.Strategy] {
			continue
		}
		for _, o := range l.Checks {
			if o.Check == check && o.Status == "fail" {
				for _, f := range o.Facts {
					counts[f]++
				}
			}
		}
	}
	var result []Fact
	for f, n := range counts {
		if n == len(chosen) {
			result = append(result, f)
		}
	}
	sortFacts(result)
	return result
}
