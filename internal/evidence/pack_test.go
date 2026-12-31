package evidence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestPrivatePackExactClosureAndDeterminism(t *testing.T) {
	s := Store{t.TempDir()}
	base := put(t, s, node(`{"exact":9007199254740993}`))
	left := put(t, s, node(`"left"`, base))
	right := put(t, s, node(`"right"`, base))
	root := put(t, s, node(`"final"`, right, left))
	unrelated := put(t, s, node(`"PRIVATE-UNRELATED-CANARY"`, base))
	// An unrelated malformed entry must not be opened or exported.
	if e := os.WriteFile(filepath.Join(s.Dir, "unrelated.txt"), []byte("unrelated"), 0600); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	dest := filepath.Join(t.TempDir(), "selected.jsonl")
	one, e := s.ExportPack(ctx, root, dest)
	if e != nil {
		t.Fatal(e)
	}
	two, e := s.ExportPack(ctx, root, dest+".repeat")
	if e != nil || one != two {
		t.Fatal(one, two, e)
	}
	raw, e := os.ReadFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(raw, []byte(unrelated)) || bytes.Contains(raw, []byte("PRIVATE-UNRELATED-CANARY")) {
		t.Fatal("unrelated bytes leaked")
	}
	m, lines, e := parsePack(context.Background(), raw, root)
	if e != nil {
		t.Fatal(e)
	}
	order, e := s.Verify(root)
	if e != nil {
		t.Fatal(e)
	}
	if m.Nodes != 4 || len(lines) != 4 || one.PackBytes != len(raw) || one.NodeBytes <= 0 {
		t.Fatal(one)
	}
	for i, line := range lines {
		body, e := os.ReadFile(s.path(order[i]))
		if e != nil || line.ID != order[i] || !bytes.Equal(line.Node, body) {
			t.Fatal(line.ID, e)
		}
	}
	want, e := VerifyPack(context.Background(), dest, root)
	if e != nil || want != one {
		t.Fatal(want, e)
	}
	restored := Store{filepath.Join(t.TempDir(), "fresh")}
	got, e := RestorePack(ctx, dest, root, restored.Dir)
	if e != nil || got != one {
		t.Fatal(got, e)
	}
	replayed, e := restored.Verify(root)
	if e != nil || !slices.Equal(replayed, order) {
		t.Fatal(replayed, e)
	}
	files, e := os.ReadDir(restored.Dir)
	if e != nil || len(files) != 4 {
		t.Fatal(files, e)
	}
	for _, id := range order {
		a, _ := os.ReadFile(s.path(id))
		b, _ := os.ReadFile(restored.path(id))
		if !bytes.Equal(a, b) {
			t.Fatal("not exact bytes")
		}
		if runtime.GOOS != "windows" {
			st, e := os.Stat(restored.path(id))
			if e != nil || st.Mode().Perm() != 0600 {
				t.Fatal(st, e)
			}
		}
	}
	if runtime.GOOS != "windows" {
		for path, mode := range map[string]os.FileMode{dest: 0600, restored.Dir: 0700} {
			st, e := os.Stat(path)
			if e != nil || st.Mode().Perm() != mode {
				t.Fatal(path, st, e)
			}
		}
	}
	if _, e = s.ExportPack(ctx, root, dest); e == nil {
		t.Fatal("overwrite")
	}
	if _, e = RestorePack(ctx, dest, root, restored.Dir); e == nil {
		t.Fatal("merge existing store")
	}
	again, _ := os.ReadFile(dest)
	if !bytes.Equal(raw, again) {
		t.Fatal("overwrite changed pack")
	}
	if _, e = VerifyPack(context.Background(), dest, unrelated); e == nil {
		t.Fatal("pack self-declared root replaced expected root")
	}
}

