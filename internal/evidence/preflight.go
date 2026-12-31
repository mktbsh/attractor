package evidence

import (
	"errors"
	"fmt"
	"os"
)

// Reservation checks graph size/depth/count and private writable storage;
// it does not guarantee free disk space remains available after dispatch.
func (s Store) PreflightPut(parents []Digest, maxBytes int) error {
	node := Node{Schema: 1, Kind: "reservation", Parents: parents, Payload: []byte("null")}
	encoded, err := encode(node)
	if err != nil {
		return err
	}
	if maxBytes < len(encoded) || maxBytes > maxNodeBytes {
		return errors.New("invalid evidence reservation")
	}
	if err := s.directory(false); err != nil {
		return err
	}
	const simulated Digest = "reservation-root"
	_, err = traverse(simulated, func(id Digest) (Node, int, error) {
		if id == simulated {
			return node, maxBytes, nil
		}
		return s.read(id)
	})
	if err != nil {
		return err
	}
	return s.probeWritable(maxBytes)
}

// PreflightFanout reserves the worst-case DAG for an attempt -> one or
// more terminal child records -> final report. Each child's other parents
// must already be ancestors of plan; the final report references the attempt
// and every child. This exactly accounts for shared ancestry and longest
// path, rather than adding individual graph stats (which double-counts).
// This method does not publish an evidence object.
func (s Store) PreflightFanout(plan Digest, attemptBytes int, childBytes []int, finalBytes int) error {
	if !valid(plan) || len(childBytes) < 1 || len(childBytes) > 16 {
		return errors.New("invalid fanout reservation")
	}
	sizes := append([]int{attemptBytes, finalBytes}, childBytes...)
	total := 0
	for _, n := range sizes {
		if n < 1 || n > maxNodeBytes {
			return errors.New("invalid fanout node reservation")
		}
		total += n
	}
	if err := s.directory(false); err != nil {
		return err
	}
	type pending struct {
		node Node
		size int
	}
	const attempt Digest = "reservation-attempt"
	const final Digest = "reservation-final"
	makeNode := func(ps []Digest) Node {
		return Node{Schema: 1, Kind: "reservation", Parents: ps, Payload: []byte("null")}
	}
	nodes := map[Digest]pending{attempt: {makeNode([]Digest{plan}), attemptBytes}}
	finalParents := []Digest{attempt}
	for i, b := range childBytes {
		id := Digest(fmt.Sprintf("reservation-child-%d", i))
		nodes[id] = pending{makeNode([]Digest{attempt}), b}
		finalParents = append(finalParents, id)
	}
	nodes[final] = pending{makeNode(finalParents), finalBytes}
	if _, err := traverse(final, func(id Digest) (Node, int, error) {
		if v, ok := nodes[id]; ok {
			return v.node, v.size, nil
		}
		return s.read(id)
	}); err != nil {
		return err
	}
	return s.probeWritable(total)
}

func (s Store) probeWritable(size int) error {
	f, err := os.CreateTemp(s.Dir, ".evidence-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	// Fill in bounded chunks instead of allocating a second complete graph.
	zeros := make([]byte, 64<<10)
	for size > 0 && err == nil {
		n := min(size, len(zeros))
		_, err = f.Write(zeros[:n])
		size -= n
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	link := name + ".link"
	if err = os.Link(name, link); err != nil {
		return err
	}
	if err = os.Remove(link); err != nil {
		return err
	}
	return os.Remove(name)
}
