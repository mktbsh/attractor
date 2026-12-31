// Package memory stores human-reviewed notes, not facts. A selected approval
// identifies what an operator chose to retain, including limitations, even
// when the linked experiment was refuted or inconclusive. No "latest" pointer,
// identity authentication, new experiment execution, or automatic promotion.
package memory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mktbsh/attractor/internal/concept"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/experiment"
)

type Entry struct {
	ID          string `json:"id"`
	Version     int    `json:"version"`
	Scope       string `json:"scope"`
	Statement   string `json:"statement"`
	Limitations string `json:"limitations"`
}

type Proposal struct {
	Entry     Entry           `json:"entry"`
	Evidence  evidence.Digest `json:"evidence"`
	Concept   evidence.Digest `json:"concept"`
	Previous  evidence.Digest `json:"previous"`
	Author    string          `json:"author"`
	Rationale string          `json:"rationale"`
}

type Approval struct {
	Proposal evidence.Digest `json:"proposal"`
	Operator string          `json:"operator"`
	Decision string          `json:"decision"`
}

const (
	proposalKind = "memory-proposal"
	approvalKind = "memory-approval"
	approved     = "approved"
)

var slug = regexp.MustCompile("^[a-z][a-z0-9]*(-[a-z0-9]+)*$")

func text(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

// Wire order: optional previous approval, required result, optional concept
// approval. Empty digests have no edge but are explicit fields in the payload.
func parents(p Proposal) []evidence.Digest {
	var ids []evidence.Digest
	if p.Previous != "" {
		ids = append(ids, p.Previous)
	}
	ids = append(ids, p.Evidence)
	if p.Concept != "" {
		ids = append(ids, p.Concept)
	}
	return ids
}

func put(s evidence.Store, kind string, edges []evidence.Digest, v any) (evidence.Digest, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return s.Put(evidence.Node{Schema: 1, Kind: kind, Parents: edges, Payload: raw})
}

// Store.Get checks the canonical envelope. Re-encode the typed payload with
// sorted keys and exact integers to also reject ignored/case-folded fields,
// nulls and missing fields (including the optional links).
func read(s evidence.Store, id evidence.Digest, kind string, out any) ([]evidence.Digest, error) {
	n, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if n.Kind != kind {
		return nil, fmt.Errorf("expected %s, got %s", kind, n.Kind)
	}
	if err = json.Unmarshal(n.Payload, out); err != nil {
		return nil, err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var sorted any
	if err = d.Decode(&sorted); err != nil {
		return nil, err
	}
	b, err = json.Marshal(sorted)
	if err != nil || !bytes.Equal(b, n.Payload) {
		return nil, fmt.Errorf("invalid typed %s payload", kind)
	}
	return n.Parents, nil
}

func readProposal(s evidence.Store, id evidence.Digest) (Proposal, error) {
	var p Proposal
	edges, err := read(s, id, proposalKind, &p)
	if err != nil {
		return Proposal{}, err
	}
	if !slices.Equal(edges, parents(p)) {
		return Proposal{}, errors.New("memory proposal parents do not match payload")
	}
	return p, nil
}

func review(author, operator string) error {
	if !text(operator, 256) || strings.EqualFold(strings.TrimSpace(operator), strings.TrimSpace(author)) {
		return errors.New("separate, nonblank operator label required")
	}
	return nil
}

func readApproved(s evidence.Store, id evidence.Digest) (Proposal, error) {
	var a Approval
	edges, err := read(s, id, approvalKind, &a)
	if err != nil {
		return Proposal{}, err
	}
	if a.Decision != approved || !slices.Equal(edges, []evidence.Digest{a.Proposal}) {
		return Proposal{}, errors.New("invalid memory approval decision or parent")
	}
	p, err := readProposal(s, a.Proposal)
	if err != nil {
		return Proposal{}, err
	}
	return p, review(p.Author, a.Operator)
}

// verifyChain checks the selected typed history only after its stored ancestry
// has passed Store.Verify's depth, node and byte bounds. Cache shared sources
// for this call only; a later call verifies disk contents again.
func verifyChain(s evidence.Store, p Proposal) error {
	resultScopes := make(map[evidence.Digest]string)
	conceptScopes := make(map[evidence.Digest]string)
	for {
		e := p.Entry
		if len(e.ID) > 64 || !slug.MatchString(e.ID) || e.Version < 1 {
			return errors.New("invalid memory ID or version")
		}
		if !text(e.Statement, 4096) || !text(e.Limitations, 4096) || !text(p.Rationale, 4096) || !text(p.Author, 256) {
			return errors.New("memory needs bounded nonblank statement, limitations, rationale and author")
		}
		scope, seen := resultScopes[p.Evidence]
		if !seen {
			r, err := experiment.Verify(s, p.Evidence)
			if err != nil {
				return fmt.Errorf("memory result: %w", err)
			}
			scope = "contract:" + string(r.Contract)
			resultScopes[p.Evidence] = scope
		}
		if e.Scope != scope {
			return errors.New("memory scope does not match verified experiment contract")
		}
		if p.Concept != "" {
			cs, seen := conceptScopes[p.Concept]
			if !seen {
				c, err := concept.Resolve(s, p.Concept)
				if err != nil {
					return fmt.Errorf("memory concept: %w", err)
				}
				cs = c.Scope
				conceptScopes[p.Concept] = cs
			}
			if cs != scope {
				return errors.New("memory scope does not match approved concept")
			}
		}
		if p.Previous == "" {
			if e.Version != 1 {
				return errors.New("initial memory version must be one")
			}
			return nil
		}
		prev, err := readApproved(s, p.Previous)
		if err != nil {
			return fmt.Errorf("previous memory: %w", err)
		}
		if e.Version <= 1 || prev.Entry.Version != e.Version-1 || prev.Entry.ID != e.ID || prev.Entry.Scope != e.Scope {
			return errors.New("memory predecessor must have the same ID and scope at the preceding version")
		}
		p = prev
	}
}

// Propose creates a pending entry. Supersession is explicit; independent
// proposals may branch from one approved version without overwriting it.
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

// Approve records the explicit reviewer's label, not proof of their identity.
func Approve(s evidence.Store, id evidence.Digest, operator string, explicit bool) (evidence.Digest, error) {
	if !explicit {
		return "", errors.New("explicit memory approval required")
	}
	if _, err := s.Verify(id); err != nil {
		return "", err
	}
	p, err := readProposal(s, id)
	if err != nil {
		return "", err
	}
	if err = review(p.Author, operator); err != nil {
		return "", err
	}
	if err = verifyChain(s, p); err != nil {
		return "", err
	}
	return put(s, approvalKind, []evidence.Digest{id}, Approval{Proposal: id, Operator: operator, Decision: approved})
}

// Resolve reads a human-reviewed note at the exact approval digest. It
// verifies typed provenance without interpreting the statement as true.
func Resolve(s evidence.Store, id evidence.Digest) (Entry, error) {
	if _, err := s.Verify(id); err != nil {
		return Entry{}, err
	}
	p, err := readApproved(s, id)
	if err != nil {
		return Entry{}, err
	}
	if err = verifyChain(s, p); err != nil {
		return Entry{}, err
	}
	return p.Entry, nil
}
