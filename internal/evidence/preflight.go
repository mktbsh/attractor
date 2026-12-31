package evidence

import (
	"errors"
	"os"
)

// PreflightPut reserves a conservative bound for a new node and all of its
// existing parents without publishing a node. Also exercise the same
// private file/link operation used by Put, so read-only storage, missing
// hard-link support and immediately apparent capacity failures stop execution.
// This is not a reservation of disk space: subsequent failures or concurrent
// mutation of the trusted store can still prevent recording.
func (s Store) PreflightPut(parents []Digest, maxBytes int) error {
	if maxBytes < 1 || maxBytes > maxNodeBytes || len(parents) > maxParents {
		return errors.New("invalid evidence reservation")
	}
	node := Node{Schema: 1, Kind: "reservation", Parents: parents, Payload: []byte("null")}
	encoded, err := encode(node)
	if err != nil {
		return err
	}
	if maxBytes < len(encoded) {
		return errors.New("evidence reservation smaller than node framing")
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
	f, err := os.CreateTemp(s.Dir, ".evidence-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(make([]byte, maxBytes))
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
