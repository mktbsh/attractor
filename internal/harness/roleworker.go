package harness

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// PinnedWorker is an operator-trusted native executable copied before use.
// No OS isolation, interpreter attestation, network enforcement or hard
// descendant resource cap is implied by the private directory/environment.
type PinnedWorker struct{ program []byte }

func PinWorker(path, sha string) (PinnedWorker, error) {
	if runtime.GOOS != "linux" {
		return PinnedWorker{}, errors.New("native role worker execution is supported on Linux only")
	}
	if !sha256RE.MatchString(sha) {
		return PinnedWorker{}, errors.New("invalid worker hash")
	}
	b, e := executable(path, sha)
	return PinnedWorker{program: b}, e
}

type WorkerResult struct {
	Status      string
	Reason      string
	Stdout      []byte
	StderrBytes int
	ExitCode    int
}

type workerCapture struct {
	mu       sync.Mutex
	stdout   bytes.Buffer
	errBytes int
	limit    int
	over     bool
	cancel   context.CancelFunc
}
type workerStream struct {
	c      *workerCapture
	stderr bool
}

func (s workerStream) Write(b []byte) (int, error) {
	c := s.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.over {
		return len(b), nil
	}
	remaining := c.limit - c.stdout.Len() - c.errBytes
	n := len(b)
	if n > remaining {
		n = remaining
		c.over = true
	}
	if s.stderr {
		c.errBytes += n
	} else {
		_, _ = c.stdout.Write(b[:n])
	}
	if c.over {
		c.cancel()
	}
	return len(b), nil
}

// Run performs only the reviewed native worker. No PATH from the operator,
// inherited credentials, repository, evidence store or existing session
// are provided. A malicious executable may still access them via the OS;
// this is explicitly trusted-local, not a sandbox.
func (p PinnedWorker) Run(ctx context.Context, input []byte, timeoutSeconds, outputBytes int) (WorkerResult, error) {
	r := WorkerResult{Status: "unknown", ExitCode: -1}
	if len(p.program) == 0 || len(input) > 1<<20 || timeoutSeconds < 1 || timeoutSeconds > 60 || outputBytes < 1 || outputBytes > 64<<10 {
		return r, errors.New("invalid pinned worker parameters")
	}
	// Linux-only worker scratch deliberately ignores caller TMPDIR, which
	// might be a relative path or a repository/evidence ancestor.
	root, e := os.MkdirTemp("/tmp", "attractor-role-worker-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(root)
	work := filepath.Join(root, "scratch")
	if e = os.Mkdir(work, 0700); e != nil {
		return r, e
	}
	return p.runIn(ctx, root, work, work, input, timeoutSeconds, outputBytes, false)
}

func (p PinnedWorker) runIn(ctx context.Context, root, work, home string, input []byte, timeoutSeconds, outputBytes int, artifact bool) (WorkerResult, error) {
	r := WorkerResult{Status: "unknown", ExitCode: -1}
	if len(p.program) == 0 || len(input) > 1<<20 || timeoutSeconds < 1 || timeoutSeconds > 60 || outputBytes < 1 || outputBytes > 64<<10 {
		return r, errors.New("invalid pinned worker parameters")
	}
	program := filepath.Join(root, "worker")
	if e := os.WriteFile(program, p.program, 0500); e != nil {
		return r, e
	}
	run, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	cap := &workerCapture{limit: outputBytes, cancel: cancel}
	e := runPinnedWorkerCommand(run, func() *exec.Cmd {
		cmd := exec.Command(program)
		cmd.Dir = work
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "TMPDIR=" + home, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "ATTRACTOR_ROLE_WORKER_PROTOCOL=1"}
		if artifact {
			cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0=/dev/null", "GIT_CONFIG_KEY_1=protocol.allow", "GIT_CONFIG_VALUE_1=never", "GIT_NO_LAZY_FETCH=1")
		}
		cmd.Stdin = bytes.NewReader(input)
		cmd.Stdout = workerStream{c: cap}
		cmd.Stderr = workerStream{c: cap, stderr: true}
		cmd.WaitDelay = time.Second
		return cmd
	})
	cap.mu.Lock()
	defer cap.mu.Unlock()
	r.Stdout = bytes.Clone(cap.stdout.Bytes())
	r.StderrBytes = cap.errBytes
	switch {
	case cap.over:
		r.Reason = "output-limit"
	case run.Err() != nil:
		r.Reason = "deadline-or-cancel"
	case e != nil:
		r.Reason = "process-error"
		if x, ok := e.(*exec.ExitError); ok {
			r.ExitCode = x.ExitCode()
		}
	default:
		r.Status = "completed"
		r.ExitCode = 0
	}
	return r, nil
}

var _ io.Writer = workerStream{}
