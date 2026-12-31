package calibration

import (
	"strings"
	"testing"
)

func stream(action string) []byte {
	events := []string{
		`{"Action":"start","Package":"x"}`, `{"Action":"run","Package":"x","Test":"TestA"}`,
		`{"Action":"output","Package":"x","Test":"TestA","Output":"signal\n"}`,
		`{"Action":"` + action + `","Package":"x","Test":"TestA"}`, `{"Action":"` + action + `","Package":"x"}`}
	return []byte(strings.Join(events, "\n"))
}
func TestStates(t *testing.T) {
	c := Contract{Schema: 1, Plan: strings.Repeat("a", 64), CalibrationEnvironment: strings.Repeat("b", 64), Task: "t", Checker: strings.Repeat("c", 64), Positive: strings.Repeat("d", 64), Negative: strings.Repeat("e", 64), Package: "x", Test: "TestA", NegativeSignal: "signal"}
	id := strings.Repeat("f", 64)
	b := Binding{id, c.CalibrationEnvironment, c.Checker, c.Negative, 1}
	r, e := Assess(c, id, b, "negative", stream("fail"))
	if e != nil || !r.Verified {
		t.Fatal(r, e)
	}
	for _, v := range []string{"", `{"Action":"fail","Package":"x"}`, strings.ReplaceAll(string(stream("fail")), "TestA", "TestB"), strings.ReplaceAll(string(stream("fail")), "signal", "other"), strings.Replace(string(stream("fail")), "Action", "ACTION", 1), string(stream("fail")) + "\n" + string(stream("fail")), strings.ReplaceAll(string(stream("fail")), `"Action":"run"`, `"Action":"skip"`)} {
		v, e := Assess(c, id, b, "negative", []byte(v))
		if e != nil || v.Verified {
			t.Fatalf("invalid control %+v %v", v, e)
		}
	}
	b.Exit = 0
	v, e := Assess(c, id, b, "negative", stream("fail"))
	if e != nil || v.Verified {
		t.Fatal(v, e)
	}
	b.Source = c.Positive
	r, e = Assess(c, id, b, "positive", stream("pass"))
	if e != nil || !r.Verified {
		t.Fatal(r, e)
	}
	b.Checker = c.Negative
	if _, e = Assess(c, id, b, "positive", stream("pass")); e == nil {
		t.Fatal("wrong checker accepted")
	}
}
