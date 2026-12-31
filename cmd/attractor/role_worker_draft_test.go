package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// Run the actual role worker CLI in each text role and compare the resulting
// merged draft to the original manual draft route, including later submission
// identity. The role output is synthetic and never sent to a provider.
func TestWorkerDraftExactRoleProjection(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native role worker requires Linux")
	}
	s := evidence.Store{Dir: t.TempDir()}
	p := fixturePlan(t, s, "worker-draft")
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", p, "", &o)
	for _, role := range []rp.Role{"navigator", "theorist", "foresight"} {
		if role == "theorist" {
			input := filepath.Join(t.TempDir(), "empty.json")
			if e := os.WriteFile(input, []byte(`{"submissions":[]}`), 0600); e != nil {
				t.Fatal(e)
			}
			var a roleAdvance
			perform(t, s, "advance", o.Open, input, &a)
			o.Open = a.Open
		}
		t.Run(string(role), func(t *testing.T) {
			st, e := loadRoleOpen(s, o.Open, 1)
			if e != nil {
				t.Fatal(e)
			}
			v, e := expectedView(st, role)
			if e != nil {
				t.Fatal(e)
			}
			vid, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, v)
			if e != nil {
				t.Fatal(e)
			}
			c := workerCandidate{Schema: 1, View: vid, Role: role, Statement: "Untrusted candidate; operator must review"}
			if role != "navigator" {
				c.Falsifier = "one counterexample"
			}
			if role == "foresight" {
				c.Falsifier = "check:one=fail"
				c.Horizon = "one measured trial"
			}
			b, e := json.Marshal(c)
			if e != nil {
				t.Fatal(e)
			}
			body := []byte("#!/bin/sh\ncat <<'CANDIDATE'\n" + string(b) + "\nCANDIDATE\n")
			path := filepath.Join(t.TempDir(), "worker")
			if e = os.WriteFile(path, body, 0700); e != nil {
				t.Fatal(e)
			}
			g, e := workerCommand(t, s, "worker-grant", "-id", string(vid), "-worker-sha256", workerDigest(body), "-operator", "fixture", "-timeout-seconds", "1", "-output-bytes", "8192", "-allow")
			if e != nil {
				t.Fatal(e)
			}
			r, e := workerCommand(t, s, "worker-run", "-id", g["grant"].(string), "-worker", path, "-allow")
			if e != nil || r["status"] != "completed" {
				t.Fatal(r, e)
			}
			rid := evidence.Digest(r["receipt"].(string))
			n := fileCount(t, s)
			var draft rp.Submission
			perform(t, s, "worker-draft", rid, "", &draft)
			if fileCount(t, s) != n {
				t.Fatal("worker draft mutated store")
			}
			var same rp.Submission
			perform(t, s, "worker-draft", rid, "", &same)
			if !reflect.DeepEqual(draft, same) {
				t.Fatal("not deterministic")
			}
			manual, e := roleSubmissionDraft(s, vid)
			if e != nil {
				t.Fatal(e)
			}
			manual.Statement = c.Statement
			manual.Falsifier = c.Falsifier
			manual.Horizon = c.Horizon
			if role == "foresight" {
				var rec workerReceipt
				if _, e = roleGet(s, rid, "role-worker-receipt", &rec); e != nil {
					t.Fatal(e)
				}
				wrong := c
				wrong.Falsifier = "check:nonexistent=fail"
				raw, e := json.Marshal(wrong)
				if e != nil {
					t.Fatal(e)
				}
				setCandidateBytes(&rec, raw)
				fake, e := rolePut(s, "role-worker-receipt", []evidence.Digest{rec.Grant}, rec)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = workerCommand(t, s, "worker-draft", "-id", string(fake)); e == nil {
					t.Fatal("unfrozen foresight check accepted")
				}
				n = fileCount(t, s)
			}
			if !reflect.DeepEqual(draft, manual) || draft.Reads != nil || draft.Usage != (rp.Usage{}) || draft.State != "draft" {
				t.Fatal("draft accepted authority or differed")
			}
			input := filepath.Join(t.TempDir(), "submission.json")
			encode := func(v any) {
				b, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(input, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			encode(draft)
			if e = roleCall(t, s, "submit", o.Open, input, nil); e == nil || fileCount(t, s) != n {
				t.Fatal("untouched worker draft accepted")
			}
			// Explicit state alone remains contaminated for undisclosed reads.
			incomplete := draft
			incomplete.State = "submitted"
			a, e := assessSubmission(s, st, incomplete)
			if e != nil || a.State != "contaminated" || a.Reason != "unknown-reads" {
				t.Fatal(a, e)
			}
			draft.State = "submitted"
			draft.Reads = v.Allowed
			manual.State = "submitted"
			manual.Reads = v.Allowed
			// Usage is deliberately unknown for both deterministic routes.
			encode(manual)
			var old map[string]any
			perform(t, s, "submit", o.Open, input, &old)
			encode(draft)
			var projected map[string]any
			perform(t, s, "submit", o.Open, input, &projected)
			if !reflect.DeepEqual(old, projected) {
				t.Fatal("completed declaration differs", old, projected)
			}
			if projected["assessment"].(map[string]any)["budget"] != "unknown" {
				t.Fatal(projected)
			}
		})
	}
}

