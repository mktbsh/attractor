package capsule

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mktbsh/attractor/internal/evidence"
	"github.com/mktbsh/attractor/internal/harness"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

func decode(b []byte, v any) error {
	if e := evidence.ValidateJSON(b); e != nil {
		return e
	}
	if e := shape(b, reflect.TypeOf(v).Elem()); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func shape(raw []byte, t reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("null typed field")
	}
	switch t.Kind() {
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if e := json.Unmarshal(raw, &obj); e != nil {
			return e
		}
		known := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			name := tag[0]
			known[name] = true
			val, ok := obj[name]
			if !ok {
				if len(tag) > 1 && tag[1] == "omitempty" {
					continue
				}
				return fmt.Errorf("missing field %s", name)
			}
			if e := shape(val, f.Type); e != nil {
				return e
			}
		}
		for k := range obj {
			if !known[k] {
				return fmt.Errorf("unknown field %s", k)
			}
		}
	case reflect.Slice:
		var arr []json.RawMessage
		if e := json.Unmarshal(raw, &arr); e != nil {
			return e
		}
		for _, e := range arr {
			if x := shape(e, t.Elem()); x != nil {
				return x
			}
		}
	}
	return nil
}
func Parse(b []byte) (Capsule, error) {
	var c Capsule
	if e := decode(b, &c); e != nil {
		return c, e
	}
	return c, c.Validate()
}
func GrantCapsule(s evidence.Store, id evidence.Digest, operator string, allow bool) (evidence.Digest, error) {
	if !allow || strings.TrimSpace(operator) == "" || len(operator) > 128 {
		return "", errors.New("requires explicit capability approval and operator label")
	}
	var c Capsule
	n, e := get(s, id, "capsule", &c)
	if e != nil {
		return "", e
	}
	if len(n.Parents) != 0 {
		return "", errors.New("capsule must be root")
	}
	if e = c.Validate(); e != nil {
		return "", e
	}
	if c.Mode != "trusted-local" {
		return "", errors.New("untrusted native capsule not supported; no grant and no fallback")
	}
	return put(s, "capsule-grant", []evidence.Digest{id}, Grant{id, operator, c.Capabilities, true})
}
func bytesOf(path, want string, max int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("absolute pinned path required")
	}
	f, e := harness.OpenRegularInput(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > max {
		return nil, errors.New("nonregular/oversize input")
	}
	data, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil || int64(len(data)) > max {
		return nil, errors.New("oversize/unreadable pinned file")
	}
	if hash(data) != want {
		return nil, errors.New("pinned content hash mismatch")
	}
	return data, nil
}
func hash(b []byte) string { d := sha256.Sum256(b); return hex.EncodeToString(d[:]) }

type capture struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	limit  int
	over   bool
	cancel context.CancelFunc
}

