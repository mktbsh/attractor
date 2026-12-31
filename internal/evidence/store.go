// Package evidence stores content-addressed provenance nodes in a trusted local
// directory. A digest authenticates exact bytes relative to a known root; it is
// not a signature, clock, proof of authorship, or proof that a claim is true.
// Keep the store's directory and its ancestors under operator control. Deletion
// and replacement of the root presented for verification are outside this model.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type Store struct{ Dir string }
type Digest string
type Node struct {
	Schema  int             `json:"schema"`
	Kind    string          `json:"kind"`
	Parents []Digest        `json:"parents"`
	Payload json.RawMessage `json:"payload"`
}

const (
	maxNodeBytes  = 1 << 20
	maxParents    = 128
	maxDepth      = 128 // nodes on any root-to-leaf path, including the root
	maxNodes      = 2048
	maxGraphBytes = 64 << 20
)

func valid(id Digest) bool {
	if len(id) != 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func sum(b []byte) Digest { h := sha256.Sum256(b); return Digest(hex.EncodeToString(h[:])) }

func encode(n Node) ([]byte, error) {
	if n.Schema != 1 || strings.TrimSpace(n.Kind) == "" || len(n.Kind) > 256 || !utf8.ValidString(n.Kind) {
		return nil, errors.New("invalid evidence schema or kind")
	}
	if len(n.Parents) > maxParents {
		return nil, errors.New("too many evidence parents")
	}
	if n.Parents == nil {
		n.Parents = []Digest{}
	}
	seen := make(map[Digest]bool, len(n.Parents))
	for _, id := range n.Parents {
		if !valid(id) || seen[id] {
			return nil, errors.New("invalid or duplicate evidence parent")
		}
		seen[id] = true
	}
	p, err := canonicalPayload(n.Payload)
	if err != nil {
		return nil, fmt.Errorf("evidence payload: %w", err)
	}
	n.Payload = p
	b, err := json.Marshal(n)
	if err == nil && len(b) > maxNodeBytes {
		return nil, errors.New("evidence node too large")
	}
	return b, err
}

func (s Store) directory(create bool) error {
	if s.Dir == "" {
		return errors.New("empty evidence directory")
	}
	if create {
		if err := os.MkdirAll(s.Dir, 0700); err != nil {
			return err
		}
	}
	st, err := os.Lstat(filepath.Clean(s.Dir))
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("evidence store is not a real directory")
	}
	return nil
}

func (s Store) path(id Digest) string { return filepath.Join(s.Dir, string(id)+".json") }

// Put validates the node and its complete ancestry before publishing it. A hard
// link from a fully written temporary file provides atomic create-if-absent;
// failure never replaces a conflicting or corrupt destination.
func (s Store) Put(n Node) (Digest, error) {
	b, err := encode(n)
	if err != nil {
		return "", err
	}
	id := sum(b)
	if err = s.directory(true); err != nil {
		return "", err
	}
	_, err = traverse(id, func(cur Digest) (Node, int, error) {
		if cur == id {
			return n, len(b), nil
		}
		return s.read(cur)
	})
	if err != nil {
		return "", err
	}
	if _, _, e := s.read(id); e == nil {
		return id, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return "", e
	}
	tmp, err := os.CreateTemp(s.Dir, ".evidence-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if err = os.Link(name, s.path(id)); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		// Another writer won. Accept only the same verified bytes.
		if _, _, err = s.read(id); err != nil {
			return "", err
		}
	}
	return id, nil
}

// Get checks a single object's digest, schema and canonical representation.
// Use Verify to also establish the presence and integrity of its ancestors.
func (s Store) Get(id Digest) (Node, error) {
	if err := s.directory(false); err != nil {
		return Node{}, err
	}
	n, _, err := s.read(id)
	return n, err
}

func (s Store) read(id Digest) (Node, int, error) {
	if !valid(id) {
		return Node{}, 0, errors.New("invalid evidence digest")
	}
	path := s.path(id)
	st, err := os.Lstat(path)
	if err != nil {
		return Node{}, 0, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxNodeBytes {
		return Node{}, 0, errors.New("evidence object is not a bounded regular file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|readFlags, 0)
	if err != nil {
		return Node{}, 0, err
	}
	defer f.Close()
	real, err := f.Stat()
	if err != nil {
		return Node{}, 0, err
	}
	if !real.Mode().IsRegular() || !os.SameFile(st, real) {
		return Node{}, 0, errors.New("evidence object changed before opening")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxNodeBytes+1))
	if err != nil {
		return Node{}, 0, err
	}
	if len(b) > maxNodeBytes || sum(b) != id {
		return Node{}, 0, fmt.Errorf("evidence digest mismatch or oversized object: %s", id)
	}
	var n Node
	if err = json.Unmarshal(b, &n); err != nil {
		return Node{}, 0, err
	}
	canon, err := encode(n)
	if err != nil {
		return Node{}, 0, err
	}
	// Exact comparison also rules out unknown, missing, duplicate and differently
	// cased envelope fields, even when encoding/json would accept them.
	if !bytes.Equal(b, canon) {
		return Node{}, 0, errors.New("noncanonical evidence object")
	}
	return n, len(b), nil
}

// Verify returns a deterministic parent-first traversal, visiting a shared
// ancestor once. Parent array order is significant and preserved.
func (s Store) Verify(id Digest) ([]Digest, error) {
	if !valid(id) {
		return nil, errors.New("invalid evidence digest")
	}
	if err := s.directory(false); err != nil {
		return nil, err
	}
	return traverse(id, s.read)
}

func traverse(root Digest, read func(Digest) (Node, int, error)) ([]Digest, error) {
	// A positive height certifies a completed subtree, zero means active.
	heights := map[Digest]int{}
	var order []Digest
	var total int
	var visit func(Digest, int) (int, error)
	visit = func(id Digest, depth int) (int, error) {
		if depth > maxDepth {
			return 0, errors.New("evidence graph too deep")
		}
		if h, ok := heights[id]; ok {
			if h == 0 {
				return 0, errors.New("evidence graph cycle")
			}
			if depth+h-1 > maxDepth {
				return 0, errors.New("evidence graph too deep")
			}
			return h, nil
		}
		if len(heights) >= maxNodes {
			return 0, errors.New("too many evidence nodes")
		}
		heights[id] = 0
		n, size, err := read(id)
		if err != nil {
			return 0, fmt.Errorf("evidence %s: %w", id, err)
		}
		total += size
		if total > maxGraphBytes {
			return 0, errors.New("evidence graph too large")
		}
		height := 1
		for _, p := range n.Parents {
			h, err := visit(p, depth+1)
			if err != nil {
				return 0, err
			}
			if h+1 > height {
				height = h + 1
			}
		}
		heights[id] = height
		order = append(order, id)
		return height, nil
	}
	if _, err := visit(root, 1); err != nil {
		return nil, err
	}
	return order, nil
}

// GraphStats returns exact canonical byte usage for a verified trusted graph.
// It performs only bounded evidence reads.
func (s Store) GraphStats(id Digest) (int, int, error) {
	graph, e := s.Verify(id)
	if e != nil {
		return 0, 0, e
	}
	total := 0
	for _, ref := range graph {
		_, size, e := s.read(ref)
		if e != nil {
			return 0, 0, e
		}
		total += size
	}
	return len(graph), total, nil
}
