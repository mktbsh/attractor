//go:build !linux

package capsule

import (
	"errors"
	"os/exec"
)

func checkPlatform() error  { return errors.New("trusted capsule native runner currently Linux-only") }
func configure(c *exec.Cmd) {}
