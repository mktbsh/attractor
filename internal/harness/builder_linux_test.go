//go:build linux

package harness

import (
	"context"
	"io"
	"os/exec"
	"testing"
	"time"
)

func TestBuilderBoundedGitPipeDoesNotPromoteReadFrom(t *testing.T) {
	const max = 8192
	capture := &boundedBytes{max: max}
	if _, ok := any(capture).(io.ReaderFrom); ok {
		t.Fatal("bounded writer permits bypass")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.Command("/usr/bin/head", "-c", "1048576", "/dev/zero")
	cmd.Stdout = capture
	cmd.WaitDelay = time.Second
	if err := runWorkerCommand(ctx, cmd); err == nil {
		t.Fatal("oversized pipe succeeded")
	}
	if n := capture.buffer.Len(); n > max {
		t.Fatalf("buffer exceeded cap: %d > %d", n, max)
	}
}
