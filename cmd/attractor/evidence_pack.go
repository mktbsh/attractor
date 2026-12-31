package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/mktbsh/attractor/internal/evidence"
)

// Operator-only private transfer. A digest is an address, not permission to
// distribute its reachable contents. Never invoke from a role worker or
// automatically export private evidence to a model, network or public file.
func evidencePackCLI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("evidence commands: export, verify-pack, restore")
	}
	want := map[string]bool{"id": false}
	switch args[0] {
	case "export":
		want["store"] = false
		want["out"] = false
	case "verify-pack":
		want["pack"] = false
	case "restore":
		want["pack"] = false
		want["out"] = false
	default:
		return errors.New("unknown evidence pack command")
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			return errors.New("expected private evidence selector")
		}
		key, value, has := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		seen, ok := want[key]
		if !ok || seen {
			return errors.New("unexpected or duplicate evidence selector")
		}
		if !has {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") {
				return errors.New("missing evidence selector value")
			}
			value = args[i]
		}
		if value == "" {
			return errors.New("empty evidence selector")
		}
		want[key] = true
	}
	for _, seen := range want {
		if !seen {
			return errors.New("missing required evidence selector")
		}
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	f.SetOutput(errOut)
	dir := f.String("store", "", "private evidence source store")
	id := f.String("id", "", "explicit expected root SHA-256")
	pack := f.String("pack", "", "private existing pack file")
	dest := f.String("out", "", "new private destination; never overwrite")
	if e := f.Parse(args[1:]); e != nil || f.NArg() != 0 {
		return errors.New("invalid evidence pack flags")
	}
	var report evidence.PackReport
	var e error
	root := evidence.Digest(*id)
	switch args[0] {
	case "export":
		report, e = (evidence.Store{Dir: *dir}).ExportPack(ctx, root, *dest)
	case "verify-pack":
		report, e = evidence.VerifyPack(ctx, *pack, root)
	case "restore":
		report, e = evidence.RestorePack(ctx, *pack, root, *dest)
	}
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(report)
}
