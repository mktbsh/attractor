package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// Builder grants are separate from text and batch workers: exact selected
// Builder projection, original commit/tree, explicit allowed regular paths,
// and executable/budget. There is no implicit execution or adoption.
type builderGrant struct {
	Schema         int             `json:"schema"`
	View           evidence.Digest `json:"view"`
	Base           string          `json:"base"`
	BaseTree       string          `json:"base_tree"`
	Paths          []string        `json:"paths"`
	WorkerSHA256   string          `json:"worker_sha256"`
	BriefSHA256    string          `json:"brief_sha256"`
	Operator       string          `json:"operator"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	OutputBytes    int             `json:"output_bytes"`
	Isolation      string          `json:"isolation"`
}
type builderBrief struct {
	RoleBrief roleBrief `json:"role_brief"`
	BaseTree  string    `json:"base_tree"`
	Paths     []string  `json:"paths"`
	Delivery  string    `json:"delivery"`
}
type builderReceipt struct {
	Grant         evidence.Digest          `json:"grant"`
	View          evidence.Digest          `json:"view"`
	Started       string                   `json:"started_at"`
	Finished      string                   `json:"finished_at"`
	Nonce         string                   `json:"nonce"`
	Status        string                   `json:"status"`
	Reason        string                   `json:"reason"`
	ProcessStatus string                   `json:"process_status"`
	ProcessReason string                   `json:"process_reason"`
	ExitCode      int                      `json:"exit_code"`
	StdoutSHA256  string                   `json:"stdout_sha256"`
	StdoutBytes   int                      `json:"stdout_bytes"`
	StderrBytes   int                      `json:"stderr_bytes"`
	Artifact      *harness.BuilderArtifact `json:"artifact"`
	Isolation     string                   `json:"isolation"`
	Usage         rp.Usage                 `json:"usage"`
}

const builderIsolation = "none-trusted-local-artifact"

func builderViewBrief(s evidence.Store, g builderGrant) ([]byte, error) {
	var v rp.View
	n, e := roleGet(s, g.View, "role-view", &v)
	if e != nil {
		return nil, e
	}
	if len(n.Parents) != 1 || v.Assignment.Role != "builder" || g.TimeoutSeconds > v.Assignment.Budget.Seconds {
		return nil, errors.New("requires exact Builder view and bounded role budget")
	}
	st, e := loadRoleOpen(s, n.Parents[0], 1)
	if e != nil {
		return nil, e
	}
	expected, e := expectedView(st, "builder")
	if e != nil {
		return nil, e
	}
	if !reflect.DeepEqual(v, expected) || st.Plan.Base != g.Base {
		return nil, errors.New("builder view or base differs from selected stage")
	}
	brief, e := makeRoleBrief(s, st, g.View, v)
	if e != nil {
		return nil, e
	}
	brief.Delivery = "Edit only explicitly allowed existing regular files in the private repository. Leave file modes unchanged; do not create or remove paths. Do not commit, submit, review or approve. The controller creates a candidate from the verified output tree."
	delivery := "Return no authority-bearing declaration; stdout/stderr retained only as bounded metadata. Worker HEAD is a synthetic parentless commit of the approved tree, not the original source commit; the controller retains exact source metadata and does not read worker Git state."
	if g.Schema == 1 {
		delivery = "Return no authority-bearing declaration; stdout/stderr retained only as bounded metadata. Controller does not read worker Git state."
	}
	b, e := json.Marshal(builderBrief{RoleBrief: brief, BaseTree: g.BaseTree, Paths: g.Paths, Delivery: delivery})
	if e != nil || len(b) > 1<<20 {
		return nil, errors.New("builder projection exceeds bounds")
	}
	return b, nil
}
func readBuilderGrant(s evidence.Store, id evidence.Digest) (builderGrant, []byte, error) {
	var g builderGrant
	n, e := roleGet(s, id, "role-builder-grant", &g)
	if e != nil {
		return g, nil, e
	}
	if (g.Schema != 1 && g.Schema != 2) || !slices.Equal(n.Parents, []evidence.Digest{g.View}) || g.Isolation != builderIsolation || !workerHashRE.MatchString(g.WorkerSHA256) || !workerHashRE.MatchString(g.BriefSHA256) || strings.TrimSpace(g.Operator) == "" || len(g.Operator) > 128 || g.TimeoutSeconds < 1 || g.TimeoutSeconds > 60 || g.OutputBytes < 1 || g.OutputBytes > 64<<10 {
		return g, nil, errors.New("invalid artifact grant")
	}
	if !(len(g.Base) == 40 || len(g.Base) == 64) || len(g.BaseTree) != len(g.Base) {
		return g, nil, errors.New("invalid frozen Git identity")
	}
	for _, x := range []string{g.Base, g.BaseTree} {
		d, e := hex.DecodeString(x)
		if e != nil || hex.EncodeToString(d) != x {
			return g, nil, errors.New("invalid frozen Git identity")
		}
	}
	if e = harness.ValidateBuilderPaths(g.Paths); e != nil {
		return g, nil, e
	}
	b, e := builderViewBrief(s, g)
	if e != nil {
		return g, nil, e
	}
	if workerDigest(b) != g.BriefSHA256 {
		return g, nil, errors.New("builder grant projection digest mismatch")
	}
	return g, b, nil
}

func inspectBuilder(s evidence.Store, id evidence.Digest) (builderReceipt, builderGrant, []byte, error) {
	var r builderReceipt
	var g builderGrant
	n, e := roleGet(s, id, "role-builder-receipt", &r)
	if e != nil {
		return r, g, nil, e
	}
	g, _, e = readBuilderGrant(s, r.Grant)
	if e != nil {
		return r, g, nil, e
	}
	nonce, ne := hex.DecodeString(r.Nonce)
	start, se := time.Parse(time.RFC3339Nano, r.Started)
	end, ee := time.Parse(time.RFC3339Nano, r.Finished)
	if !slices.Equal(n.Parents, []evidence.Digest{r.Grant}) || r.View != g.View || r.Isolation != builderIsolation || r.Usage != (rp.Usage{}) || ne != nil || len(nonce) != 16 || hex.EncodeToString(nonce) != r.Nonce || se != nil || ee != nil || end.Before(start) || r.StdoutBytes < 0 || r.StdoutBytes > g.OutputBytes || r.StderrBytes < 0 || r.StderrBytes > g.OutputBytes-r.StdoutBytes || !workerHashRE.MatchString(r.StdoutSHA256) || (r.StdoutBytes == 0 && r.StdoutSHA256 != workerDigest(nil)) {
		return r, g, nil, errors.New("invalid artifact receipt provenance or output limits")
	}
	if r.ProcessStatus == "completed" {
		if r.ProcessReason != "" || r.ExitCode != 0 {
			return r, g, nil, errors.New("invalid successful worker exit")
		}
	} else if r.ProcessStatus == "unknown" {
		switch r.ProcessReason {
		case "setup-error":
			if r.ExitCode != -1 || r.StdoutBytes != 0 || r.StderrBytes != 0 {
				return r, g, nil, errors.New("invalid setup failure")
			}
		case "deadline-or-cancel":
			if r.ExitCode != -1 {
				return r, g, nil, errors.New("invalid worker cancellation")
			}
		case "output-limit":
			if r.ExitCode != -1 || r.StdoutBytes+r.StderrBytes != g.OutputBytes {
				return r, g, nil, errors.New("invalid worker output cutoff")
			}
		case "process-error":
			if r.ExitCode == 0 || r.ExitCode < -1 || r.ExitCode > 255 {
				return r, g, nil, errors.New("invalid worker exit")
			}
		default:
			return r, g, nil, errors.New("invalid worker status")
		}
	} else {
		return r, g, nil, errors.New("invalid worker status")
	}
	if r.Status == "candidate-recorded" {
		if r.Reason != "" || r.Artifact == nil || r.ProcessStatus != "completed" {
			return r, g, nil, errors.New("invalid candidate-recorded claim")
		}
		raw, e := harness.VerifyBuilderArtifact(*r.Artifact, g.Base, g.BaseTree, g.Paths)
		if e != nil {
			return r, g, nil, e
		}
		if g.Schema == 2 {
			header, _, _ := bytes.Cut(raw, []byte("\n\n"))
			if !slices.Contains(strings.Split(string(header), "\n"), "-"+g.Base+" Attractor approved prerequisite") {
				return r, g, nil, errors.New("builder bundle prerequisite description is not normalized")
			}
		}
		return r, g, raw, nil
	}
	if r.Status != "unknown" || r.Artifact != nil {
		return r, g, nil, errors.New("invalid failed artifact result")
	}
	if r.ProcessStatus == "unknown" {
		if r.Reason != "worker-"+r.ProcessReason {
			return r, g, nil, errors.New("unknown worker cannot yield artifact")
		}
	} else {
		switch r.Reason {
		case "invalid-artifact", "artifact-limit", "artifact-limit-or-export-error", "artifact-setup-error":
		default:
			return r, g, nil, errors.New("invalid artifact failure")
		}
	}
	return r, g, nil, nil
}

func builderMetadata(id evidence.Digest, r builderReceipt, g builderGrant) map[string]any {
	meta := map[string]any{"builder_receipt": id, "grant": r.Grant, "view": r.View, "base": g.Base, "base_tree": g.BaseTree, "worker_sha256": g.WorkerSHA256, "brief_sha256": g.BriefSHA256, "status": r.Status, "reason": r.Reason, "process_status": r.ProcessStatus, "process_reason": r.ProcessReason, "stdout_bytes": r.StdoutBytes, "stderr_bytes": r.StderrBytes, "stdout_sha256": r.StdoutSHA256, "exit_code": r.ExitCode, "isolation": r.Isolation, "assessment": "not-submitted", "integrity": "verified-saved-claims", "usage": r.Usage}
	if a := r.Artifact; a != nil {
		meta["candidate_commit"] = a.Commit
		meta["candidate_tree"] = a.Tree
		meta["parent"] = a.Parent
		meta["bundle_bytes"] = a.BundleBytes
		meta["bundle_sha256"] = a.BundleSHA256
		meta["changed_files"] = len(a.Changes)
		meta["git_verification"] = "controller-created-saved-claim"
	}
	return meta
}
func writeBuilderBundle(path string, data []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e == nil {
		e = c
	}
	return e
}

// Input paths are operator-selected, not supplied by a worker. For grant,
// the frozen base/tree is derived from Git and the actual selected view.
func roleBuilderCLI(ctx context.Context, s evidence.Store, command string, root evidence.Digest, repo, input, worker, sha, operator, dest string, timeout, output int, allow bool, out, errOut io.Writer) error {
	enc := json.NewEncoder(out)
	git := harness.Git{Repo: repo}
	switch command {
	case "worker-builder-grant":
		if !allow || !workerHashRE.MatchString(sha) || strings.TrimSpace(operator) == "" || len(operator) > 128 || timeout < 1 || timeout > 60 || output < 1 || output > 64<<10 {
			return errors.New("invalid explicit artifact capability")
		}
		var paths struct {
			Paths []string `json:"paths"`
		}
		if e := readBatchInput(input, &paths); e != nil {
			return e
		}
		if e := harness.ValidateBuilderPaths(paths.Paths); e != nil {
			return e
		}
		var v rp.View
		n, e := roleGet(s, root, "role-view", &v)
		if e != nil {
			return e
		}
		if len(n.Parents) != 1 || v.Assignment.Role != "builder" {
			return errors.New("requires exact Builder view")
		}
		st, e := loadRoleOpen(s, n.Parents[0], 1)
		if e != nil {
			return e
		}
		src, e := harness.ReadBuilderSource(ctx, git, st.Plan.Base)
		if e != nil {
			return e
		}
		if e = src.CheckPaths(paths.Paths); e != nil {
			return e
		}
		g := builderGrant{Schema: 2, View: root, Base: src.Commit, BaseTree: src.Tree, Paths: paths.Paths, WorkerSHA256: sha, Operator: operator, TimeoutSeconds: timeout, OutputBytes: output, Isolation: builderIsolation}
		brief, e := builderViewBrief(s, g)
		if e != nil {
			return e
		}
		g.BriefSHA256 = workerDigest(brief)
		id, e := rolePut(s, "role-builder-grant", []evidence.Digest{root}, g)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"grant": id, "view": root, "base": g.Base, "base_tree": g.BaseTree, "isolation": g.Isolation, "allowed_file_count": len(g.Paths)})
	case "worker-builder-run":
		if !allow {
			return errors.New("builder invocation requires explicit authorization")
		}
		g, brief, e := readBuilderGrant(s, root)
		if e != nil {
			return e
		}
		if g.Schema != 2 {
			return errors.New("historical builder grant is inspect/export only; create a new synthetic-snapshot grant")
		}

		// Full exact-source and output budget checks before launching.
		src, e := harness.ReadBuilderSource(ctx, git, g.Base)
		if e != nil {
			return e
		}
		if src.Tree != g.BaseTree {
			return errors.New("source tree differs from frozen grant")
		}
		if e = src.CheckPaths(g.Paths); e != nil {
			return e
		}
		pin, e := harness.PinWorker(worker, g.WorkerSHA256)
		if e != nil {
			return e
		}
		if e = s.PreflightPut([]evidence.Digest{root}, (harness.MaxBuilderBundle*4/3)+32768); e != nil {
			return e
		}
		nonce, e := newWorkerNonce()
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		r := builderReceipt{Grant: root, View: g.View, Nonce: nonce, Started: time.Now().UTC().Format(time.RFC3339Nano), Status: "unknown", Isolation: g.Isolation}
		result, e := pin.RunBuilder(ctx, src, g.Paths, brief, g.TimeoutSeconds, g.OutputBytes)
		if e != nil {
			if result.Process.Status == "" {
				result.Process = harness.WorkerResult{Status: "unknown", Reason: "setup-error", ExitCode: -1}
			}
			if result.Process.Status == "completed" {
				result.Reason = "artifact-setup-error"
			} else {
				result.Reason = "worker-" + result.Process.Reason
			}
		}
		r.Finished = time.Now().UTC().Format(time.RFC3339Nano)
		r.Reason = result.Reason
		r.ProcessStatus = result.Process.Status
		r.ProcessReason = result.Process.Reason
		r.ExitCode = result.Process.ExitCode
		// No raw stdout/stderr is persisted, displayed or transferred.
		r.StdoutBytes = len(result.Process.Stdout)
		r.StdoutSHA256 = workerDigest(result.Process.Stdout)
		r.StderrBytes = result.Process.StderrBytes
		r.Artifact = result.Artifact
		if r.Artifact != nil {
			if _, e = harness.VerifyBuilderArtifact(*r.Artifact, g.Base, g.BaseTree, g.Paths); e != nil {
				return fmt.Errorf("controller artifact verification failed: %w", e)
			}
			r.Status = "candidate-recorded"
		}
		id, e := rolePut(s, "role-builder-receipt", []evidence.Digest{root}, r)
		if e != nil {
			return e
		}
		if _, _, _, e = inspectBuilder(s, id); e != nil {
			return fmt.Errorf("recorded artifact receipt %s is inconsistent", id)
		}
		return enc.Encode(builderMetadata(id, r, g))
	case "worker-builder-inspect", "worker-builder-export", "worker-builder-verify":
		r, g, raw, e := inspectBuilder(s, root)
		if e != nil {
			return e
		}
		meta := builderMetadata(root, r, g)
		if command != "worker-builder-inspect" {
			if r.Status != "candidate-recorded" {
				return errors.New("no exportable artifact; inspect unknown receipt")
			}
			if command == "worker-builder-export" {
				if e = writeBuilderBundle(dest, raw); e != nil {
					return e
				}
			} else {
				if e = harness.VerifyBuilderCommit(ctx, git, g.Base, g.BaseTree, *r.Artifact, g.Paths); e != nil {
					return e
				}
				meta["git_verification"] = "verified-imported-candidate"
			}
		}
		return enc.Encode(meta)
	}
	return errors.New("unknown builder command")
}
