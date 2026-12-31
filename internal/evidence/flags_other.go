//go:build !unix || aix

package evidence

// The portable path still rejects special files and symlinks before open, then
// compares the descriptor's identity. As documented, the directory is trusted.
const readFlags = 0
