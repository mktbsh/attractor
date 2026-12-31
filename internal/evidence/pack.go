package evidence

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PackMetadata describes a private exact-closure transfer, not a sanitized
// view, authentication of claims, approval or evidence of original execution.
type PackMetadata struct {
	Schema    int    `json:"schema"`
	Root      Digest `json:"root"`
	Nodes     int    `json:"nodes"`
	NodeBytes int    `json:"node_bytes"`
}
type PackReport struct {
	PackMetadata
	PackSHA256 string `json:"pack_sha256"`
	PackBytes  int    `json:"pack_bytes"`
	Integrity  string `json:"integrity"`
}
type packLine struct {
	ID   Digest          `json:"id"`
	Node json.RawMessage `json:"node"`
}

const packLineBytes = maxNodeBytes + 256
const packMaxBytes = maxGraphBytes + maxNodes*256 + 512

func packReport(m PackMetadata, b []byte) PackReport {
	hash := sha256.Sum256(b)
	return PackReport{m, hex.EncodeToString(hash[:]), len(b), "verified-exact-closure"}
}

// canonicalPackFile uses the same no-follow / same-file check as the local
// store and reads at most the fixed pack limit. Reading a replacement file,
// FIFO or symlink is not a fallback.
type contextPackReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextPackReader) Read(b []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(b)
}

// Reject ambiguous raw paths before filepath.Abs/Clean can change symlink
// traversal semantics. The operator explicitly chooses the resolved parent.
func unambiguousPackPath(path string, file bool) error {
	if path == "" {
		return errors.New("explicit path required")
	}
	if file && len(path) > 0 && os.IsPathSeparator(path[len(path)-1]) {
		return errors.New("pack file path must not end with a separator")
	}
	rest := strings.TrimPrefix(path, filepath.VolumeName(path))
	parts := strings.FieldsFunc(rest, func(c rune) bool {
		return c == rune(os.PathSeparator) || os.PathSeparator == '\\' && c == '/'
	})
	if file && len(parts) > 0 && parts[len(parts)-1] == "." {
		return errors.New("ambiguous file path")
	}
	for _, p := range parts {
		if p == ".." {
			return errors.New("ambiguous parent traversal in evidence path")
		}
	}
	return nil
}

func canonicalPackFile(ctx context.Context, path string) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := unambiguousPackPath(path, true); e != nil {
		return nil, e
	}
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > packMaxBytes {
		return nil, errors.New("pack must be a bounded regular file")
	}
	f, e := os.OpenFile(path, os.O_RDONLY|readFlags, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !actual.Mode().IsRegular() || !os.SameFile(st, actual) {
		return nil, errors.New("pack identity changed before opening")
	}
	raw, e := io.ReadAll(io.LimitReader(contextPackReader{ctx, f}, packMaxBytes+1))
	if e != nil {
		return nil, e
	}
	if len(raw) > packMaxBytes {
		return nil, errors.New("pack exceeds byte limit")
	}
	return raw, nil
}

func packReadLine(r *bufio.Reader) ([]byte, error) {
	// ReadSlice does not grow without bound on an adversarial long line.
	line, e := r.ReadSlice('\n')
	if e != nil {
		return nil, errors.New("incomplete or oversized pack line")
	}
	return line[:len(line)-1], nil
}

