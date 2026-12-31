package trajectory_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tr "github.com/mktbsh/attractor/internal/trajectory"
)

// Same per-slot OIDs on different tracks are permitted; Analyze only checks
// syntax. The integration layer, not this fixture, authenticates lineage.
func track(id, statuses string) tr.Track {
	t := tr.Track{ID: id}
	for i, s := range statuses {
		pt := tr.Point{Status: "unknown"}
		switch s {
		case 'p', 'f':
			if s == 'p' {
				pt.Status = "pass"
			} else {
				pt.Status = "fail"
			}
			pt.Commit = fmt.Sprintf("%040x", i+10)
			pt.Evidence = fmt.Sprintf("%064x", i+10)
		case '?':
		default:
			panic("invalid fixture")
		}
		t.Points = append(t.Points, pt)
	}
	return t
}

func analyze(t *testing.T, tracks ...tr.Track) tr.Result {
	t.Helper()
	r, err := tr.Analyze(tr.Input{Fact: "route /health", Tracks: tracks})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEpisodeRangesAndGaps(t *testing.T) {
	got := analyze(t, track("b", "ppffppff?"), track("a", "ff??ffpp??p"))
	want := []tr.TrackResult{
		{ID: "a", Episodes: []tr.Episode{
			{Kind: "inherited-failure", From: 0, To: 1},
			{Kind: "unknown", From: 2, To: 3},
			{Kind: "failure-after-gap", From: 4, To: 5},
			{Kind: "recovery", From: 6, To: 7},
			{Kind: "unknown", From: 8, To: 9},
			{Kind: "pass-after-gap", From: 10, To: 10},
		}, Terminal: "pass"},
		{ID: "b", Episodes: []tr.Episode{
			{Kind: "baseline-pass", From: 0, To: 1},
			{Kind: "emergent-failure", From: 2, To: 3},
			{Kind: "recovery", From: 4, To: 5},
			{Kind: "emergent-failure", From: 6, To: 7},
			{Kind: "unknown", From: 8, To: 8},
		}, Terminal: "unknown"},
	}
	if !reflect.DeepEqual(got.Tracks, want) || got.Fact != "route /health" {
		t.Fatalf("result = %+v, want rows %+v", got, want)
	}
}

// In particular, a gap between unlike statuses can be neither emergence nor recovery.
func TestTransitionAcrossGapNeverAsserted(t *testing.T) {
	got := analyze(t, track("a", "p?f"), track("b", "f?p"), track("c", "???"))
	if got.Tracks[0].Episodes[2].Kind != "failure-after-gap" || got.Tracks[0].Terminal != "fail" ||
		got.Tracks[1].Episodes[2].Kind != "pass-after-gap" ||
		!reflect.DeepEqual(got.Tracks[2].Episodes, []tr.Episode{{Kind: "unknown", From: 0, To: 2}}) {
		t.Fatalf("unexpected gap classifications: %+v", got.Tracks)
	}
}

func TestConvergence(t *testing.T) {
	for _, tc := range []struct {
		name string
		seq  []string
		want string
	}{
		{"diverged baseline, failed terminal", []string{"pf", "ff"}, "converged-at-terminal"},
		{"diverged intermediate, failed terminal", []string{"ppf", "pff"}, "converged-at-terminal"},
		{"all failed from baseline", []string{"fff", "fff"}, "no-observed-convergence"},
		{"synchronized emergence is not convergence", []string{"pf", "pf"}, "no-observed-convergence"},
		{"missing never votes as failure", []string{"pf", "ff", "p?"}, "no-observed-convergence"},
		{"missing never votes as divergence", []string{"?f", "ff"}, "no-observed-convergence"},
		{"known divergence with third status unknown", []string{"pf", "ff", "?f"}, "converged-at-terminal"},
		{"earlier only", []string{"pfp", "ff?"}, "converged-earlier"},
		{"earlier and terminal", []string{"pff", "fff"}, "converged-at-terminal"},
		{"all fail precedes divergence", []string{"fp", "ff"}, "no-observed-convergence"},
		{"ragged terminals use own last slot", []string{"pppf", "ff"}, "converged-at-terminal"},
		{"ragged ordinal agreement isn't comparable", []string{"pff", "ppff"}, "no-observed-convergence"},
		{"ragged subset isn't full cohort", []string{"ppf", "pff", "pfff"}, "no-observed-convergence"},
		{"ragged last timestamp not shared intermediate", []string{"pffp", "ff"}, "no-observed-convergence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tracks []tr.Track
			for i, seq := range tc.seq {
				tracks = append(tracks, track(fmt.Sprint(i), seq))
			}
			got := analyze(t, tracks...)
			if got.Convergence != tc.want {
				t.Errorf("convergence = %q, want %q", got.Convergence, tc.want)
			}
			slices.Reverse(tracks)
			if got2 := analyze(t, tracks...); !reflect.DeepEqual(got, got2) {
				t.Errorf("result changed after reversing track order: %+v vs %+v", got, got2)
			}
		})
	}
}

