//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mktbsh/attractor/internal/evidence"
)

func TestRealEvidenceVerifySIGINTNoSuccess(t *testing.T) {
	// Create a valid 12 MiB bounded pack whose verification is long enough
	// to send the signal after its actual regular input descriptor opens.
	// No timing assumption about Go's startup or signal handler is needed.
	dir := t.TempDir()
	payload := json.RawMessage("\"" + strings.Repeat("x", 768<<10) + "\"")
	var parents []evidence.Digest
	var rows [][]byte
	total := 0
	for i := 0; i < 16; i++ {
		n := evidence.Node{Schema: 1, Kind: fmt.Sprintf("fixture-%d", i), Parents: []evidence.Digest{}, Payload: payload}
		b, e := json.Marshal(n)
		if e != nil {
			t.Fatal(e)
		}
		id := evidence.Digest(workerDigest(b))
		parents = append(parents, id)
		row, e := json.Marshal(mapLine{id, json.RawMessage(b)})
		if e != nil {
			t.Fatal(e)
		}
		rows = append(rows, row)
		total += len(b)
	}
	final := evidence.Node{Schema: 1, Kind: "fixture-root", Parents: parents, Payload: json.RawMessage("null")}
	b, e := json.Marshal(final)
	if e != nil {
		t.Fatal(e)
	}
	root := evidence.Digest(workerDigest(b))
	last, e := json.Marshal(mapLine{root, b})
	if e != nil {
		t.Fatal(e)
	}
	rows = append(rows, last)
	total += len(b)
	header, e := json.Marshal(evidence.PackMetadata{Schema: 1, Root: root, Nodes: len(rows), NodeBytes: total})
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "large-valid-pack")
	var all bytes.Buffer
	all.Write(header)
	all.WriteByte('\n')
	for _, row := range rows {
		all.Write(row)
		all.WriteByte('\n')
	}
	if e = os.WriteFile(path, all.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	// Same fully valid input must be verifiable absent interruption.
	if _, e = evidence.VerifyPack(context.Background(), path, root); e != nil {
		t.Fatal(e)
	}
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(bin, "-test.run=^TestRoleWorkerCLIChild$", "--", "evidence", "verify-pack", "-pack", path, "-id", string(root))
	cmd.Env = append(os.Environ(), "ATTRACTOR_TEST_ROLE_WORKER_CLI=1")
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer cmd.Process.Kill()
	deadline := time.Now().Add(5 * time.Second)
	opened := false
	for time.Now().Before(deadline) && !opened {
		fds, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", cmd.Process.Pid))
		for _, fd := range fds {
			actual, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", cmd.Process.Pid, fd.Name()))
			if actual == path {
				opened = true
				break
			}
		}
		if !opened {
			select {
			case e := <-done:
				t.Fatal("verification exited before interrupt", e)
			default:
			}
			time.Sleep(100 * time.Microsecond)
		}
	}
	if !opened {
		t.Fatal("verification never opened fixture")
	}
	if e = cmd.Process.Signal(syscall.SIGINT); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e == nil || out.Len() != 0 || !strings.Contains(errs.String(), "context canceled") {
			t.Fatal("interrupted verification reported success", e, out.String(), errs.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("verification ignored cancellation")
	}
}

type mapLine struct {
	ID   evidence.Digest `json:"id"`
	Node json.RawMessage `json:"node"`
}