// Rehashed internally malformed outputs from a valid receipt, including
// foreign assignment, misshapen/overstepping JSON and partial failures,
// must not become drafts. This tests the saved-claim parser, not auth.
func TestWorkerDraftRejectsUntrustedPayloads(t *testing.T) {
	s, view := workerFixture(t)
	body := []byte(`{"schema":1,"view":"` + string(view) + `","role":"navigator","statement":"candidate","falsifier":"","horizon":""}`)
	g := workerGrant{View: view, WorkerSHA256: strings.Repeat("a", 64), TimeoutSeconds: 1, OutputBytes: 8192, Operator: "fixture", Isolation: "none-trusted-local"}
	brief, e := workerBrief(s, view, 1)
	if e != nil {
		t.Fatal(e)
	}
	g.BriefSHA256 = workerDigest(brief)
	grant, e := rolePut(s, "role-worker-grant", []evidence.Digest{view}, g)
	if e != nil {
		t.Fatal(e)
	}
	r := workerReceipt{Grant: grant, View: view, WorkerSHA256: g.WorkerSHA256, BriefSHA256: g.BriefSHA256, Started: "2026-12-31T00:00:00Z", Finished: "2026-12-31T00:00:01Z", RunNonce: strings.Repeat("1", 32), Status: "completed", ExitCode: 0, Isolation: g.Isolation}
	tests := map[string][]byte{
		"foreign-view":        bytes.Replace(body, []byte(view), []byte(strings.Repeat("b", 64)), 1),
		"foreign-role":        bytes.Replace(body, []byte("navigator"), []byte("theorist"), 1),
		"forbidden-field":     append(bytes.Clone(body[:len(body)-1]), []byte(`,"state":"submitted"}`)...),
		"duplicate-key":       append(bytes.Clone(body[:len(body)-1]), []byte(`,"statement":"private-secret-marker"}`)...),
		"missing-field":       bytes.Replace(body, []byte(`,"horizon":""`), nil, 1),
		"null-field":          bytes.Replace(body, []byte(`"horizon":""`), []byte(`"horizon":null`), 1),
		"wrong-schema":        bytes.Replace(body, []byte(`"schema":1`), []byte(`"schema":2`), 1),
		"non-json":            []byte("private-secret-marker"),
		"extra-json":          append(bytes.Clone(body), []byte(" {}")...),
		"invalid-kind-field":  append(bytes.Clone(body[:len(body)-1]), []byte(`,"kind":"frame"}`)...),
		"empty-claim":         bytes.Replace(body, []byte("candidate"), []byte(" "), 1),
		"overlong":            bytes.Replace(body, []byte("candidate"), []byte(strings.Repeat("x", 4097)), 1),
		"forbidden-falsifier": bytes.Replace(body, []byte(`"falsifier":""`), []byte(`"falsifier":"check:one=pass"`), 1),
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			rr := r
			setCandidateBytes(&rr, raw)
			rid, e := rolePut(s, "role-worker-receipt", []evidence.Digest{grant}, rr)
			if e != nil {
				t.Fatal(e)
			}
			n := fileCount(t, s)
			_, e = workerCommand(t, s, "worker-draft", "-id", string(rid))
			if e == nil || strings.Contains(e.Error(), "private-secret-marker") || fileCount(t, s) != n {
				t.Fatal("invalid candidate accepted or leaked", e)
			}
		})
	}
	setCandidateBytes(&r, body)
	r.Status = "unknown"
	r.Reason = "process-error"
	r.ExitCode = 7
	rid, e := rolePut(s, "role-worker-receipt", []evidence.Digest{grant}, r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = workerCommand(t, s, "worker-draft", "-id", string(rid)); e == nil {
		t.Fatal("failed execution became a draft")
	}
	if _, e = workerCommand(t, s, "worker-draft", "-id", string(view)); e == nil {
		t.Fatal("view instead of receipt accepted")
	}
}
func setCandidateBytes(r *workerReceipt, raw []byte) {
	r.StdoutBase64 = base64.StdEncoding.EncodeToString(raw)
	r.StdoutSHA256 = workerDigest(raw)
	r.StdoutBytes = len(raw)
}