func (c *capture) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(b)
	rem := c.limit - c.buf.Len()
	if rem < n {
		c.over = true
		if rem > 0 {
			c.buf.Write(b[:rem])
		}
		c.cancel()
	} else {
		c.buf.Write(b)
	}
	return n, nil
}
func fromGrant(s evidence.Store, id evidence.Digest) (Capsule, Grant, error) {
	var c Capsule
	var g Grant
	n, e := get(s, id, "capsule-grant", &g)
	if e != nil {
		return c, g, e
	}
	if _, e = s.Verify(id); e != nil {
		return c, g, e
	}
	if !g.Approved || strings.TrimSpace(g.Operator) == "" || len(g.Operator) > 128 || !reflect.DeepEqual(n.Parents, []evidence.Digest{g.Capsule}) {
		return c, g, errors.New("invalid grant")
	}
	cn, e := get(s, g.Capsule, "capsule", &c)
	if e != nil {
		return c, g, e
	}
	if len(cn.Parents) != 0 || c.Mode != "trusted-local" || !reflect.DeepEqual(g.Capabilities, c.Capabilities) {
		return c, g, errors.New("invalid capability scope")
	}
	return c, g, c.Validate()
}
func Run(ctx context.Context, s evidence.Store, g harness.Git, grant evidence.Digest, rt Runtime) (evidence.Digest, error) {
	if !rt.Allow {
		return "", errors.New("explicit execution authorization required")
	}
	c, approved, e := fromGrant(s, grant)
	if e != nil {
		return "", e
	}
	prog, e := bytesOf(rt.Program, c.ProgramSHA256, 32<<20)
	if e != nil {
		return "", e
	}
	runtime, e := bytesOf(rt.Runtime, c.RuntimeSHA256, 32<<20)
	if e != nil {
		return "", e
	}
	if e = checkPlatform(); e != nil {
		return "", e
	}
	deps := map[string][]byte{}
	sum := 0
	for _, d := range c.Dependencies {
		data, e := bytesOf(filepath.Join(rt.DependencyDir, d.Path), d.SHA256, 1<<20)
		if e != nil {
			return "", e
		}
		sum += len(data)
		if sum > 8<<20 {
			return "", errors.New("dependency bytes exceed budget")
		}
		deps[d.Path] = data
	}
	if e = harness.ResolveGitCommit(ctx, g, c.Commit); e != nil {
		return "", e
	}
	tree, e := harness.GitTree(ctx, g, c.Commit)
	if e != nil {
		return "", e
	}
	root, e := os.MkdirTemp("", "attractor-capsule-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(root)
	snapshot := filepath.Join(root, "candidate")
	scratch := filepath.Join(root, "scratch")
	dep := filepath.Join(root, "dependencies")
	for _, d := range []string{snapshot, scratch, dep} {
		if e = os.Mkdir(d, 0700); e != nil {
			return "", e
		}
	}
	if e = harness.MaterializeSnapshot(ctx, g, c.Commit, snapshot); e != nil {
		return "", e
	}
	for name, data := range deps {
		if e = os.WriteFile(filepath.Join(dep, name), data, 0400); e != nil {
			return "", e
		}
	}
	program := filepath.Join(root, "program")
	launcher := filepath.Join(root, "runtime")
	if e = os.WriteFile(program, prog, 0500); e != nil {
		return "", e
	}
	if e = os.WriteFile(launcher, runtime, 0500); e != nil {
		return "", e
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return "", e
	}
	r := Receipt{Capsule: approved.Capsule, Grant: grant, Commit: c.Commit, Tree: tree, Mode: c.Mode, Isolation: "none-trusted-local", Status: "unknown", ExitCode: -1, Started: time.Now().UTC().Format(time.RFC3339Nano), RunNonce: hex.EncodeToString(nonce[:])}
	l := c.Limits
	argv := []string{"--cpu=" + strconv.Itoa(l.CPUSeconds), "--as=" + strconv.FormatInt(l.AddressSpaceBytes, 10), "--fsize=" + strconv.FormatInt(l.FileBytes, 10), "--nofile=" + strconv.Itoa(l.OpenFiles), "--", program, snapshot, scratch, dep}
	argv = append(argv, c.RuntimeArgv...)
	run, cancel := context.WithTimeout(ctx, time.Duration(l.WallSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(run, launcher, argv...)
	cmd.Dir = scratch
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + scratch, "TMPDIR=" + scratch, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0"}
	output := &capture{limit: l.OutputBytes, cancel: cancel}
	cmd.Stdout = output
	cmd.Stderr = output
	configure(cmd)
	cmd.WaitDelay = time.Second
	e = cmd.Run()
	r.Finished = time.Now().UTC().Format(time.RFC3339Nano)
	r.OutputBytes = output.buf.Len()
	r.OutputSHA256 = hash(output.buf.Bytes())
	switch {
	case output.over:
		r.Reason = "output-limit"
	case run.Err() != nil:
		r.Reason = "deadline"
	case e != nil:
		r.Reason = "process-error"
		if x, ok := e.(*exec.ExitError); ok {
			r.ExitCode = x.ExitCode()
		}
	default:
		r.Status = "completed"
		r.ExitCode = 0
	}
	return put(s, "capsule-receipt", []evidence.Digest{grant}, r)
}
func Inspect(s evidence.Store, id evidence.Digest) (Receipt, error) {
	var r Receipt
	n, e := get(s, id, "capsule-receipt", &r)
	if e != nil {
		return r, e
	}
	if _, e = s.Verify(id); e != nil {
		return r, e
	}
	c, g, e := fromGrant(s, r.Grant)
	if e != nil {
		return r, e
	}
	if !reflect.DeepEqual(n.Parents, []evidence.Digest{r.Grant}) || r.Capsule != g.Capsule || r.Commit != c.Commit || r.Mode != c.Mode || r.Isolation != "none-trusted-local" || !oidRE.MatchString(r.Tree) || len(r.RunNonce) != 32 || !hexRE.MatchString(r.OutputSHA256) || r.OutputBytes < 0 || r.OutputBytes > c.Limits.OutputBytes {
		return r, errors.New("inconsistent receipt")
	}
	if _, e = hex.DecodeString(r.RunNonce); e != nil {
		return r, e
	}
	start, a := time.Parse(time.RFC3339Nano, r.Started)
	end, b := time.Parse(time.RFC3339Nano, r.Finished)
	if a != nil || b != nil || end.Before(start) {
		return r, errors.New("invalid timestamps")
	}
	if r.OutputBytes == 0 && r.OutputSHA256 != hash(nil) {
		return r, errors.New("nonempty hash claimed without output")
	}
	if r.ExitCode < -1 || r.ExitCode > 255 {
		return r, errors.New("invalid exit code")
	}
	if (r.Reason == "deadline" || r.Reason == "output-limit") && r.ExitCode != -1 {
		return r, errors.New("inconsistent canceled exit status")
	}
	if r.Reason == "process-error" && r.ExitCode == 0 {
		return r, errors.New("inconsistent failed exit status")
	}
	if r.Reason == "output-limit" && r.OutputBytes != c.Limits.OutputBytes {
		return r, errors.New("inconsistent overflow evidence")
	}
	if r.Status == "completed" {
		if r.ExitCode != 0 || r.Reason != "" {
			return r, errors.New("invalid success claim")
		}
	} else if r.Status != "unknown" || (r.Reason != "output-limit" && r.Reason != "deadline" && r.Reason != "process-error") {
		return r, errors.New("invalid execution status")
	}
	return r, nil
}
