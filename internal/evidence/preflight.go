package evidence

import "errors"

// PreflightPut reserves a conservative bound for a new node and all of its
// existing parents without publishing anything. The caller still uses Put
// after execution; arbitrary concurrent deletion or mutation of a trusted
// store is outside this model.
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
	return err
}
