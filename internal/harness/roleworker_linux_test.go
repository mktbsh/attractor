//go:build linux

package harness

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Keep the actual executable open for writing to force Linux's ETXTBSY
// before the script can run. This deterministically exercises the same
// start error seen when two pinned workers fork concurrently.
func TestPinnedWorkerRetriesOnlyBusyStart(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "worker")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf x >> count\ncat\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	busy, err := os.OpenFile(program, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var stdout bytes.Buffer
	created := 0
	err = runPinnedWorkerCommand(ctx, func() *exec.Cmd {
		created++
		if created == 2 {
			if err := busy.Close(); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(program)
		cmd.Dir = dir
		cmd.Stdin = bytes.NewReader([]byte("exact input"))
		cmd.Stdout = &stdout
		return cmd
	})
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || created != 2 {
		t.Fatalf("want one busy start and one actual nonzero exit; attempts=%d err=%v", created, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "count"))
	if err != nil || string(data) != "x" || stdout.String() != "exact input" {
		t.Fatalf("worker ran more than once or input changed: marker=%q stdout=%q err=%v", data, stdout.String(), err)
	}
}

func TestPinnedWorkerBusyStartIsBounded(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "worker")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf x >> count\n"), 0700); err != nil {
		t.Fatal(err)
	}
	busy, err := os.OpenFile(program, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	makeCommand := func() *exec.Cmd {
		cmd := exec.Command(program)
		cmd.Dir = dir
		return cmd
	}
	attempts := 0
	err = runPinnedWorkerCommand(context.Background(), func() *exec.Cmd {
		attempts++
		return makeCommand()
	})
	if !errors.Is(err, syscall.ETXTBSY) || attempts != 8 {
		t.Fatalf("persistent busy start must stay failed and bounded: attempts=%d err=%v", attempts, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts = 0
	err = runPinnedWorkerCommand(ctx, func() *exec.Cmd {
		attempts++
		if attempts == 2 {
			cancel()
		}
		return makeCommand()
	})
	if !errors.Is(err, context.Canceled) || attempts != 2 {
		t.Fatalf("canceled startup must not run: attempts=%d err=%v", attempts, err)
	}

	if _, err := os.Stat(filepath.Join(dir, "count")); !os.IsNotExist(err) {
		t.Fatalf("unexpected execution of busy/canceled program: %v", err)
	}
}

func TestPinnedWorkerDoesNotRetryOtherStartErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	attempts := 0
	err := runPinnedWorkerCommand(context.Background(), func() *exec.Cmd {
		attempts++
		return exec.Command(missing)
	})
	if !errors.Is(err, os.ErrNotExist) || attempts != 1 {
		t.Fatalf("non-busy start failure must not retry: attempts=%d err=%v", attempts, err)
	}
}