func parsePack(ctx context.Context, raw []byte, expected Digest) (PackMetadata, []packLine, error) {
	var m PackMetadata
	if e := ctx.Err(); e != nil {
		return m, nil, e
	}
	if !valid(expected) || len(raw) > packMaxBytes {
		return m, nil, errors.New("requires explicit complete expected root and bounded pack")
	}
	r := bufio.NewReaderSize(bytes.NewReader(raw), packLineBytes+1)
	header, e := packReadLine(r)
	if e != nil {
		return m, nil, e
	}
	if len(header) > 512 || json.Unmarshal(header, &m) != nil {
		return m, nil, errors.New("invalid pack manifest")
	}
	h, e := json.Marshal(m)
	if e != nil || !bytes.Equal(header, h) || m.Schema != 1 || m.Root != expected || m.Nodes < 1 || m.Nodes > maxNodes || m.NodeBytes < 1 || m.NodeBytes > maxGraphBytes {
		return m, nil, errors.New("invalid canonical manifest or mismatching expected root")
	}
	lines := make([]packLine, 0, m.Nodes)
	type record struct {
		n    Node
		size int
	}
	records := make(map[Digest]record, m.Nodes)
	var total int
	for i := 0; i < m.Nodes; i++ {
		if e := ctx.Err(); e != nil {
			return m, nil, e
		}
		line, e := packReadLine(r)
		if e != nil {
			return m, nil, e
		}
		var x packLine
		if e := json.Unmarshal(line, &x); e != nil || !valid(x.ID) || len(x.Node) > maxNodeBytes {
			return m, nil, errors.New("invalid pack node envelope")
		}
		if _, found := records[x.ID]; found {
			return m, nil, errors.New("duplicate node in pack")
		}
		if sum(x.Node) != x.ID {
			return m, nil, errors.New("pack node digest mismatch")
		}
		var n Node
		if e := json.Unmarshal(x.Node, &n); e != nil {
			return m, nil, errors.New("invalid packed node")
		}
		canon, e := encode(n)
		if e != nil || !bytes.Equal(x.Node, canon) {
			return m, nil, errors.New("packed node is noncanonical")
		}
		encoded, e := json.Marshal(x)
		if e != nil || !bytes.Equal(line, encoded) {
			return m, nil, errors.New("pack line is noncanonical")
		}
		// Strict parent-first order also prevents cycles and forward refs.
		for _, parent := range n.Parents {
			if _, ok := records[parent]; !ok {
				return m, nil, errors.New("packed parent missing or out of order")
			}
		}
		total += len(x.Node)
		if total > maxGraphBytes || total > m.NodeBytes {
			return m, nil, errors.New("pack exceeds manifest byte count")
		}
		lines = append(lines, x)
		records[x.ID] = record{n, len(x.Node)}
	}
	if total != m.NodeBytes {
		return m, nil, errors.New("pack byte count differs from manifest")
	}
	if _, e = r.ReadByte(); !errors.Is(e, io.EOF) {
		return m, nil, errors.New("unexpected extra pack bytes")
	}
	order, e := traverse(expected, func(id Digest) (Node, int, error) {
		if e := ctx.Err(); e != nil {
			return Node{}, 0, e
		}
		v, ok := records[id]
		if !ok {
			return Node{}, 0, errors.New("missing packed ancestor")
		}
		return v.n, v.size, nil
	})
	if e != nil {
		return m, nil, e
	}
	if len(order) != len(lines) {
		return m, nil, errors.New("pack contains unrelated objects")
	}
	for i, id := range order {
		if id != lines[i].ID {
			return m, nil, errors.New("pack order differs from exact deterministic root traversal")
		}
	}
	if e := ctx.Err(); e != nil {
		return m, nil, e
	}
	return m, lines, nil
}

// readPack is structural only: it does not invoke Git, a typed workflow
// replay, provider, evaluator, or any content as executable instructions.
func readPack(ctx context.Context, path string, expected Digest) ([]byte, PackMetadata, []packLine, error) {
	raw, e := canonicalPackFile(ctx, path)
	if e != nil {
		return nil, PackMetadata{}, nil, e
	}
	m, lines, e := parsePack(ctx, raw, expected)
	return raw, m, lines, e
}

func VerifyPack(ctx context.Context, path string, expected Digest) (PackReport, error) {
	raw, m, _, e := readPack(ctx, path, expected)
	if e != nil {
		return PackReport{}, e
	}
	report := packReport(m, raw)
	if e := ctx.Err(); e != nil {
		return PackReport{}, e
	}
	return report, nil
}

// selectedPath opens one trusted destination parent with its final symlink
// resolved through the operator's path. No user-provided archive entry name
// is used for writes. The destination itself may not exist.
func selectedPath(dest string) (*os.Root, string, error) {
	if e := unambiguousPackPath(dest, false); e != nil {
		return nil, "", e
	}
	abs, e := filepath.Abs(dest)
	if e != nil {
		return nil, "", e
	}
	leaf := filepath.Base(abs)
	if leaf == "." || leaf == string(os.PathSeparator) || abs == filepath.Dir(abs) {
		return nil, "", errors.New("invalid destination")
	}
	parent, e := os.OpenRoot(filepath.Dir(abs))
	if e != nil {
		return nil, "", e
	}
	if _, e = parent.Lstat(leaf); !errors.Is(e, os.ErrNotExist) {
		parent.Close()
		return nil, "", errors.New("destination must not exist")
	}
	return parent, leaf, nil
}