func TestPackRejectsMalformedBeforeDestinationCreation(t *testing.T) {
	s := Store{t.TempDir()}
	a := put(t, s, node(`"a"`))
	b := put(t, s, node(`"b"`, a))
	c := put(t, s, node(`"c"`, b))
	x := put(t, s, node(`"unrelated"`))
	dest := filepath.Join(t.TempDir(), "pack")
	if _, e := s.ExportPack(context.Background(), c, dest); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(dest)
	m, lines, e := parsePack(context.Background(), raw, c)
	if e != nil {
		t.Fatal(e)
	}
	encodePack := func(m PackMetadata, ls []packLine) []byte {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.Encode(m)
		for _, r := range ls {
			enc.Encode(r)
		}
		return buf.Bytes()
	}
	unrelated, _ := os.ReadFile(s.path(x))
	extended := m
	extended.Nodes++
	extended.NodeBytes += len(unrelated)
	cases := map[string][]byte{
		"extra object":             encodePack(extended, append(slices.Clone(lines), packLine{x, unrelated})),
		"missing object":           encodePack(m, lines[:len(lines)-1]),
		"duplicate object":         encodePack(m, []packLine{lines[0], lines[0], lines[2]}),
		"reversed order":           encodePack(m, []packLine{lines[1], lines[0], lines[2]}),
		"wrong byte count":         encodePack(PackMetadata{1, c, 3, m.NodeBytes + 1}, lines),
		"wrong count":              encodePack(PackMetadata{1, c, 2, m.NodeBytes}, lines),
		"unexpected trailing byte": append(bytes.Clone(raw), ' '),
		"no final LF":              raw[:len(raw)-1],
		"duplicate manifest field": bytes.Replace(raw, []byte(`"schema":1`), []byte(`"schema":1,"schema":1`), 1),
		"duplicate node id":        bytes.Replace(raw, []byte(`"id":"`+string(a)+`"`), []byte(`"id":"`+string(a)+`","id":"`+string(a)+`"`), 1),
		"noncanonical node line":   bytes.Replace(raw, []byte(`"node":{"schema":1`), []byte(`"node": {"schema":1`), 1),
		"node hash mismatch":       bytes.Replace(raw, []byte(`"payload":"a"`), []byte(`"payload":"z"`), 1),
		"oversized manifest line":  bytes.Repeat([]byte{'x'}, packLineBytes+1),
		"noncanonical manifest":    bytes.Replace(raw, []byte(`"schema":1`), []byte(`"schema": 1`), 1),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			invalid := filepath.Join(t.TempDir(), "pack")
			if e := os.WriteFile(invalid, data, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e := VerifyPack(context.Background(), invalid, c); e == nil {
				t.Fatal("verified bad pack")
			}
			out := filepath.Join(t.TempDir(), "restore")
			if _, e := RestorePack(context.Background(), invalid, c, out); e == nil {
				t.Fatal("restored bad pack")
			}
			if _, e := os.Lstat(out); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("bad input created destination", e)
			}
		})
	}
}

func TestPackRejectsSymlinksCollisionAndCancellation(t *testing.T) {
	s := Store{t.TempDir()}
	root := put(t, s, node("null"))
	d := t.TempDir()
	dest := filepath.Join(d, "private-pack")
	if _, e := s.ExportPack(context.Background(), root, dest); e != nil {
		t.Fatal(e)
	}
	victim := filepath.Join(d, "victim")
	if e := os.WriteFile(victim, []byte("PRIVATE"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(victim, filepath.Join(d, "link")); e != nil {
		t.Skipf("symlinks unavailable: %v", e)
	}
	link := filepath.Join(d, "link")
	if _, e := s.ExportPack(context.Background(), root, filepath.Join(s.Dir, "nested-pack")); e == nil {
		t.Fatal("export modified source store")
	}
	if e := os.Symlink(s.Dir, filepath.Join(d, "store-alias")); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ExportPack(context.Background(), root, filepath.Join(d, "store-alias", "nested-pack")); e == nil {
		t.Fatal("export modified aliased source store")
	}
	if _, e := s.ExportPack(context.Background(), root, link); e == nil {
		t.Fatal("symlink export")
	}
	if _, e := RestorePack(context.Background(), dest, root, link); e == nil {
		t.Fatal("symlink restore")
	}
	if _, e := VerifyPack(context.Background(), link, root); e == nil {
		t.Fatal("symlink input")
	}
	b, _ := os.ReadFile(victim)
	if string(b) != "PRIVATE" {
		t.Fatal("modified victim")
	}
	if e := os.Mkdir(filepath.Join(d, "existing"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ExportPack(context.Background(), root, filepath.Join(d, "existing")); e == nil {
		t.Fatal("existing directory")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := s.ExportPack(ctx, root, filepath.Join(d, "cancelled")); e == nil {
		t.Fatal("cancelled export")
	}
	if _, e := RestorePack(ctx, dest, root, filepath.Join(d, "cancelled")); e == nil {
		t.Fatal("cancelled restore")
	}
	if _, e := os.Stat(filepath.Join(d, "cancelled")); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("cancelled write")
	}
	if e := os.WriteFile(s.path(root), []byte("tampered"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ExportPack(context.Background(), root, filepath.Join(d, "tampered")); e == nil {
		t.Fatal("exported corrupted node")
	}
	if nodes, e := os.ReadDir(d); e != nil || slices.ContainsFunc(nodes, func(f os.DirEntry) bool { return strings.HasPrefix(f.Name(), ".attractor-pack") }) {
		t.Fatal("left scratch file", e)
	}
}

func TestCanceledPackReadNoReport(t *testing.T) {
	s := Store{t.TempDir()}
	root := put(t, s, node("null"))
	path := filepath.Join(t.TempDir(), "pack")
	if _, e := s.ExportPack(context.Background(), root, path); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, e := VerifyPack(ctx, path, root); !errors.Is(e, context.Canceled) || got != (PackReport{}) {
		t.Fatal("cancelled verify produced a report", got, e)
	}
	if got, e := RestorePack(ctx, path, root, filepath.Join(t.TempDir(), "new")); !errors.Is(e, context.Canceled) || got != (PackReport{}) {
		t.Fatal("cancelled restore", got, e)
	}
}
