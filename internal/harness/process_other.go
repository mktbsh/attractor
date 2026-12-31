//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package harness

import "os/exec"

func configureProcess(c *exec.Cmd) {}