func TestValidateBeforeReturningAnyResult(t *testing.T) {
	checks := map[string]func(*tr.Input){
		"missing fact":                  func(in *tr.Input) { in.Fact = "" },
		"short cohort":                  func(in *tr.Input) { in.Tracks = in.Tracks[:1] },
		"track over bound":              func(in *tr.Input) { in.Tracks = make([]tr.Track, 257) },
		"point over bound":              func(in *tr.Input) { in.Tracks[1].Points = make([]tr.Point, 257) },
		"missing terminal":              func(in *tr.Input) { in.Tracks[1].Points = in.Tracks[1].Points[:1] },
		"duplicate world":               func(in *tr.Input) { in.Tracks[1].ID = in.Tracks[0].ID },
		"empty world":                   func(in *tr.Input) { in.Tracks[1].ID = "" },
		"control in world":              func(in *tr.Input) { in.Tracks[1].ID = "b\nline" },
		"unknown with invalid commit":   func(in *tr.Input) { in.Tracks[1].Points[1].Commit = "HEAD" },
		"unknown with invalid evidence": func(in *tr.Input) { in.Tracks[1].Points[1].Evidence = "no" },
		"duplicate commit on unknown":   func(in *tr.Input) { in.Tracks[1].Points[1].Commit = in.Tracks[1].Points[0].Commit },
		"duplicate known commit":        func(in *tr.Input) { in.Tracks[0].Points[1].Commit = in.Tracks[0].Points[0].Commit },
		"pass without commit":           func(in *tr.Input) { in.Tracks[0].Points[0].Commit = "" },
		"fail without evidence":         func(in *tr.Input) { in.Tracks[0].Points[1].Evidence = "" },
		"uppercase commit":              func(in *tr.Input) { in.Tracks[0].Points[1].Commit = strings.Repeat("A", 40) },
		"non-hex evidence":              func(in *tr.Input) { in.Tracks[0].Points[1].Evidence = strings.Repeat("g", 64) },
		"short OID":                     func(in *tr.Input) { in.Tracks[0].Points[1].Commit = strings.Repeat("a", 7) },
		"short SHA256":                  func(in *tr.Input) { in.Tracks[0].Points[1].Evidence = strings.Repeat("b", 40) },
		"invalid status":                func(in *tr.Input) { in.Tracks[1].Points[1].Status = "skip" },
		"unset status":                  func(in *tr.Input) { in.Tracks[1].Points[1].Status = "" },
	}
	for name, mutate := range checks {
		t.Run(name, func(t *testing.T) {
			in := tr.Input{Fact: "health", Tracks: []tr.Track{track("a", "pf"), track("b", "f?")}}
			mutate(&in)
			if r, err := tr.Analyze(in); err == nil || !reflect.DeepEqual(r, tr.Result{}) {
				t.Errorf("expected validation error and zero result; got %+v, %v", r, err)
			}
		})
	}
}

func TestValidUnknownIDsBothHashFormatsAndImmutableInput(t *testing.T) {
	a, b := track("z", "?p??"), track("a", "ff??")
	a.Points[0].Commit = strings.Repeat("c", 64)
	a.Points[0].Evidence = strings.Repeat("e", 64)
	a.Points[1].Commit = strings.Repeat("d", 64) // known SHA256-format Git object
	a.Points[2].Commit = strings.Repeat("f", 40) // partial unknown provenance
	a.Points[3].Evidence = strings.Repeat("a", 64)
	b.Points[1].Evidence = b.Points[0].Evidence // evidence ID is not a per-track uniqueness key
	in := tr.Input{Fact: "戻り値", Tracks: []tr.Track{a, b}}
	before, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tr.Analyze(in)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || r.Tracks[0].ID != "a" || r.Tracks[1].ID != "z" {
		t.Fatalf("input changed or results unsorted")
	}
}

func TestWireShape(t *testing.T) {
	digest := strings.Repeat("a", 64)
	oid := strings.Repeat("c", 40)
	data := fmt.Sprintf(`{"fact":"f","tracks":[{"id":"a","points":[{"commit":"%s","evidence":"%s","status":"fail"},{"status":"unknown"}]},{"id":"b","points":[{"status":"unknown"},{"status":"unknown"}]}]}`, oid, digest)
	var in tr.Input
	if err := json.Unmarshal([]byte(data), &in); err != nil {
		t.Fatal(err)
	}
	r, err := tr.Analyze(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"fact":"f","tracks":[{"id":"a","episodes":[{"kind":"inherited-failure","from":0,"to":0},{"kind":"unknown","from":1,"to":1}],"terminal":"unknown"},{"id":"b","episodes":[{"kind":"unknown","from":0,"to":1}],"terminal":"unknown"}],"convergence":"no-observed-convergence"}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// Keep all fields valid while crossing each limit: these cases would pass if
// just the corresponding bound were lost.
func TestSizeBoundsAreInclusive(t *testing.T) {
	tracks := make([]tr.Track, 257)
	for i := range tracks {
		tracks[i] = track(fmt.Sprint(i), "??")
	}
	tracks[0] = track("0", strings.Repeat("?", 256))
	analyze(t, tracks[:256]...)
	if _, err := tr.Analyze(tr.Input{Fact: "x", Tracks: tracks}); err == nil {
		t.Fatal("accepted 257 otherwise-valid tracks")
	}
	tracks[0].Points = append(tracks[0].Points, tr.Point{Status: "unknown"})
	if _, err := tr.Analyze(tr.Input{Fact: "x", Tracks: tracks[:2]}); err == nil {
		t.Fatal("accepted 257 otherwise-valid slots")
	}
}
