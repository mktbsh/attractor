package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const executableEvaluator = "attractor/executable/v1"

var sha256RE = regexp.MustCompile("^[0-9a-f]{64}$")

// External pins the reviewer's executable and (optionally) isolation launcher.
// No candidate-controlled command, path or argument is run as a program.
type External struct {
	Checker        string `json:"checker_sha256"`
	Launcher       string `json:"launcher_sha256,omitempty"`
	Mode           string `json:"mode"`
	Environment    string `json:"environment"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

func (x External) Validate() error {
	if !sha256RE.MatchString(x.Checker) || strings.TrimSpace(x.Environment) == "" || len(x.Environment) > 256 || x.TimeoutSeconds < 1 || x.TimeoutSeconds > 60 {
		return errors.New("invalid external checker contract")
	}
	switch x.Mode {
	case "trusted-local":
		if x.Launcher != "" {
			return errors.New("local mode does not take launcher")
		}
	case "external-isolation":
		if !sha256RE.MatchString(x.Launcher) {
			return errors.New("isolated mode requires pinned launcher")
		}
	default:
		return errors.New("unknown evaluator mode")
	}
	return nil
}

type Runtime struct {
	Checker, Launcher string
	Allowed           bool
}
type runtimeKey struct{}

func WithRuntime(ctx context.Context, r Runtime) context.Context {
	return context.WithValue(ctx, runtimeKey{}, r)
}

// digest and snapshot an operator-supplied regular executable, not content from a candidate.
func executable(path, want string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("evaluator path must be absolute")
	}
	f, e := openRegular(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return nil, errors.New("evaluator is not a regular executable")
	}
	b, e := io.ReadAll(io.LimitReader(f, (32<<20)+1))
	if e != nil || len(b) > 32<<20 {
		return nil, errors.New("evaluator too large or unreadable")
	}
	if digest(b) != want {
		return nil, errors.New("evaluator executable hash mismatch")
	}
	return b, nil
}

type pinnedRuntime struct{ checker, launcher []byte }

func getRuntime(ctx context.Context, x *External) (pinnedRuntime, error) {
	var pin pinnedRuntime
	if x == nil {
		return pin, nil
	}
	if e := x.Validate(); e != nil {
		return pin, e
	}
	r, ok := ctx.Value(runtimeKey{}).(Runtime)
	if !ok || !r.Allowed {
		return pin, errors.New("external evaluator requires explicit -allow-evaluator and absolute checker path")
	}
	b, e := executable(r.Checker, x.Checker)
	if e != nil {
		return pin, e
	}
	pin.checker = b
	if x.Mode == "external-isolation" {
		b, e = executable(r.Launcher, x.Launcher)
		if e != nil {
			return pin, e
		}
		pin.launcher = b
	} else if r.Launcher != "" {
		return pin, errors.New("local mode cannot use launcher")
	}
	return pin, nil
}
func snapshot(ctx context.Context, g Git, commit, dir string) error {
	b, e := g.call(ctx, "ls-tree", "--full-tree", "-r", "-z", commit)
	if e != nil {
		return e
	}
	n := 0
	total := 0
	for _, row := range bytes.Split(b, []byte{0}) {
		if len(row) == 0 {
			continue
		}
		h, p, ok := bytes.Cut(row, []byte("\t"))
		fields := strings.Fields(string(h))
		name := string(p)
		if !ok || len(fields) != 3 || !validPath(name) || !oidRE.MatchString(fields[2]) || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" {
			return errors.New("snapshot rejects symlinks, gitlinks, and unsafe paths")
		}
		n++
		if n > 2048 {
			return errors.New("snapshot file count exceeds 2048")
		}
		data, e := g.call(ctx, "cat-file", "blob", fields[2])
		if e != nil {
			return e
		}
		total += len(data)
		if total > 32<<20 {
			return errors.New("snapshot exceeds 32 MiB")
		}
		dest := filepath.Join(dir, filepath.FromSlash(name))
		if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
			return e
		}
		mode := os.FileMode(0600)
		if fields[0] == "100755" {
			mode = 0700
		}
		if e = os.WriteFile(dest, data, mode); e != nil {
			return e
		}
	}
	return nil
}

// Fact describes a measured precondition/constraint in a normalized, stable vocabulary.
type Fact struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}
type CheckerResponse struct {
	Value   json.RawMessage `json:"value,omitempty"`
	Unknown bool            `json:"unknown,omitempty"`
	Signal  string          `json:"signal"`
	Facts   []Fact          `json:"facts,omitempty"`
}
type CheckerRequest struct {
	Protocol int    `json:"protocol"`
	Commit   string `json:"commit"`
	Check    Check  `json:"check"`
}
type bounded struct {
	buffer   bytes.Buffer
	overflow bool
}

func (b *bounded) Write(data []byte) (int, error) {
	n := len(data)
	remaining := limit - b.buffer.Len()
	if remaining < n {
		b.overflow = true
		if remaining > 0 {
			b.buffer.Write(data[:remaining])
		}
	} else {
		b.buffer.Write(data)
	}
	return n, nil
}
func runExecutable(ctx context.Context, g Git, sha string, c Check, x External, p pinnedRuntime) Observation {
	o := Observation{Check: c.ID, Status: "unknown", Reason: "snapshot-error"}
	temp := ""
	if runtime.GOOS == "linux" {
		// Avoid inheriting a caller-selected repository or evidence-store TMPDIR.
		temp = "/tmp"
	}
	root, e := os.MkdirTemp(temp, "attractor-eval-")
	if e != nil {
		return o
	}
	defer os.RemoveAll(root)
	candidate := filepath.Join(root, "candidate")
	if e = os.Mkdir(candidate, 0700); e != nil {
		return o
	}
	if e = snapshot(ctx, g, sha, candidate); e != nil {
		return o
	}
	checker := filepath.Join(root, "checker")
	if e = os.WriteFile(checker, p.checker, 0500); e != nil {
		return o
	}
	program, args := checker, []string{candidate}
	if x.Mode == "external-isolation" {
		launcher := filepath.Join(root, "launcher")
		if e = os.WriteFile(launcher, p.launcher, 0500); e != nil {
			return o
		}
		program, args = launcher, []string{checker, candidate}
	}
	req, e := json.Marshal(CheckerRequest{1, sha, c})
	if e != nil {
		return o
	}
	run, cancel := context.WithTimeout(ctx, time.Duration(x.TimeoutSeconds)*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "linux" {
		cmd = exec.Command(program, args...)
	} else {
		cmd = exec.CommandContext(run, program, args...)
	}
	cmd.Dir = root
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + root, "TMPDIR=" + root, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0"}
	cmd.Stdin = bytes.NewReader(req)
	var stdout, stderr bounded
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	if runtime.GOOS == "linux" {
		// Bound same-group descendants on all exits using the existing
		// unreaped-PID worker lifecycle. This is not an isolation boundary.
		e = runWorkerCommand(run, cmd)
	} else {
		configureProcess(cmd)
		e = cmd.Run()
	}
	if run.Err() != nil {
		o.Reason = "evaluator-timeout"
		return o
	}
	if e != nil {
		o.Reason = "evaluator-exit"
		return o
	}
	if stdout.overflow || stderr.overflow {
		o.Reason = "evaluator-output-limit"
		return o
	}
	var verdict CheckerResponse
	if e = decode(stdout.buffer.Bytes(), &verdict); e != nil || !idRE.MatchString(verdict.Signal) || len(verdict.Facts) > 32 {
		o.Reason = "evaluator-protocol"
		return o
	}
	seen := map[string]bool{}
	for _, f := range verdict.Facts {
		if !unique(seen, f.ID) || len(f.Value) > 256 || strings.TrimSpace(f.Value) == "" {
			o.Reason = "evaluator-protocol"
			return o
		}
	}
	// Facts are sorted because protocol order is not part of the verdict.
	sortFacts(verdict.Facts)
	o.Facts = verdict.Facts
	if verdict.Unknown {
		o.Reason = verdict.Signal
		return o
	}
	var actual, want any
	if len(verdict.Value) == 0 || decode(verdict.Value, &actual) != nil || decode(c.Equals, &want) != nil {
		o.Reason = "evaluator-protocol"
		return o
	}
	canonical, err := json.Marshal(actual)
	if err != nil {
		o.Reason = "evaluator-protocol"
		return o
	}
	o.ValueSHA256 = digest(canonical)
	if !reflect.DeepEqual(actual, want) {
		o.Status = "fail"
		o.Reason = verdict.Signal
		return o
	}
	o.Status = "pass"
	o.Reason = ""
	return o
}
func (x External) String() string { return fmt.Sprintf("%s:%s", x.Mode, x.Checker) }
