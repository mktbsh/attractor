//go:build unix && !aix

package evidence

import "syscall"

const readFlags = syscall.O_NONBLOCK | syscall.O_NOFOLLOW
