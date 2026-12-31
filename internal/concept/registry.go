package concept

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
)

type Proposal struct {
	Concept   Concept         `json:"concept"`
	Evidence  evidence.Digest `json:"evidence"`
	Previous  evidence.Digest `json:"previous,omitempty"`
	Rationale string          `json:"rationale"`
}

type Approval struct {
	Proposal evidence.Digest `json:"proposal"`
	Operator string          `json:"operator"`
	Decision string          `json:"decision"`
}

const (
	proposalKind = "concept-proposal"
	approvalKind = "concept-approval"
	approved     = "approved"
)

func parents(p Proposal) []evidence.Digest {
	if p.Previous != "" {
		return []evidence.Digest{p.Previous, p.Evidence}
	}
	return []evidence.Digest{p.Evidence}
}

func put(s evidence.Store, kind string, parents []evidence.Digest, value any) (evidence.Digest, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return s.Put(evidence.Node{Schema: 1, Kind: kind, Parents: parents, Payload: b})
}

// Store.Get returns canonical payloads with sorted object keys. Round-trip
// through the known schema, sorting the keys again but preserving integers;
// reject case-folded/missing/extra fields, nulls and extraneous empty operands.
func get(s evidence.Store, id evidence.Digest, kind string, out any) (evidence.Node, error) {
	n, err := s.Get(id)
	if err != nil {
		return n, err
	}
	if n.Kind != kind {
		return n, fmt.Errorf("expected %s evidence", kind)
	}
	if err := json.Unmarshal(n.Payload, out); err != nil {
		return n, err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return n, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var normalized any
	if err := d.Decode(&normalized); err != nil {
		return n, err
	}
	b, err = json.Marshal(normalized)
	if err != nil || !bytes.Equal(b, n.Payload) {
		return n, errors.New("invalid typed concept record shape")
	}
	return n, nil
}

func readApproval(s evidence.Store, id evidence.Digest) (Approval, error) {
	var a Approval
	n, err := get(s, id, approvalKind, &a)
	if err != nil {
		return a, err
	}
	if !nonblank(a.Operator, 256) || a.Decision != approved || !slices.Equal(n.Parents, []evidence.Digest{a.Proposal}) {
		return a, errors.New("invalid approval decision, operator or parent")
	}
	return a, nil
}

func readProposal(s evidence.Store, id evidence.Digest) (Proposal, error) {
	var p Proposal
	n, err := get(s, id, proposalKind, &p)
	if err != nil {
		return p, err
	}
	if !slices.Equal(n.Parents, parents(p)) {
		return p, errors.New("proposal parents differ from payload")
	}
	return p, nil
}

// verifyChain walks a single selected history. The caller verifies the stored
// root's graph first, bounding the walk by the store's depth/size limits.
func verifyChain(s evidence.Store, p Proposal) error {
	checked := map[evidence.Digest]evidence.Digest{}
	for {
		if err := p.Concept.Validate(); err != nil {
			return err
		}
		if !nonblank(p.Rationale, 4096) {
			return errors.New("invalid proposal rationale")
		}
		scope, ok := checked[p.Evidence]
		if !ok {
			r, err := experiment.Verify(s, p.Evidence)
			if err != nil {
				return fmt.Errorf("proposal result: %w", err)
			}
			scope = r.Contract
			checked[p.Evidence] = scope
		}
		if p.Concept.Scope != "contract:"+string(scope) {
			return errors.New("proposal scope does not match verified evidence contract")
		}
		if p.Previous == "" {
			if p.Concept.Version != 1 {
				return errors.New("initial proposal must be version 1")
			}
			return nil
		}
		if p.Concept.Version <= 1 {
			return errors.New("initial version cannot have a predecessor")
		}
		a, err := readApproval(s, p.Previous)
		if err != nil {
			return err
		}
		prev, err := readProposal(s, a.Proposal)
		if err != nil {
			return err
		}
		if prev.Concept.ID != p.Concept.ID || prev.Concept.Version != p.Concept.Version-1 {
			return errors.New("previous approval must resolve to the same ID at the preceding version")
		}
		p = prev
	}
}

// Propose saves a pending immutable proposal. Its Evidence must be a verified
// experiment result, not just any node labeled "result". Concept.Scope records
// exactly the verified result's experiment contract; applicability still
// determines whether its observations support the predicate. A result with unknown outcomes is not proof.
func Propose(s evidence.Store, p Proposal) (evidence.Digest, error) {
	if p.Previous != "" {
		if _, err := s.Verify(p.Previous); err != nil {
			return "", err
		}
	}
	if err := verifyChain(s, p); err != nil {
		return "", err
	}
	return put(s, proposalKind, parents(p), p)
}

// Approve records the caller's explicit choice of proposal and operator
// label. It neither authenticates a person nor endorses a predicate as true.
func Approve(s evidence.Store, pid evidence.Digest, operator string, explicit bool) (evidence.Digest, error) {
	if !explicit || !nonblank(operator, 256) {
		return "", errors.New("explicit operator approval required")
	}
	if _, err := s.Verify(pid); err != nil {
		return "", err
	}
	p, err := readProposal(s, pid)
	if err != nil {
		return "", err
	}
	if err := verifyChain(s, p); err != nil {
		return "", err
	}
	return put(s, approvalKind, []evidence.Digest{pid}, Approval{Proposal: pid, Operator: operator, Decision: approved})
}

// Resolve verifies an explicitly chosen approval digest and its typed ancestry.
// No mutable 'latest' is read or written; a new branch cannot change an old
// resolution. Verification proves integrity of saved claims, not their truth.
func Resolve(s evidence.Store, active evidence.Digest) (Concept, error) {
	if _, err := s.Verify(active); err != nil {
		return Concept{}, err
	}
	a, err := readApproval(s, active)
	if err != nil {
		return Concept{}, err
	}
	p, err := readProposal(s, a.Proposal)
	if err != nil {
		return Concept{}, err
	}
	if err := verifyChain(s, p); err != nil {
		return Concept{}, err
	}
	return p.Concept, nil
}
