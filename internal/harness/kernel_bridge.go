package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
)

// OpenRegularInput opens a bounded-type candidate input without blocking on FIFOs on Unix.
func OpenRegularInput(path string) (*os.File, error) { return openRegular(path) }

// ResolveGitCommit checks the exact object identity against the trusted local repository.
func ResolveGitCommit(ctx context.Context, g Git, sha string) error { return g.commit(ctx, sha) }
func Descendant(ctx context.Context, g Git, base, sha string) bool  { return g.ancestor(ctx, base, sha) }
func ChangedOnly(ctx context.Context, g Git, base, sha, path string) bool {
	return g.changedOnly(ctx, base, sha, path)
}
func GitTree(ctx context.Context, g Git, sha string) (string, error) {
	if e := g.commit(ctx, sha); e != nil {
		return "", e
	}
	b, e := g.call(ctx, "rev-parse", sha+"^{tree}")
	return strings.TrimSpace(string(b)), e
}
func GitHistory(ctx context.Context, g Git, base, sha string) ([]string, error) {
	b, e := g.call(ctx, "rev-list", base+".."+sha)
	return strings.Fields(string(b)), e
}
func FileMode(ctx context.Context, g Git, sha, path string) (string, error) {
	b, e := g.call(ctx, "ls-tree", "--full-tree", "-z", sha, "--", path)
	if e != nil {
		return "", e
	}
	s := strings.Fields(string(b))
	if len(s) < 3 || (s[0] != "100644" && s[0] != "100755") || s[1] != "blob" {
		return "", errors.New("not regular file")
	}
	return s[0], nil
}
func BlobDigest(ctx context.Context, g Git, sha, path string) (string, error) {
	b, reason, e := g.blob(ctx, sha, path)
	if e != nil {
		return "", e
	}
	if reason != "" {
		return "", errors.New(reason)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// PrepareOracle pins and copies the evaluator once per authorized experiment execution.
// Checks always use frozen identity and committed candidate snapshots.
func PrepareOracle(ctx context.Context, x External) (func(context.Context, Git, string, Check) Observation, error) {
	pin, e := getRuntime(ctx, &x)
	if e != nil {
		return nil, e
	}
	return func(ctx context.Context, g Git, sha string, c Check) Observation {
		return runExecutable(ctx, g, sha, c, x, pin)
	}, nil
}

// MaterializeSnapshot copies committed regular Git blobs into an empty private directory.
func MaterializeSnapshot(ctx context.Context, g Git, sha, dir string) error {
	return snapshot(ctx, g, sha, dir)
}
