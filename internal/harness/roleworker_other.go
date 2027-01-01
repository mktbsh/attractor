//go:build !linux

package harness

import (
	"context"
	"errors"
	"os/exec"
)

// PinWorker already rejects native execution outside Linux. Keep portable
// inspect/draft/seal commands buildable on other systems.
func runWorkerCommand(context.Context, *exec.Cmd) error {
	return errors.New("native role worker execution is supported on Linux only")
}

func runPinnedWorkerCommand(context.Context, func() *exec.Cmd) error {
	return errors.New("native role worker execution is supported on Linux only")
}
