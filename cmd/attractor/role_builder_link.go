package main

import (
	"errors"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// A quarantined declaration cannot link unrelated output evidence into the
// selected stage graph. Legacy commit-only Builder submissions are unchanged.
func linkedRoleEvidence(a rp.Assessment, sub rp.Submission) bool {
	return eligible(a) && (sub.Role == "verifier" || sub.Role == "builder" && sub.Evidence != "")
}

// Verify only the exact saved structured controller receipt, not authorship
// or original Git object availability. The actual submit path separately
// runs the read-only VerifyBuilderCommit against the operator's imported
// candidate. inspectBuilder checks the entire grant/view chain and bundle
// structure, not trusting receipt filenames or a worker's own assertion.
func boundBuilderReceipt(s evidence.Store, st roleState, sub rp.Submission) (builderReceipt, builderGrant, error) {
	var r builderReceipt
	var g builderGrant
	if _, e := s.Verify(evidence.Digest(sub.Evidence)); e != nil {
		return r, g, e
	}
	r, g, _, e := inspectBuilder(s, evidence.Digest(sub.Evidence))
	if e != nil {
		return r, g, e
	}
	if sub.Role != "builder" || g.Schema != 2 || r.View != evidence.Digest(sub.View) || g.View != r.View || g.Base != st.Plan.Base || r.Status != "candidate-recorded" || r.Artifact == nil || r.Artifact.Commit != sub.Commit {
		return r, g, errors.New("Builder evidence requires a successful schema-2 controller receipt from this exact view and candidate")
	}
	return r, g, nil
}

func selectedBuilderTree(s evidence.Store, st roleState) (string, error) {
	b := st.Submissions["builder"]
	if b.Evidence == "" {
		return "", nil // legacy manual submission: no controller tree claim
	}
	r, _, e := boundBuilderReceipt(s, st, b)
	if e != nil {
		return "", e
	}
	return r.Artifact.Tree, nil
}
