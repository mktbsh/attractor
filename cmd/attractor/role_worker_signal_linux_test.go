//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
	rp "github.com/mktbsh/attractor/internal/roleprotocol"
)

// Invoke the production entrypoint in a separate process, including its
// signal handling. The tests do not duplicate or emulate that logic.
func TestRoleWorkerCLIChild(t *testing.T) {
	if os.Getenv("ATTRACTOR_TEST_ROLE_WORKER_CLI") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Args = append([]string{"attractor"}, os.Args[i+1:]...)
			main()
			os.Exit(0)
		}
	}
	os.Exit(2)
}

func TestRealRoleWorkerSIGTERMRecordsCancellation(t *testing.T) {
	s := evidence.Store{Dir: t.TempDir()}
	pID := fixturePlan(t, s, "signal")
	var p rp.Plan
	if _, e := roleGet(s, pID, "role-plan", &p); e != nil {
		t.Fatal(e)
	}
	for i := range p.Assignments {
		p.Assignments[i].Budget.Seconds = 20
	}
	pID, e := rolePut(s, "role-plan", planParents(p), p)
	if e != nil {
		t.Fatal(e)
	}
	var o struct {
		Open evidence.Digest `json:"open"`
	}
	perform(t, s, "open", pID, "", &o)
	st, e := loadRoleOpen(s, o.Open, 1)
	if e != nil {
		t.Fatal(e)
	}
	view, e := expectedView(st, "navigator")
	if e != nil {
		t.Fatal(e)
	}
	viewID, e := rolePut(s, "role-view", []evidence.Digest{o.Open}, view)
	if e != nil {
		t.Fatal(e)
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "worker-pids")
	// Fixture test paths are private and known. The worker itself is pinned.
	body := []byte("#!/bin/sh\nset -eu\nsleep 30 &\nchild=$!\nprintf '%s %s\\n' \"$$\" \"$child\" > " + shellQuoteTest(marker) + "\nwait \"$child\"\n")
	worker := filepath.Join(dir, "worker")
	if e = os.WriteFile(worker, body, 0700); e != nil {
		t.Fatal(e)
	}
	grant, e := workerCommand(t, s, "worker-grant", "-id", string(viewID), "-worker-sha256", workerDigest(body), "-operator", "fixture", "-timeout-seconds", "20", "-output-bytes", "2048", "-allow")
	if e != nil {
		t.Fatal(e)
	}
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(binary, "-test.run=^TestRoleWorkerCLIChild$", "--", "role", "worker-run", "-store", s.Dir, "-id", grant["grant"].(string), "-worker", worker, "-allow")
	cmd.Env = append(os.Environ(), "ATTRACTOR_TEST_ROLE_WORKER_CLI=1")
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var pids []int
	// In case the test fails against a regression, this fixture cleans up
	// only the IDs it directly observed from its own process group.
	defer func() {
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		_ = cmd.Process.Kill()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, _ := os.ReadFile(marker)
		vals := strings.Fields(string(raw))
		if len(vals) == 2 {
			for _, v := range vals {
				pid, err := strconv.Atoi(v)
				if err != nil || pid <= 1 {
					t.Fatal("invalid fixture pid")
				}
				pids = append(pids, pid)
			}
			break
		}
		select {
		case err := <-done:
			t.Fatal("worker exited before signal", err, errOut.String())
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pids) != 2 {
		t.Fatal("worker did not start")
	}
	if e = cmd.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e != nil {
			t.Fatal("production main exited without terminal receipt", e, errOut.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SIGTERM did not stop worker promptly")
	}
	var receipt map[string]any
	if e = json.Unmarshal(out.Bytes(), &receipt); e != nil {
		t.Fatal(e, out.String())
	}
	if receipt["status"] != "unknown" || receipt["reason"] != "deadline-or-cancel" || receipt["assessment"] != "not-submitted" {
		t.Fatal(receipt)
	}
	saved, e := workerCommand(t, s, "worker-inspect", "-id", receipt["receipt"].(string))
	if e != nil || saved["status"] != "unknown" {
		t.Fatal(saved, e)
	}
	// A killed descendant can briefly remain a zombie until the host init
	// reaps it. Neither a zombie nor a missing process can execute code.
	for _, pid := range pids {
		waitUntil := time.Now().Add(time.Second)
		for {
			alive, err := workerPIDExecuting(pid)
			if err != nil {
				t.Fatal(err)
			}
			if !alive {
				break
			}
			if time.Now().After(waitUntil) {
				t.Fatalf("worker process %d still executing after SIGTERM", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	pids = nil // do not signal a later unrelated process using a recycled PID
}

func shellQuoteTest(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func workerPIDExecuting(pid int) (bool, error) {
	b, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	fields := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
	if len(fields) < 1 {
		return false, errors.New("invalid fixture proc stat")
	}
	return fields[0] != "Z" && fields[0] != "X", nil
}

func TestReadOnlyWorkerStoreRefusesBeforeExecution(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged Linux permissions")
	}
	s, view := workerFixture(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	body := []byte("#!/bin/sh\ntouch " + shellQuoteTest(marker) + "\n")
	path := filepath.Join(dir, "worker")
	if e := os.WriteFile(path, body, 0700); e != nil {
		t.Fatal(e)
	}
	g, e := workerCommand(t, s, "worker-grant", "-id", string(view), "-worker-sha256", workerDigest(body), "-operator", "fixture", "-timeout-seconds", "1", "-output-bytes", "256", "-allow")
	if e != nil {
		t.Fatal(e)
	}
	n := fileCount(t, s)
	if e = os.Chmod(s.Dir, 0500); e != nil {
		t.Fatal(e)
	}
	defer os.Chmod(s.Dir, 0700)
	if _, e = workerCommand(t, s, "worker-run", "-id", g["grant"].(string), "-worker", path, "-allow"); e == nil || fileCount(t, s) != n {
		t.Fatal("read-only store dispatched")
	}
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("worker launched before storage preflight", e)
	}
}
