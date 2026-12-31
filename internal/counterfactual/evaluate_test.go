package counterfactual_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	cf "github.com/mktbsh/attractor/internal/counterfactual"
)

func supported() map[cf.Arm]cf.Status {
	return map[cf.Arm]cf.Status{cf.Baseline: cf.Fail, cf.Treatment: cf.Pass, cf.Sham: cf.Fail, cf.Revert: cf.Fail}
}

func TestWorldPattern(t *testing.T) {
	type patternCase struct {
		name string
		arm  cf.Arm
		set  cf.Status // Empty in this table means remove the arm.
		want string
	}
	cases := []patternCase{
		{"all-observed", cf.Treatment, cf.Pass, "supported"},
		{"baseline-already-passes", cf.Baseline, cf.Pass, "refuted"},
		{"treatment-fails", cf.Treatment, cf.Fail, "refuted"},
		{"sham-also-passes", cf.Sham, cf.Pass, "refuted"},
		{"revert-still-passes", cf.Revert, cf.Pass, "refuted"},
	}
	for _, arm := range []cf.Arm{cf.Baseline, cf.Treatment, cf.Sham, cf.Revert} {
		for _, s := range []cf.Status{cf.Unknown, ""} {
			state := string(s)
			if state == "" {
				state = "missing"
			}
			cases = append(cases, patternCase{string(arm) + "-" + state, arm, s, "inconclusive"})
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs := supported()
			if tc.set == "" {
				delete(obs, tc.arm)
			} else {
				obs[tc.arm] = tc.set
			}
			before := maps.Clone(obs)
			worlds := []cf.World{{ID: "b", Trials: obs}, {ID: "a", Trials: supported()}}
			got, err := cf.Evaluate(worlds)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.want || !reflect.DeepEqual(got.Worlds, []cf.WorldVerdict{
				{ID: "a", Status: "supported"}, {ID: "b", Status: tc.want},
			}) {
				t.Fatalf("unexpected verdict: %+v", got)
			}
			if worlds[0].ID != "b" || !maps.Equal(obs, before) {
				t.Fatal("input was mutated")
			}
		})
	}
}

func TestPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		trials map[cf.Arm]cf.Status
		want   string
	}{
		{"no-observations", nil, "inconclusive"},
		{"missing-baseline-with-contradictions", map[cf.Arm]cf.Status{cf.Treatment: cf.Fail, cf.Sham: cf.Pass}, "inconclusive"},
		{"unknown-baseline-with-contradiction", map[cf.Arm]cf.Status{cf.Baseline: cf.Unknown, cf.Revert: cf.Pass}, "inconclusive"},
		{"baseline-passes-alone", map[cf.Arm]cf.Status{cf.Baseline: cf.Pass}, "refuted"},
		{"control-contradiction-with-unknown-treatment", map[cf.Arm]cf.Status{cf.Baseline: cf.Fail, cf.Treatment: cf.Unknown, cf.Revert: cf.Pass}, "refuted"},
		{"treatment-fails-with-missing-control", map[cf.Arm]cf.Status{cf.Baseline: cf.Fail, cf.Treatment: cf.Fail}, "refuted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cf.Evaluate([]cf.World{{ID: "a", Trials: tc.trials}, {ID: "b"}})
			if err != nil || got.Status != tc.want || len(got.Worlds) != 2 || got.Worlds[0].Status != tc.want || got.Worlds[1].Status != "inconclusive" {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestStableJSONAndCohort(t *testing.T) {
	a := cf.World{ID: "a", Trials: supported()}
	b := cf.World{ID: "b", Trials: map[cf.Arm]cf.Status{cf.Baseline: cf.Pass}}
	c := cf.World{ID: "c"}
	const want = `{"status":"refuted","worlds":[{"id":"a","status":"supported"},{"id":"b","status":"refuted"},{"id":"c","status":"inconclusive"}]}`
	for _, worlds := range [][]cf.World{{c, b, a}, {b, a, c}, {a, c, b}} {
		got, err := cf.Evaluate(worlds)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(got)
		if err != nil || string(data) != want {
			t.Fatalf("got %s, %v", data, err)
		}
	}
}

func TestRejectMalformedCohorts(t *testing.T) {
	ok := cf.World{ID: "ok", Trials: supported()}
	reject := func(t *testing.T, worlds []cf.World) {
		t.Helper()
		got, err := cf.Evaluate(worlds)
		if err == nil || got.Status != "" || got.Worlds != nil {
			t.Fatalf("wanted atomic error, got %+v, %v", got, err)
		}
	}
	t.Run("no-worlds", func(t *testing.T) { reject(t, nil) })
	t.Run("singleton", func(t *testing.T) { reject(t, []cf.World{ok}) })
	t.Run("duplicate", func(t *testing.T) { reject(t, []cf.World{ok, ok}) })
	for _, id := range []string{"", " ", " bad", "a\nb", string([]byte{255}), strings.Repeat("x", 129)} {
		t.Run(fmt.Sprintf("invalid-id-%q", id), func(t *testing.T) { reject(t, []cf.World{ok, {ID: id}}) })
	}
	for name, trials := range map[string]map[cf.Arm]cf.Status{
		"extra-arm":                   {"other": cf.Unknown},
		"fifth-arm":                   {cf.Baseline: cf.Pass, cf.Treatment: cf.Pass, cf.Sham: cf.Fail, cf.Revert: cf.Fail, "extra": cf.Unknown},
		"empty-arm":                   {"": cf.Fail},
		"empty-status":                {cf.Treatment: ""},
		"bad-status-after-refutation": {cf.Baseline: cf.Pass, cf.Sham: "skipped"},
	} {
		t.Run(name, func(t *testing.T) {
			reject(t, []cf.World{{ID: "already-refuted", Trials: map[cf.Arm]cf.Status{cf.Baseline: cf.Pass}}, {ID: "bad", Trials: trials}})
		})
	}
	worlds := make([]cf.World, 257)
	for i := range worlds {
		worlds[i].ID = fmt.Sprintf("%03d", i)
	}
	worlds[0].ID = strings.Repeat("x", 128)
	t.Run("upper-bound", func(t *testing.T) {
		got, err := cf.Evaluate(worlds[:256])
		if err != nil || len(got.Worlds) != 256 || got.Status != "inconclusive" {
			t.Fatalf("got %d rows, %v", len(got.Worlds), err)
		}
	})
	t.Run("beyond-bound", func(t *testing.T) { reject(t, worlds) })
}
