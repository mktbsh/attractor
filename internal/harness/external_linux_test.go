//go:build linux

package harness

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExecutableCleansOriginalProcessGroupAndAvoidsCallerTMPDIR(t *testing.T) {
	g, p, ids := fixture(t)
	// A non-hostile checker returning normally but leaving a same-group child
	// with redirected output must not affect the next worldline.
	marker := filepath.Join(t.TempDir(), "late-write")
	path := checkScript(t, `set -eu
test -z "${OPENAI_API_KEY-}"
case "$PWD" in /tmp/attractor-eval-*) ;; *) exit 9;; esac
test ! -e "$1/.git"
(sleep 1; printf late > "`+marker+`") >/dev/null 2>&1 </dev/null &
printf '{"value":443,"signal":"measured"}'`)
	x := contractFor(t, path)
	ctx := WithRuntime(context.Background(), Runtime{Checker: path, Allowed: true})
	pin, e := getRuntime(ctx, x)
	must(t, e)
	t.Setenv("TMPDIR", g.Repo)
	t.Setenv("OPENAI_API_KEY", "dummy-not-real")
	o := runExecutable(ctx, g, ids["cache"], p.Checks[0], *x, pin)
	if o.Status != "pass" {
		t.Fatal(o)
	}
	time.Sleep(1300 * time.Millisecond)
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("same-group child survived normal checker exit", e)
	}
}
