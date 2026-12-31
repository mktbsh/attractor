package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

var workerHashRE = regexp.MustCompile("^[a-f0-9]{64}$")

type workerGrant struct {
	View           evidence.Digest `json:"view"`
	WorkerSHA256   string          `json:"worker_sha256"`
	BriefSHA256    string          `json:"brief_sha256"`
	Operator       string          `json:"operator"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	OutputBytes    int             `json:"output_bytes"`
	Isolation      string          `json:"isolation"`
}
type workerReceipt struct {
	Grant        evidence.Digest `json:"grant"`
	Attempt      evidence.Digest `json:"attempt,omitempty"`
	View         evidence.Digest `json:"view"`
	WorkerSHA256 string          `json:"worker_sha256"`
	BriefSHA256  string          `json:"brief_sha256"`
	Started      string          `json:"started_at"`
	Finished     string          `json:"finished_at"`
	RunNonce     string          `json:"run_nonce"`
	Status       string          `json:"status"`
	Reason       string          `json:"reason"`
	ExitCode     int             `json:"exit_code"`
	StdoutBase64 string          `json:"stdout_base64"`
	StdoutSHA256 string          `json:"stdout_sha256"`
	StdoutBytes  int             `json:"stdout_bytes"`
	StderrBytes  int             `json:"stderr_bytes"`
	Isolation    string          `json:"isolation"`
	Usage        rp.Usage        `json:"usage"`
}

func workerDigest(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }

func workerBrief(s evidence.Store, id evidence.Digest, timeoutSeconds int) ([]byte, error) {
	var v rp.View
	n, e := roleGet(s, id, "role-view", &v)
	if e != nil {
		return nil, e
	}
	if len(n.Parents) != 1 {
		return nil, errors.New("worker needs exact verified view")
	}
	if timeoutSeconds < 1 || timeoutSeconds > v.Assignment.Budget.Seconds {
		return nil, errors.New("worker timeout exceeds frozen role budget")
	}
	switch v.Assignment.Role {
	case "navigator", "theorist", "foresight":
	default:
		return nil, errors.New("text-only worker supports Navigator, Theorist and Foresight; artifact roles require manual scoped work")
	}
	st, e := loadRoleOpen(s, n.Parents[0], 1)
	if e != nil {
		return nil, e
	}
	expected, e := expectedView(st, v.Assignment.Role)
	if e != nil {
		return nil, e
	}
	if !reflect.DeepEqual(v, expected) {
		return nil, errors.New("worker view does not match selected stage")
	}
	brief, e := makeRoleBrief(s, st, id, v)
	if e != nil {
		return nil, e
	}
	data, e := json.Marshal(brief)
	if e != nil {
		return nil, e
	}
	if len(data) > 1<<20 {
		return nil, errors.New("role projection exceeds worker input limit")
	}
	return data, nil
}
func readWorkerGrant(s evidence.Store, id evidence.Digest) (workerGrant, []byte, error) {
	var g workerGrant
	n, e := roleGet(s, id, "role-worker-grant", &g)
	if e != nil {
		return g, nil, e
	}
	if !slices.Equal(n.Parents, []evidence.Digest{g.View}) || g.Isolation != "none-trusted-local" || !workerHashRE.MatchString(g.WorkerSHA256) || !workerHashRE.MatchString(g.BriefSHA256) || strings.TrimSpace(g.Operator) == "" || len(g.Operator) > 128 || g.TimeoutSeconds < 1 || g.TimeoutSeconds > 60 || g.OutputBytes < 1 || g.OutputBytes > 64<<10 {
		return g, nil, errors.New("invalid worker grant")
	}
	brief, e := workerBrief(s, g.View, g.TimeoutSeconds)
	if e != nil {
		return g, nil, e
	}
	if workerDigest(brief) != g.BriefSHA256 {
		return g, nil, errors.New("worker grant brief digest mismatch")
	}
	return g, brief, nil
}
func inspectWorker(s evidence.Store, id evidence.Digest) (workerReceipt, []byte, error) {
	var r workerReceipt
	n, e := roleGet(s, id, "role-worker-receipt", &r)
	if e != nil {
		return r, nil, e
	}
	g, _, e := readWorkerGrant(s, r.Grant)
	if e != nil {
		return r, nil, e
	}
	if !slices.Equal(n.Parents, workerReceiptParents(r)) || r.View != g.View || r.WorkerSHA256 != g.WorkerSHA256 || r.BriefSHA256 != g.BriefSHA256 || r.Isolation != g.Isolation || len(r.RunNonce) != 32 || r.RunNonce != strings.ToLower(r.RunNonce) || r.Usage != (rp.Usage{}) {
		return r, nil, errors.New("worker receipt provenance mismatch")
	}
	if r.Attempt != "" {
		a, p, e := readBatchAttempt(s, r.Attempt)
		if e != nil {
			return r, nil, e
		}
		attemptStart, _ := time.Parse(time.RFC3339Nano, a.Started)
		receiptStart, err := time.Parse(time.RFC3339Nano, r.Started)
		if err != nil || receiptStart.Before(attemptStart) {
			return r, nil, errors.New("worker receipt starts before its batch attempt")
		}
		if !slices.Contains(p.Grants, r.Grant) {
			return r, nil, errors.New("receipt grant outside selected batch attempt")
		}
	}
	if _, e = hex.DecodeString(r.RunNonce); e != nil {
		return r, nil, e
	}
	start, a := time.Parse(time.RFC3339Nano, r.Started)
	finish, b := time.Parse(time.RFC3339Nano, r.Finished)
	if a != nil || b != nil || finish.Before(start) {
		return r, nil, errors.New("invalid worker receipt timing")
	}
	stdout, e := base64.StdEncoding.Strict().DecodeString(r.StdoutBase64)
	if e != nil || base64.StdEncoding.EncodeToString(stdout) != r.StdoutBase64 || len(stdout) != r.StdoutBytes || r.StderrBytes < 0 || r.StdoutBytes > g.OutputBytes || r.StderrBytes > g.OutputBytes-r.StdoutBytes || workerDigest(stdout) != r.StdoutSHA256 {
		return r, nil, errors.New("inconsistent worker output")
	}
	if r.Status == "completed" {
		if r.ExitCode != 0 || r.Reason != "" {
			return r, nil, errors.New("invalid successful worker exit")
		}
	} else if r.Status == "unknown" {
		switch r.Reason {
		case "output-limit":
			if r.ExitCode != -1 || r.StdoutBytes+r.StderrBytes != g.OutputBytes {
				return r, nil, errors.New("inconsistent output cutoff")
			}
		case "deadline-or-cancel":
			if r.ExitCode != -1 {
				return r, nil, errors.New("inconsistent cancellation")
			}
		case "setup-error":
			if r.Attempt == "" || r.ExitCode != -1 || r.StdoutBytes != 0 || r.StderrBytes != 0 {
				return r, nil, errors.New("invalid batch setup failure")
			}
		case "process-error":
			if r.ExitCode == 0 || r.ExitCode < -1 || r.ExitCode > 255 {
				return r, nil, errors.New("invalid process error")
			}
		default:
			return r, nil, errors.New("unknown execution status")
		}
	} else {
		return r, nil, errors.New("invalid worker status")
	}
	return r, stdout, nil
}
func workerMeta(id evidence.Digest, r workerReceipt) map[string]any {
	meta := map[string]any{"receipt": id, "grant": r.Grant, "view": r.View, "worker_sha256": r.WorkerSHA256, "brief_sha256": r.BriefSHA256, "status": r.Status, "reason": r.Reason, "exit_code": r.ExitCode, "stdout_sha256": r.StdoutSHA256, "stdout_bytes": r.StdoutBytes, "stderr_bytes": r.StderrBytes, "isolation": r.Isolation, "usage": r.Usage, "integrity": "verified-saved-claims", "assessment": "not-submitted"}
	if r.Attempt != "" {
		meta["batch_attempt"] = r.Attempt
	}
	return meta
}
func workerFlags(command string, args []string) error {
	fields := map[string]bool{"store": false, "id": false}
	booleans := map[string]bool{}
	switch command {
	case "worker-grant":
		for _, k := range []string{"worker-sha256", "operator", "timeout-seconds", "output-bytes"} {
			fields[k] = false
		}
		booleans["allow"] = false
	case "worker-run":
		fields["worker"] = false
		booleans["allow"] = false
	case "worker-inspect", "worker-draft", "worker-batch-inspect":
	case "worker-batch-seal":
		fields["input"] = false
	case "worker-batch-run":
		fields["input"] = false
		booleans["allow"] = false
	case "worker-export":
		fields["out"] = false
	case "worker-builder-grant":
		for _, k := range []string{"repo", "input", "worker-sha256", "operator", "timeout-seconds", "output-bytes"} {
			fields[k] = false
		}
		booleans["allow"] = false
	case "worker-builder-run":
		fields["repo"] = false
		fields["worker"] = false
		booleans["allow"] = false
	case "worker-builder-inspect":
	case "worker-builder-export":
		fields["out"] = false
	case "worker-builder-verify":
		fields["repo"] = false
	default:
		return errors.New("unknown role worker command")
	}
	for i := 0; i < len(args); i++ {
		key, value, has := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(args[i], "-"), "-"), "=")
		if !strings.HasPrefix(args[i], "-") {
			return errors.New("invalid worker selector")
		}
		if seen, ok := booleans[key]; ok {
			if seen || has && value != "true" {
				return errors.New("requires one explicit allow flag")
			}
			booleans[key] = true
			continue
		}
		seen, ok := fields[key]
		if !ok || seen {
			return errors.New("unexpected or duplicate worker selector")
		}
		if !has {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") {
				return errors.New("missing worker selector value")
			}
			value = args[i]
		}
		if value == "" {
			return errors.New("empty worker selector")
		}
		fields[key] = true
	}
	for _, seen := range fields {
		if !seen {
			return errors.New("missing required worker selector")
		}
	}
	for _, seen := range booleans {
		if !seen {
			return errors.New("explicit worker authorization required")
		}
	}
	return nil
}
func roleWorkerCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if e := workerFlags(args[0], args[1:]); e != nil {
		return e
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "private evidence store")
	id := f.String("id", "", "view/grant/receipt digest")
	worker := f.String("worker", "", "absolute trusted worker executable")
	sha := f.String("worker-sha256", "", "exact trusted worker content hash")
	operator := f.String("operator", "", "operator label")
	timeout := f.Int("timeout-seconds", 0, "wall limit 1..60s")
	maxOutput := f.Int("output-bytes", 0, "combined stdout+stderr limit <=65536")
	allow := f.Bool("allow", false, "explicit authorization for this grant or invocation")
	dest := f.String("out", "", "new private output file")
	input := f.String("input", "", "reviewed batch or builder JSON input")
	repo := f.String("repo", "", "trusted source or imported candidate Git repository")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	s := evidence.Store{Dir: *dir}
	root := evidence.Digest(*id)
	enc := json.NewEncoder(out)
	if _, e := s.Verify(root); e != nil {
		return e
	}
	switch args[0] {
	case "worker-builder-grant", "worker-builder-run", "worker-builder-inspect", "worker-builder-export", "worker-builder-verify":
		return roleBuilderCLI(ctx, s, args[0], root, *repo, *input, *worker, *sha, *operator, *dest, *timeout, *maxOutput, *allow, out, errOut)
	case "worker-batch-seal", "worker-batch-run", "worker-batch-inspect":
		return roleWorkerBatchCLI(ctx, s, args[0], root, *input, *allow, out, errOut)
	case "worker-grant":
		if !*allow || !workerHashRE.MatchString(*sha) || strings.TrimSpace(*operator) == "" || len(*operator) > 128 || *timeout < 1 || *timeout > 60 || *maxOutput < 1 || *maxOutput > 64<<10 {
			return errors.New("invalid explicit worker capability scope")
		}
		brief, e := workerBrief(s, root, *timeout)
		if e != nil {
			return e
		}
		g := workerGrant{root, *sha, workerDigest(brief), *operator, *timeout, *maxOutput, "none-trusted-local"}
		grant, e := rolePut(s, "role-worker-grant", []evidence.Digest{root}, g)
		if e != nil {
			return e
		}
		return enc.Encode(map[string]any{"grant": grant, "view": root, "isolation": g.Isolation})
	case "worker-run":
		if !*allow {
			return errors.New("explicit worker invocation authorization required")
		}
		g, brief, e := readWorkerGrant(s, root)
		if e != nil {
			return e
		}
		pin, e := harness.PinWorker(*worker, g.WorkerSHA256)
		if e != nil {
			return e
		}
		// Receipt includes bounded base64, metadata and exact parent; reserve
		// conservative bytes in the evidence DAG before starting code.
		if e = s.PreflightPut([]evidence.Digest{root}, 2*g.OutputBytes+16384); e != nil {
			return e
		}
		rid, r, e := runPinnedRoleWorker(ctx, s, root, g, brief, pin, "")
		if e != nil {
			return e
		}
		return enc.Encode(workerMeta(rid, r))
	case "worker-inspect", "worker-export", "worker-draft":
		r, body, e := inspectWorker(s, root)
		if e != nil {
			return e
		}
		if args[0] == "worker-draft" {
			draft, e := workerSubmissionDraft(s, r, body)
			if e != nil {
				return e
			}
			return enc.Encode(draft)
		}
		if args[0] == "worker-export" {
			if r.Status != "completed" {
				return errors.New("worker output unavailable for submission; inspect failure receipt")
			}
			f, e := os.OpenFile(*dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return e
			}
			_, e = f.Write(body)
			if e == nil {
				e = f.Sync()
			}
			closeErr := f.Close()
			if e == nil {
				e = closeErr
			}
			if e != nil {
				return e
			}
		}
		return enc.Encode(workerMeta(root, r))
	}
	return fmt.Errorf("unknown role worker command")
}

func workerReceiptParents(r workerReceipt) []evidence.Digest {
	ps := []evidence.Digest{r.Grant}
	if r.Attempt != "" {
		ps = append(ps, r.Attempt)
	}
	return ps
}

func newWorkerNonce() (string, error) {
	var nonce [16]byte
	_, e := rand.Read(nonce[:])
	return hex.EncodeToString(nonce[:]), e
}

// The caller has already validated all on-disk inputs and preflighted the
// evidence capacity. Preserve the exact standalone worker execution contract.
func runPinnedRoleWorker(ctx context.Context, s evidence.Store, root evidence.Digest, g workerGrant, brief []byte, pin harness.PinnedWorker, attempt evidence.Digest) (evidence.Digest, workerReceipt, error) {
	var r workerReceipt
	nonce, e := newWorkerNonce()
	if e != nil {
		return "", r, e
	}
	if e = ctx.Err(); e != nil {
		return "", r, e
	}
	r = workerReceipt{Grant: root, Attempt: attempt, View: g.View, WorkerSHA256: g.WorkerSHA256, BriefSHA256: g.BriefSHA256, Started: time.Now().UTC().Format(time.RFC3339Nano), RunNonce: nonce, Isolation: g.Isolation}
	result, e := pin.Run(ctx, brief, g.TimeoutSeconds, g.OutputBytes)
	if e != nil {
		if attempt == "" {
			return "", r, e
		}
		// Failure creating the private execution directory or copying the
		// pinned executable is retained as an indeterminate batch slot.
		result = harness.WorkerResult{Status: "unknown", Reason: "setup-error", ExitCode: -1}
	}
	r.Finished = time.Now().UTC().Format(time.RFC3339Nano)
	r.Status = result.Status
	r.Reason = result.Reason
	r.ExitCode = result.ExitCode
	r.StdoutBase64 = base64.StdEncoding.EncodeToString(result.Stdout)
	r.StdoutSHA256 = workerDigest(result.Stdout)
	r.StdoutBytes = len(result.Stdout)
	r.StderrBytes = result.StderrBytes
	rid, e := rolePut(s, "role-worker-receipt", workerReceiptParents(r), r)
	return rid, r, e
}
