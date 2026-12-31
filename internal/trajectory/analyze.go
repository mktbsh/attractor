// Package trajectory describes observations of the same fact along ordered
// worldlines. It does no I/O: the caller must verify the evidence DAG, bind
// each observation to the named fact and exact commit, and verify lineage.
// A repeated observation is not evidence of a common cause.
package trajectory

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Status is "pass", "fail" or "unknown". A missing observation is represented
// by an explicit unknown slot, not by removing that checkpoint.
type Status string

const (
	pass    Status = "pass"
	fail    Status = "fail"
	unknown Status = "unknown"
)

type Point struct {
	Commit   string `json:"commit"`
	Evidence string `json:"evidence"`
	Status   Status `json:"status"`
}

type Track struct {
	ID     string  `json:"id"`
	Points []Point `json:"points"`
}

type Input struct {
	Fact   string  `json:"fact"`
	Tracks []Track `json:"tracks"`
}

// Episode spans a maximal run of one status. From and To are inclusive,
// zero-based indices into the input track. Its Kind describes the run's onset:
//
//   - baseline-pass / inherited-failure: already observed at the baseline;
//     an inherited failure with To > 0 persisted into subsequent checkpoints.
//   - emergent-failure / recovery: fail immediately following pass, or pass
//     immediately following fail.
//   - pass-after-gap / failure-after-gap: observed after one or more unknown
//     slots; neither persistence, emergence nor recovery across the gap is known.
//   - unknown: all slots in this interval lack an observed pass/fail.
//
// Every input slot belongs to exactly one episode, including baseline,
// terminal and every unknown.
type Episode struct {
	Kind string `json:"kind"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

type TrackResult struct {
	ID       string    `json:"id"`
	Episodes []Episode `json:"episodes"`
	Terminal string    `json:"terminal"` // Actual final slot: pass, fail or unknown.
}

type Result struct {
	Fact        string        `json:"fact"`
	Tracks      []TrackResult `json:"tracks"`
	Convergence string        `json:"convergence"`
}

const (
	maxTracks = 256
	maxPoints = 256 // per track
)

// Analyze accepts 2..256 distinct tracks, each with 2..256 ordered slots.
// Fact and IDs are nonblank UTF-8 with no boundary whitespace or controls
// (maximum 4096 and 128 bytes respectively). A known slot needs a full
// lowercase Git OID (40 or 64 hex digits) and SHA-256 evidence ID (64 hex
// digits). For unknown slots either ID may be omitted; supplied IDs must still
// be valid. Nonempty commits must be distinct within each track.
//
// The first/last slots denote common baseline/terminal checkpoints. For
// equal-length tracks the caller supplies a common, declared sequence of
// checkpoint slots, NOT unrelated per-track samples with coincident lengths.
// For unmatched schedules, submit just the endpoints or construct an explicit
// common grid padded with unknowns. If lengths differ, intermediate slots are
// never aligned, even for a same-length subset of tracks.
//
// Convergence requires pass AND fail at one comparable checkpoint and all
// tracks observed failing at a strictly later comparable checkpoint. It is
// "converged-at-terminal" when the terminal matches, "converged-earlier" if
// only a prior checkpoint matches, and otherwise "no-observed-convergence".
// The last label also covers insufficient observations; it does not claim
// convergence was impossible. These labels compare snapshots, not continuous
// histories between them. Tracks are returned in ID order; input is unchanged.
func Analyze(in Input) (Result, error) {
	if !label(in.Fact, 4096) {
		return Result{}, fmt.Errorf("invalid fact")
	}
	if len(in.Tracks) < 2 || len(in.Tracks) > maxTracks {
		return Result{}, fmt.Errorf("expected 2..%d tracks", maxTracks)
	}
	out := Result{Fact: in.Fact, Tracks: make([]TrackResult, 0, len(in.Tracks))}
	seen := make(map[string]bool, len(in.Tracks))
	for i, t := range in.Tracks {
		if !label(t.ID, 128) {
			return Result{}, fmt.Errorf("invalid track ID at index %d", i)
		}
		if seen[t.ID] {
			return Result{}, fmt.Errorf("duplicate track ID %q", t.ID)
		}
		seen[t.ID] = true
		if err := validatePoints(t.Points); err != nil {
			return Result{}, fmt.Errorf("track %q: %w", t.ID, err)
		}
		out.Tracks = append(out.Tracks, TrackResult{
			ID: t.ID, Episodes: episodes(t.Points), Terminal: string(t.Points[len(t.Points)-1].Status),
		})
	}
	slices.SortFunc(out.Tracks, func(a, b TrackResult) int { return strings.Compare(a.ID, b.ID) })
	out.Convergence = convergence(in.Tracks)
	return out, nil
}

func label(s string, maxBytes int) bool {
	return s != "" && len(s) <= maxBytes && utf8.ValidString(s) &&
		strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

func lowerHex(s string) bool {
	for i := range len(s) {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func validatePoints(pts []Point) error {
	if len(pts) < 2 || len(pts) > maxPoints {
		return fmt.Errorf("expected 2..%d points", maxPoints)
	}
	seen := make(map[string]bool, len(pts))
	for i, p := range pts {
		switch p.Status {
		case pass, fail:
			if p.Commit == "" || p.Evidence == "" {
				return fmt.Errorf("point %d: observed status needs commit and evidence", i)
			}
		case unknown:
		default:
			return fmt.Errorf("point %d: invalid status", i)
		}
		if p.Commit != "" {
			if (len(p.Commit) != 40 && len(p.Commit) != 64) || !lowerHex(p.Commit) {
				return fmt.Errorf("point %d: invalid commit", i)
			}
			if seen[p.Commit] {
				return fmt.Errorf("point %d: duplicate commit", i)
			}
			seen[p.Commit] = true
		}
		if p.Evidence != "" && (len(p.Evidence) != 64 || !lowerHex(p.Evidence)) {
			return fmt.Errorf("point %d: invalid evidence ID", i)
		}
	}
	return nil
}

func episodes(pts []Point) []Episode {
	var runs []Episode
	for i, p := range pts {
		if i > 0 && p.Status == pts[i-1].Status {
			runs[len(runs)-1].To = i
			continue
		}
		var kind string
		switch {
		case p.Status == unknown:
			kind = "unknown"
		case i == 0 && p.Status == pass:
			kind = "baseline-pass"
		case i == 0:
			kind = "inherited-failure"
		case pts[i-1].Status == fail:
			kind = "recovery"
		case pts[i-1].Status == pass:
			kind = "emergent-failure"
		case p.Status == pass:
			kind = "pass-after-gap"
		default:
			kind = "failure-after-gap"
		}
		runs = append(runs, Episode{Kind: kind, From: i, To: i})
	}
	return runs
}

func convergence(tracks []Track) string {
	slots := len(tracks[0].Points)
	for _, t := range tracks[1:] {
		if len(t.Points) != slots {
			slots = 2 // use only baseline and each track's own terminal
			break
		}
	}
	diverged := false
	result := "no-observed-convergence"
	for i := range slots {
		anyPass, anyFail, allFail := false, false, true
		for _, t := range tracks {
			idx := i
			if i == slots-1 {
				idx = len(t.Points) - 1
			}
			s := t.Points[idx].Status
			anyPass = anyPass || s == pass
			anyFail = anyFail || s == fail
			allFail = allFail && s == fail
		}
		if diverged && allFail {
			if i == slots-1 {
				return "converged-at-terminal"
			}
			result = "converged-earlier"
		}
		diverged = diverged || anyPass && anyFail
	}
	return result
}
