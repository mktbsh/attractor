package harness

import (
	"strings"
	"testing"
)

func TestUnambiguousJSON(t *testing.T) {
	for _, s := range []string{`{"q":[{"answer":2,"answer":1}]}`, `{"answer":1,"\u0061nswer":2}`, strings.Repeat("[", 258) + "0" + strings.Repeat("]", 258)} {
		var v any
		if e := decode([]byte(s), &v); e == nil {
			t.Fatal("ambiguous or overdeep JSON accepted")
		}
	}
	var v any
	if e := decode([]byte(`{"first":{"q":1},"second":{"q":2}}`), &v); e != nil {
		t.Fatal(e)
	}
}
