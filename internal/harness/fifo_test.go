//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package harness

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCheckerRejectsFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checker")
	must(t, syscall.Mkfifo(path, 0700))
	start := time.Now()
	if _, e := executable(path, strings.Repeat("a", 64)); e == nil {
		t.Fatal("FIFO accepted")
	}
	if _, e := PinWorker(path, strings.Repeat("a", 64)); e == nil {
		t.Fatal("worker FIFO accepted")
	}
	if time.Since(start) > time.Second {
		t.Fatal("FIFO check blocked")
	}
}
