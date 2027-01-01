//go:build linux

package harness

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

// Wait without reaping the direct child. The unreaped PID reserves the
// process-group identifier while we kill descendants; signaling a negative
// PID after Cmd.Wait could otherwise hit an unrelated reused group.
func waitWorkerExit(pid int) error {
	// Linux siginfo_t is 128 bytes on every supported architecture. Use a
	// naturally aligned buffer; we do not consume its contents. P_PID = 1.
	var info [16]uint64
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, 1, uintptr(pid), uintptr(unsafe.Pointer(&info)), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 {
			return errno
		}
		return nil
	}
}

// runWorkerCommand owns both the cancellation watcher and the direct child.
// Command must be made with exec.Command (no exec's internal context watcher).
func runWorkerCommand(ctx context.Context, c *exec.Cmd) error {
	if err := startWorkerCommand(ctx, c); err != nil {
		return err
	}
	return finishWorkerCommand(ctx, c)
}

func startWorkerCommand(ctx context.Context, c *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return c.Start()
}

// A parallel fork can temporarily inherit an unrelated writable fd for
// a just-copied pinned worker, even when that fd is close-on-exec. Linux
// rejects exec with ETXTBSY before the program runs. Only retry this
// Start error, using a fresh command (Start is single-use); never retry a
// successfully started process or any subsequent wait/cleanup/exit error.
// Backoff is bounded (127ms maximum sleep) and shares the original deadline.
func runPinnedWorkerCommand(ctx context.Context, newCommand func() *exec.Cmd) error {
	const attempts = 8
	for i := 0; ; i++ {
		c := newCommand()
		err := startWorkerCommand(ctx, c)
		if err == nil {
			return finishWorkerCommand(ctx, c)
		}
		if !errors.Is(err, syscall.ETXTBSY) || i == attempts-1 {
			return err
		}
		timer := time.NewTimer(time.Millisecond << i)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// Never reap the direct child until all negative-PID signals have finished.
func finishWorkerCommand(ctx context.Context, c *exec.Cmd) error {
	pid := c.Process.Pid
	stop := make(chan struct{})
	done := make(chan error, 1)
	killGroup := func() error {
		e := syscall.Kill(-pid, syscall.SIGKILL)
		if e == syscall.ESRCH {
			return nil
		}
		return e
	}
	go func() {
		var e error
		select {
		case <-ctx.Done():
			e = killGroup()
			if e != nil {
				_ = c.Process.Kill()
			}
		case <-stop:
		}
		done <- e
	}()
	observed := waitWorkerExit(pid)
	close(stop)
	cancelErr := <-done
	if observed != nil {
		// Could not establish the unreaped identity. Do not signal its
		// negative PID now; kill the owned Process handle, drain Wait,
		// and return unknown rather than claiming safe group cleanup.
		_ = c.Process.Kill()
		_ = c.Wait()
		return observed
	}
	cleanupErr := killGroup()
	result := c.Wait()
	if cleanupErr != nil || cancelErr != nil {
		return errors.Join(cleanupErr, cancelErr)
	}
	return result
}
