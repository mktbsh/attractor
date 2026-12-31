//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package harness

import (
	"errors"
	"os"
	"os/exec"
)

func openRegular(path string) (*os.File, error) {
	s, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !s.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return os.Open(path)
}
func configureProcess(c *exec.Cmd) {}