// Destination creation must not add unrelated content to the source store,
// including when its path is spelled through an alias. The caller trusts
// those directories; this cannot identify all possible bind-mount aliases.
func outsideSource(destDir, source string) error {
	from, e := filepath.EvalSymlinks(source)
	if e != nil {
		return e
	}
	from, e = filepath.Abs(from)
	if e != nil {
		return e
	}
	to, e := filepath.EvalSymlinks(destDir)
	if e != nil {
		return e
	}
	to, e = filepath.Abs(to)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(from, to)
	if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("destination must be outside source evidence store")
	}
	// Different volume paths may not have a relative spelling (Windows).
	// Compare actual directory identities along the ancestor chain too.
	info, e := os.Stat(from)
	if e != nil {
		return e
	}
	for {
		st, e := os.Stat(to)
		if e != nil {
			return e
		}
		if os.SameFile(info, st) {
			return errors.New("destination must be outside source evidence store")
		}
		next := filepath.Dir(to)
		if to == next {
			break
		}
		to = next
	}
	return nil
}
func packWrite(f *os.File, b []byte) error {
	// Enforce private read/write permissions even with a restrictive umask.
	e := f.Chmod(0600)
	if e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
func publishPack(ctx context.Context, dest string, raw []byte) error {
	parent, name, e := selectedPath(dest)
	if e != nil {
		return e
	}
	defer parent.Close()
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	temp := ".attractor-pack-" + hex.EncodeToString(nonce[:])
	f, e := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	sourceInfo, e := f.Stat()
	if e != nil {
		f.Close()
		return e
	}
	defer func() {
		// Never remove a replacement object by its pathname. The parent
		// is operator-controlled, not hostile concurrent filesystem state.
		if st, e := parent.Lstat(temp); e == nil && os.SameFile(sourceInfo, st) {
			_ = parent.Remove(temp)
		}
	}()
	if e = packWrite(f, raw); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	// A final exclusive hard-link publication cannot replace an existing
	// regular file/symlink/directory, even if another writer won the race.
	st, e := parent.Lstat(temp)
	if e != nil || !st.Mode().IsRegular() || !os.SameFile(sourceInfo, st) {
		return errors.New("private temporary pack changed before publication")
	}
	return parent.Link(temp, name)
}

func (s Store) ExportPack(ctx context.Context, id Digest, dest string) (PackReport, error) {
	if e := unambiguousPackPath(dest, true); e != nil {
		return PackReport{}, e
	}
	if e := unambiguousPackPath(s.Dir, false); e != nil {
		return PackReport{}, e
	}
	if e := ctx.Err(); e != nil {
		return PackReport{}, e
	}
	if e := s.directory(false); e != nil {
		return PackReport{}, e
	}
	order, e := traverse(id, func(ref Digest) (Node, int, error) {
		if e := ctx.Err(); e != nil {
			return Node{}, 0, e
		}
		return s.read(ref)
	})
	if e != nil {
		return PackReport{}, e
	}
	m := PackMetadata{Schema: 1, Root: id, Nodes: len(order)}
	lines := make([][]byte, 0, len(order))
	for _, ref := range order {
		if e := ctx.Err(); e != nil {
			return PackReport{}, e
		}
		n, size, e := s.read(ref)
		if e != nil {
			return PackReport{}, e
		}
		b, e := encode(n)
		if e != nil || len(b) != size || sum(b) != ref {
			return PackReport{}, errors.New("source evidence differs from verified identity")
		}
		m.NodeBytes += size
		if m.NodeBytes > maxGraphBytes {
			return PackReport{}, errors.New("pack graph too large")
		}
		row, e := json.Marshal(packLine{ref, b})
		if e != nil {
			return PackReport{}, e
		}
		lines = append(lines, row)
	}
	head, e := json.Marshal(m)
	if e != nil {
		return PackReport{}, e
	}
	var raw bytes.Buffer
	raw.Grow(len(head) + 1 + m.NodeBytes + len(lines)*100)
	raw.Write(head)
	raw.WriteByte('\n')
	for _, row := range lines {
		if e := ctx.Err(); e != nil {
			return PackReport{}, e
		}
		raw.Write(row)
		raw.WriteByte('\n')
	}
	b := raw.Bytes()
	// Re-read the exact generated representation via the import validation
	// path before exposing it as a complete transferable artifact.
	if _, _, e = parsePack(ctx, b, id); e != nil {
		return PackReport{}, e
	}
	// Keep the source store object-only, even for an explicitly selected
	// output path under it (or a symlink alias to it).
	target, e := filepath.Abs(dest)
	if e != nil {
		return PackReport{}, e
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(target))
	if e != nil {
		return PackReport{}, e
	}
	if e = outsideSource(parent, s.Dir); e != nil {
		return PackReport{}, e
	}
	report := packReport(m, b)
	if e = publishPack(ctx, filepath.Join(parent, filepath.Base(target)), b); e != nil {
		return PackReport{}, e
	}
	return report, nil
}

// RestorePack refuses an existing destination. All input is checked before
// any output; each node is created exclusively in a pinned new directory.
// On interruption/failure the selected new directory can be incomplete; no
// arbitrary recursive path cleanup, existing-store merge or success claim.
func RestorePack(ctx context.Context, path string, expected Digest, dest string) (PackReport, error) {
	if e := ctx.Err(); e != nil {
		return PackReport{}, e
	}
	if e := unambiguousPackPath(dest, false); e != nil {
		return PackReport{}, e
	}
	raw, m, lines, e := readPack(ctx, path, expected)
	if e != nil {
		return PackReport{}, e
	}
	if e := ctx.Err(); e != nil {
		return PackReport{}, e
	}
	parent, name, e := selectedPath(dest)
	if e != nil {
		return PackReport{}, e
	}
	defer parent.Close()
	if e = parent.Mkdir(name, 0700); e != nil {
		return PackReport{}, e
	}
	initial, e := parent.Lstat(name)
	if e != nil || !initial.IsDir() {
		return PackReport{}, errors.New("new destination changed; no restore completed")
	}
	// Pin the directory, then chmod an opened directory handle, never a
	// path that could be replaced by a symlink. If an unusual restrictive
	// umask prevents opening it, fail closed instead of chmod by pathname.
	root, e := parent.OpenRoot(name)
	if e != nil {
		return PackReport{}, errors.New("new destination may be incomplete")
	}
	defer root.Close()
	created, e := root.Stat(".")
	if e != nil || !os.SameFile(initial, created) {
		return PackReport{}, errors.New("new destination may be incomplete")
	}
	directory, e := root.Open(".")
	if e != nil {
		return PackReport{}, errors.New("new destination may be incomplete")
	}
	e = directory.Chmod(0700)
	directory.Close()
	if e != nil {
		return PackReport{}, errors.New("new destination may be incomplete")
	}
	if st, e := parent.Lstat(name); e != nil || !st.IsDir() || !os.SameFile(created, st) {
		return PackReport{}, errors.New("new destination changed; no restore completed")
	}
	// Parent-first deterministic order writes the root object LAST; until
	// then the new destination cannot replay the complete selected root.
	names := make([]string, 0, len(lines))
	for _, line := range lines {
		if e = ctx.Err(); e != nil {
			return PackReport{}, fmt.Errorf("new destination may be incomplete: %w", e)
		}
		filename := string(line.ID) + ".json"
		f, e := root.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e == nil {
			e = packWrite(f, line.Node)
		}
		if e != nil {
			return PackReport{}, fmt.Errorf("new destination may be incomplete: %w", e)
		}
		names = append(names, filename)
	}
	// Verify the exact fresh closure through the directory handle, not by
	// following a new path. Its ancestry and raw bytes were already checked.
	actual, e := root.Open(".")
	if e != nil {
		return PackReport{}, e
	}
	entries, e := actual.Readdirnames(maxNodes + 1)
	actual.Close()
	if e != nil && !errors.Is(e, io.EOF) {
		return PackReport{}, e
	}
	slices.Sort(entries)
	slices.Sort(names)
	if !slices.Equal(entries, names) {
		return PackReport{}, errors.New("new destination has unexpected objects")
	}
	for _, line := range lines {
		if e = ctx.Err(); e != nil {
			return PackReport{}, fmt.Errorf("new destination may be incomplete: %w", e)
		}
		filename := string(line.ID) + ".json"
		before, e := root.Lstat(filename)
		if e != nil || !before.Mode().IsRegular() {
			return PackReport{}, errors.New("restored object is not a regular file")
		}
		content, e := root.OpenFile(filename, os.O_RDONLY|readFlags, 0)
		if e != nil {
			return PackReport{}, e
		}
		st, se := content.Stat()
		if se != nil || !st.Mode().IsRegular() || !os.SameFile(before, st) || st.Size() != int64(len(line.Node)) {
			content.Close()
			return PackReport{}, errors.New("new destination contains invalid object")
		}
		b, e := io.ReadAll(io.LimitReader(content, maxNodeBytes+1))
		content.Close()
		if e != nil || !bytes.Equal(b, line.Node) {
			return PackReport{}, errors.New("restored object differs from verified bytes")
		}
	}
	st, e := parent.Lstat(name)
	if e != nil || !st.IsDir() || !os.SameFile(created, st) {
		return PackReport{}, errors.New("destination identity changed; no restore completed")
	}
	report := packReport(m, raw)
	if e := ctx.Err(); e != nil {
		return PackReport{}, e
	}
	return report, nil
}
