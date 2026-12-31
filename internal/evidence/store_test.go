package evidence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func node(s string, p ...Digest) Node {
	return Node{Schema: 1, Kind: "test/v1", Parents: p, Payload: json.RawMessage(s)}
}
func put(t *testing.T, s Store, n Node) Digest {
	t.Helper()
	id, err := s.Put(n)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func disk(t *testing.T, s Store, b []byte) Digest {
	t.Helper()
	id := sum(b)
	if err := os.WriteFile(s.path(id), b, 0600); err != nil {
		t.Fatal(err)
	}
	return id
}
func requireBad(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("accepted invalid input")
	}
}

func TestExactCanonicalIdentity(t *testing.T) {
	s := Store{t.TempDir()}
	a := put(t, s, node(` {"z":-0.00, "n": 120.000, "big":9007199254740993, "a":"\ud83d\ude00"} `))
	b := put(t, s, node(`{"big":9.007199254740993e15,"n":12e1,"a":"😀","z":0}`))
	if a != b {
		t.Fatal(a, b)
	}
	want := `{"schema":1,"kind":"test/v1","parents":[],"payload":{"a":"😀","big":9007199254740993,"n":120,"z":0}}`
	onDisk, err := os.ReadFile(s.path(a))
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != want || a != sum([]byte(want)) {
		t.Fatalf("canonical object: %q, id %s", onDisk, a)
	}
	n, err := s.Get(a)
	if err != nil {
		t.Fatal(err)
	}
	if got := put(t, s, n); got != a {
		t.Fatal(got, a)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestDecimal(t *testing.T) {
	for from, to := range map[string]string{"-0e4": "0", "-1.2500e-3": "-0.00125", "1e20": "100000000000000000000", "1e21": "1e21", "2.310e30": "2.31e30", "1e-6": "0.000001", "1e-7": "1e-7", "1.00e-1000000": "1e-1000000", "1.2e1000000": "1.2e1000000"} {
		got, err := canonicalPayload([]byte(from))
		if err != nil || string(got) != to {
			t.Errorf("%s -> %s, %v; want %s", from, got, err, to)
		}
		again, err := canonicalPayload(got)
		if err != nil || !bytes.Equal(again, got) {
			t.Errorf("not idempotent: %q, %v", again, err)
		}
	}
}

func TestPutRejectsMalformed(t *testing.T) {
	s := Store{t.TempDir()}
	ids := []Digest{Digest(strings.Repeat("x", 64)), Digest(strings.Repeat("A", 64)), "../x"}
	for _, id := range ids {
		_, err := s.Put(node("true", id))
		requireBad(t, err)
		_, err = s.Verify(id)
		requireBad(t, err)
	}
	for _, invalid := range []Node{{Schema: 2, Kind: "test", Payload: []byte("null")}, {Schema: 1, Kind: "  ", Payload: []byte("null")}, node(""), node("{}{}"), node(`{"x":0,"\u0078":1}`), node(`[{"k":1,"k":null}]`), node(`"\udc00"`), node(`"\ud800"`), node(`"\ud800\u0061"`), node("\"\xff\""), node("1e99999999999"), node("100e1000000"), node("0.0001e-1000000"), node(strings.Repeat("[", maxJSONDepth) + "1" + strings.Repeat("]", maxJSONDepth)), node("\"" + strings.Repeat("a", maxNodeBytes) + "\"")} {
		_, err := s.Put(invalid)
		requireBad(t, err)
	}
	id := put(t, s, node(`"\\ud800"`))
	_, err := s.Put(node("null", id, id))
	requireBad(t, err)
	_, err = s.Put(node("null", Digest(strings.Repeat("0", 64))))
	requireBad(t, err)
}

func TestCanonicalEnvelopeRequiredEvenAtMatchingDigest(t *testing.T) {
	s := Store{t.TempDir()}
	for _, b := range []string{
		`{"schema":1,"schema":1,"kind":"k","parents":[],"payload":null}`,
		`{"SCHEMA":1,"kind":"k","parents":[],"payload":null}`,
		`{"schema":1,"kind":"k","parents":null,"payload":null}`,
		`{"schema":1,"kind":"k","parents":[],"payload":null,"extra":0}`,
		`{"schema":1,"kind":"k","parents":[],"payload":{"k":1,"k":2}}`,
		`{"schema":1,"kind":"k","parents":[],"payload":null} `,
		`{"schema":1,"kind":"k","payload":null}`,
	} {
		id := disk(t, s, []byte(b))
		_, err := s.Get(id)
		requireBad(t, err)
	}
	id := disk(t, s, bytes.Repeat([]byte{' '}, maxNodeBytes+1))
	_, err := s.Get(id)
	requireBad(t, err)
}

func TestAncestryVerification(t *testing.T) {
	s := Store{t.TempDir()}
	a := put(t, s, node("null"))
	b := put(t, s, node("2", a))
	c := put(t, s, node("3", a))
	d := put(t, s, node("4", c, b))
	order, err := s.Verify(d)
	if err != nil || !slices.Equal(order, []Digest{a, c, b, d}) {
		t.Fatal(order, err)
	}
	if err = os.WriteFile(s.path(a), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = s.Verify(d)
	requireBad(t, err)
	_, err = s.Put(node("null"))
	requireBad(t, err)
	data, err := os.ReadFile(s.path(a))
	if err != nil || string(data) != "tampered" {
		t.Fatal(string(data), err)
	}
	_, err = s.Put(node("5", d))
	requireBad(t, err)
	if err = os.Remove(s.path(a)); err != nil {
		t.Fatal(err)
	}
	_, err = s.Verify(d)
	requireBad(t, err)
	_, err = s.Put(node("4", c, b))
	requireBad(t, err)
}

func TestConcurrentPut(t *testing.T) {
	s := Store{filepath.Join(t.TempDir(), "new")}
	var wg sync.WaitGroup
	ids := make([]Digest, 24)
	errs := make([]error, len(ids))
	for i := range ids {
		wg.Add(1)
		go func() { defer wg.Done(); ids[i], errs[i] = s.Put(node(`["same"]`)) }()
	}
	wg.Wait()
	for i, id := range ids {
		if err := errs[i]; err != nil || id != ids[0] {
			t.Fatalf("%d: %s, %v", i, id, err)
		}
	}
	if _, err := s.Verify(ids[0]); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(s.Dir)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestRejectSymlinkAndDirectory(t *testing.T) {
	s := Store{t.TempDir()}
	id := put(t, s, node("true"))
	target := filepath.Join(t.TempDir(), "copy")
	if err := os.Rename(s.path(id), target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, s.path(id)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err := s.Get(id)
	requireBad(t, err)
	_, err = s.Put(node("true"))
	requireBad(t, err)
	alias := filepath.Join(t.TempDir(), "store")
	if err = os.Symlink(s.Dir, alias); err != nil {
		t.Fatal(err)
	}
	_, err = (Store{alias}).Put(node("false"))
	requireBad(t, err)
	if err = os.Remove(s.path(id)); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(s.path(id), 0700); err != nil {
		t.Fatal(err)
	}
	_, err = s.Get(id)
	requireBad(t, err)
}

func TestGraphGuards(t *testing.T) {
	// Testing the graph walker in isolation makes cycles representable without
	// needing an impossible self-referential content hash.
	idx := func(i int) Digest { return Digest(fmt.Sprintf("%064x", i)) }
	t.Run("cycle", func(t *testing.T) {
		_, err := traverse(idx(0), func(id Digest) (Node, int, error) { return node("null", id), 5, nil })
		requireBad(t, err)
	})
	t.Run("count", func(t *testing.T) {
		links := make(map[Digest][]Digest)
		for i := 1; i <= maxNodes; i++ {
			links[idx(i/2)] = append(links[idx(i/2)], idx(i))
		}
		_, err := traverse(idx(0), func(id Digest) (Node, int, error) { return node("null", links[id]...), 1, nil })
		if err == nil || !strings.Contains(err.Error(), "too many evidence nodes") {
			t.Fatalf("expected count limit: %v", err)
		}
	})
	t.Run("longest shared path", func(t *testing.T) {
		// Process the half-chain first via a shortcut so the second branch
		// encounters an already completed subtree.
		links := map[Digest][]Digest{idx(0): {idx(maxDepth / 2), idx(1)}}
		for i := 1; i < maxDepth; i++ {
			links[idx(i)] = []Digest{idx(i + 1)}
		}
		_, err := traverse(idx(0), func(id Digest) (Node, int, error) { return node("null", links[id]...), 1, nil })
		requireBad(t, err)
	})
	t.Run("byte budget", func(t *testing.T) {
		_, err := traverse(idx(0), func(id Digest) (Node, int, error) { return node("null"), maxGraphBytes + 1, nil })
		requireBad(t, err)
	})
}

func TestValidateJSON(t *testing.T) {
	if err := ValidateJSON([]byte(" \n { \"k\" : [1.05, true, null] } ")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`{"checks":[{"id":"x","\u0069d":"y"}]}`, "{} {}", `"\ud800"`, "", strings.Repeat(" ", maxNodeBytes+1)} {
		requireBad(t, ValidateJSON([]byte(s)))
	}
}

func TestGraphStatsExactCanonicalBytes(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	a, e := s.Put(Node{Schema: 1, Kind: "test-root", Payload: json.RawMessage(`{"data":"large"}`)})
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Put(Node{Schema: 1, Kind: "test-child", Parents: []Digest{a}, Payload: json.RawMessage(`{"data":"child"}`)})
	if e != nil {
		t.Fatal(e)
	}
	n, size, e := s.GraphStats(b)
	if e != nil {
		t.Fatal(e)
	}
	x, e := os.Stat(s.path(a))
	if e != nil {
		t.Fatal(e)
	}
	y, e := os.Stat(s.path(b))
	if e != nil {
		t.Fatal(e)
	}
	if n != 2 || int64(size) != x.Size()+y.Size() {
		t.Fatalf("%d %d", n, size)
	}
}

func TestPreflightPutChecksAncestorsWithoutWriting(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	id := put(t, s, node("null"))
	for i := 1; i < maxDepth-1; i++ {
		id = put(t, s, node("null", id))
	}
	before, err := os.ReadDir(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PreflightPut([]Digest{id}, 1024); err != nil {
		t.Fatal(err)
	}
	requireBad(t, s.PreflightPut([]Digest{id, id}, 1024))
	requireBad(t, s.PreflightPut([]Digest{"reservation-root"}, 1024))
	requireBad(t, s.PreflightPut([]Digest{id}, 1))
	after, err := os.ReadDir(s.Dir)
	if err != nil || len(after) != len(before) {
		t.Fatal("reservation wrote evidence", err)
	}
	id = put(t, s, node("null", id))
	requireBad(t, s.PreflightPut([]Digest{id}, 1024))
}

func TestPreflightFanoutExactSharedDepth(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	id := put(t, s, node("null"))
	for i := 1; i < maxDepth-3; i++ {
		id = put(t, s, node("null", id))
	}
	before, _ := os.ReadDir(s.Dir)
	if e := s.PreflightFanout(id, 2048, []int{8192, 8192}, 8192); e != nil {
		t.Fatal(e)
	}
	after, _ := os.ReadDir(s.Dir)
	if len(after) != len(before) {
		t.Fatal("fanout preflight published evidence")
	}
	id = put(t, s, node("null", id))
	requireBad(t, s.PreflightFanout(id, 2048, []int{8192, 8192}, 8192))
	requireBad(t, s.PreflightFanout(id, 2048, nil, 8192))
	requireBad(t, s.PreflightFanout(id, 2048, []int{maxNodeBytes + 1}, 8192))
}
