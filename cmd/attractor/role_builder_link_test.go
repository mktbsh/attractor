package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

func TestHistoricBuilderReceiptCannotBeNewLinkedEvidence(t *testing.T) {
	s := evidence.Store{Dir: filepath.Join("..", "..", "dogfood", "builder", "driver")}
	rid := evidence.Digest("fb8f94fff25f1ad334691f1fe3fd2f35464bd28921998c437145e698992ca193")
	r, g, _, e := inspectBuilder(s, rid)
	if e != nil {
		t.Fatal(e)
	}
	n, e := s.Get(r.View)
	if e != nil {
		t.Fatal(e)
	}
	st, e := loadRoleOpen(s, n.Parents[0], 1)
	if e != nil {
		t.Fatal(e)
	}
	if g.Schema != 1 {
		t.Fatal("expected historical schema-1 fixture")
	}
	sub := rp.Submission{Role: "builder", View: string(r.View), Commit: r.Artifact.Commit, Evidence: string(rid)}
	if _, _, e = boundBuilderReceipt(s, st, sub); e == nil || !strings.Contains(e.Error(), "schema-2") {
		t.Fatal("historical receipt accepted as controller-linked evidence", e)
	}
}
func TestLinkedBuilderReceiptRejectsWrongCandidateAndGrant(t *testing.T) {
	s := evidence.Store{Dir: filepath.Join("..", "..", "dogfood", "artifact-review", "driver")}
	rid := evidence.Digest("9130b4ee791ab76853516ae851cfffb4e650d89e832d7a6752ae1208bf2de8a1")
	r, g, _, e := inspectBuilder(s, rid)
	if e != nil {
		t.Fatal(e)
	}
	n, e := s.Get(g.View)
	if e != nil {
		t.Fatal(e)
	}
	st, e := loadRoleOpen(s, n.Parents[0], 1)
	if e != nil {
		t.Fatal(e)
	}
	sub := rp.Submission{Role: "builder", View: string(r.View), Commit: r.Artifact.Commit, Evidence: string(rid)}
	if _, _, e = boundBuilderReceipt(s, st, sub); e != nil {
		t.Fatal(e)
	}
	for name, edit := range map[string]func(*rp.Submission){
		"wrong view":   func(b *rp.Submission) { b.View = strings.Repeat("a", 64) },
		"wrong commit": func(b *rp.Submission) { b.Commit = strings.Repeat("0", 40) },
		"grant only":   func(b *rp.Submission) { b.Evidence = string(r.Grant) },
		"wrong role":   func(b *rp.Submission) { b.Role = "adversary" },
	} {
		t.Run(name, func(t *testing.T) {
			v := sub
			edit(&v)
			if _, _, e := boundBuilderReceipt(s, st, v); e == nil {
				t.Fatal("invalid controller binding accepted")
			}
		})
	}
}
