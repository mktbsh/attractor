//go:build linux || darwin

package evidence

import (
	"os"
	"syscall"
	"testing"
)

func TestRejectFIFO(t *testing.T) {
	s := Store{t.TempDir()}
	id := put(t, s, node("1"))
	if err := os.Remove(s.path(id)); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(s.path(id), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := s.Get(id)
	requireBad(t, err)
	_, err = s.Put(node("1"))
	requireBad(t, err)
}
