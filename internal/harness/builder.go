package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const MaxBuilderBundle = 512 << 10
const builderTotalBytes = 32 << 20
const builderFiles = 2048

type BuilderSource struct {
	Commit string
	Tree   string
	Files  []BuilderFile
	raw    []byte
}
type BuilderFile struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
	data   []byte
}
type BuilderChange struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type BuilderArtifact struct {
	Commit       string          `json:"commit"`
	Tree         string          `json:"tree"`
	Parent       string          `json:"parent"`
	BundleBase64 string          `json:"bundle_base64"`
	BundleSHA256 string          `json:"bundle_sha256"`
	BundleBytes  int             `json:"bundle_bytes"`
	Changes      []BuilderChange `json:"changes"`
}
type BuilderRun struct {
	Process  WorkerResult
	Artifact *BuilderArtifact
	Reason   string
}

// ValidateBuilderPaths accepts only existing regular source files; no
// additions, deletions, symlinks, metadata files or permission changes.
func ValidateBuilderPaths(paths []string) error {
	if len(paths) < 1 || len(paths) > 32 || !slices.IsSorted(paths) {
		return errors.New("builder paths must be 1..32 sorted unique paths")
	}
	for i, p := range paths {
		if !validPath(p) || (i > 0 && paths[i-1] == p) {
			return errors.New("unsafe or duplicate builder path")
		}
		// No Git attributes/config changes that can alter import semantics.
		for _, name := range strings.Split(p, "/") {
			lower := strings.ToLower(name)
			if lower == ".git" || lower == ".gitattributes" || lower == ".gitmodules" || lower == ".gitignore" {
				return errors.New("Git metadata editing is not supported")
			}
		}
	}
	return nil
}

// ReadBuilderSource captures only approved commit/tree/regular blob bytes
// from a trusted source repository. No working-tree files/config/refs,
// parents' tree/blob data, or private remote information is copied.
func ReadBuilderSource(ctx context.Context, g Git, base string) (BuilderSource, error) {
	var src BuilderSource
	if e := ctx.Err(); e != nil {
		return src, e
	}
	tree, e := GitTree(ctx, g, base)
	if e != nil {
		return src, e
	}
	raw, e := g.call(ctx, "cat-file", "commit", base)
	if e != nil {
		return src, e
	}
	rows, e := g.call(ctx, "ls-tree", "--full-tree", "-r", "-z", base)
	if e != nil {
		return src, e
	}
	src = BuilderSource{Commit: base, Tree: tree, raw: raw, Files: []BuilderFile{}}
	total := 0
	for _, row := range bytes.Split(rows, []byte{0}) {
		if len(row) == 0 {
			continue
		}
		if e := ctx.Err(); e != nil {
			return BuilderSource{}, e
		}
		h, p, ok := bytes.Cut(row, []byte("\t"))
		fields := strings.Fields(string(h))
		name := string(p)
		if !ok || len(fields) != 3 || !validPath(name) || !oidRE.MatchString(fields[2]) || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
			return BuilderSource{}, errors.New("builder snapshot requires safe regular files")
		}
		data, e := g.call(ctx, "cat-file", "blob", fields[2])
		if e != nil {
			return BuilderSource{}, e
		}
		total += len(data)
		if total > builderTotalBytes || len(src.Files) >= builderFiles {
			return BuilderSource{}, errors.New("builder snapshot exceeds bounded size")
		}
		src.Files = append(src.Files, BuilderFile{Path: name, Mode: fields[0], SHA256: digest(data), data: data})
	}
	slices.SortFunc(src.Files, func(a, b BuilderFile) int { return strings.Compare(a.Path, b.Path) })
	return src, nil
}
func (s BuilderSource) CheckPaths(paths []string) error {
	if e := ValidateBuilderPaths(paths); e != nil {
		return e
	}
	for _, p := range paths {
		i, ok := slices.BinarySearchFunc(s.Files, p, func(f BuilderFile, p string) int { return strings.Compare(f.Path, p) })
		if !ok || i >= len(s.Files) {
			return errors.New("builder grant path not in approved source")
		}
	}
	return nil
}

type boundedBytes struct {
	buffer bytes.Buffer
	max    int
}

func (b *boundedBytes) Write(p []byte) (int, error) {
	if len(p) > b.max-b.buffer.Len() {
		return 0, errors.New("bounded Git plumbing output exceeded")
	}
	return b.buffer.Write(p)
}

const artifactGit = "/usr/bin/git"

// boundedBytes has no promoted io.ReaderFrom, so the os/exec pipe
// cannot bypass its byte limit via io.Copy fast paths.
// Only invoke Git in controller-created repositories, never a worker-
// modified .git directory. Avoid filters by hashing raw bytes and building
// an index with explicit cacheinfo. Do not run checkout hooks or templates.
func artifactGitCall(ctx context.Context, repo, home string, input []byte, args ...string) ([]byte, error) {
	sub, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	argv := append([]string{"--no-replace-objects", "--literal-pathspecs", "-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-C", repo}, args...)
	cmd := exec.Command(artifactGit, argv...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "TMPDIR=" + home, "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_AUTHOR_NAME=Attractor", "GIT_AUTHOR_EMAIL=attractor@example.invalid", "GIT_COMMITTER_NAME=Attractor", "GIT_COMMITTER_EMAIL=attractor@example.invalid", "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z"}
	cmd.Stdin = bytes.NewReader(input)
	capture := &boundedBytes{max: 1 << 20}
	cmd.Stdout = capture
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	if e := runWorkerCommand(sub, cmd); e != nil {
		return nil, errors.New("trusted local Git plumbing failed")
	}
	return capture.buffer.Bytes(), nil
}
func initArtifactRepo(ctx context.Context, path, home string, src BuilderSource) error {
	if e := os.Mkdir(path, 0700); e != nil {
		return e
	}
	format := "sha1"
	if len(src.Commit) == 64 {
		format = "sha256"
	}
	_, e := artifactGitCall(ctx, path, home, nil, "init", "--quiet", "--template=", "--object-format="+format)
	return e
}
func buildArtifactTree(ctx context.Context, repo, home string, files []BuilderFile, materialize bool) (string, error) {
	var index bytes.Buffer
	for _, f := range files {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		b, e := artifactGitCall(ctx, repo, home, f.data, "hash-object", "-w", "--stdin", "--no-filters")
		if e != nil {
			return "", e
		}
		oid := strings.TrimSpace(string(b))
		if !oidRE.MatchString(oid) {
			return "", errors.New("invalid artifact blob identity")
		}
		fmt.Fprintf(&index, "%s %s\t%s\x00", f.Mode, oid, f.Path)
		if materialize {
			path := filepath.Join(repo, filepath.FromSlash(f.Path))
			if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
				return "", e
			}
			mode := os.FileMode(0600)
			if f.Mode == "100755" {
				mode = 0700
			}
			if e = os.WriteFile(path, f.data, mode); e != nil {
				return "", e
			}
		}
	}
	if _, e := artifactGitCall(ctx, repo, home, index.Bytes(), "update-index", "-z", "--index-info"); e != nil {
		return "", e
	}
	b, e := artifactGitCall(ctx, repo, home, nil, "write-tree")
	return strings.TrimSpace(string(b)), e
}
func installExactBase(ctx context.Context, repo, home string, src BuilderSource) error {
	tree, e := buildArtifactTree(ctx, repo, home, src.Files, true)
	if e != nil || tree != src.Tree {
		return errors.New("cannot reconstruct exact frozen source tree")
	}
	raw, e := artifactGitCall(ctx, repo, home, src.raw, "hash-object", "-t", "commit", "-w", "--stdin")
	if e != nil || strings.TrimSpace(string(raw)) != src.Commit {
		return errors.New("cannot reconstruct exact frozen source commit")
	}
	if e = os.WriteFile(filepath.Join(repo, ".git", "shallow"), []byte(src.Commit+"\n"), 0600); e != nil {
		return e
	}
	if _, e = artifactGitCall(ctx, repo, home, nil, "update-ref", "--no-deref", "HEAD", src.Commit); e != nil {
		return e
	}
	return nil
}

// The worker gets a parentless synthetic commit of the exact approved tree.
// The original commit's raw author/message/parent metadata is kept in the
// controller only. The role brief still identifies the approved source SHA.
func installWorkerBase(ctx context.Context, repo, home string, src BuilderSource) error {
	tree, e := buildArtifactTree(ctx, repo, home, src.Files, true)
	if e != nil || tree != src.Tree {
		return errors.New("cannot reconstruct exact worker source tree")
	}
	raw, e := artifactGitCall(ctx, repo, home, []byte("Attractor synthetic worker base\n"), "commit-tree", tree)
	if e != nil {
		return e
	}
	commit := strings.TrimSpace(string(raw))
	if !oidRE.MatchString(commit) || commit == src.Commit {
		return errors.New("invalid synthetic worker base")
	}
	_, e = artifactGitCall(ctx, repo, home, nil, "update-ref", "--no-deref", "HEAD", commit)
	return e
}

// Validate the submitted filesystem as data only. Root constrains path
// resolution beneath the private directory; Lstat + nonblocking nofollow
// open reject links and special files. We do not traverse worker .git.
// This is not safe against an actively hostile same-UID process or mounts.
func collectBuilderChanges(ctx context.Context, repo string, src BuilderSource, allowed []string) ([]BuilderFile, []BuilderChange, error) {
	root, e := os.OpenRoot(repo)
	if e != nil {
		return nil, nil, e
	}
	defer root.Close()
	files := slices.Clone(src.Files)
	source := map[string]int{}
	for i, f := range files {
		source[f.Path] = i
	}
	changed := []BuilderChange{}
	seen := map[string]bool{}
	total, count, entries := 0, 0, 0
	dirs := map[string]bool{".": true}
	for _, f := range files {
		d := filepath.ToSlash(filepath.Dir(f.Path))
		for d != "." {
			dirs[d] = true
			d = filepath.ToSlash(filepath.Dir(d))
		}
	}
	visit := func(path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries++
		if entries > builderFiles*2+1 {
			return errors.New("worker output entry count exceeded")
		}
		st, e := root.Lstat(path)
		if e != nil {
			return e
		}
		if path == ".git" {
			if !st.IsDir() {
				return errors.New("worker Git metadata is not a real directory")
			}
			// Never interpret or transfer worker-owned Git state.
			return fs.SkipDir
		}
		if st.IsDir() {
			if !dirs[path] {
				return errors.New("unexpected worker directory")
			}
			return nil
		}
		i, ok := source[path]
		if !ok || !validPath(path) || !st.Mode().IsRegular() {
			return errors.New("unexpected or unsafe worker file")
		}
		f := files[i]
		mode := os.FileMode(0600)
		if f.Mode == "100755" {
			mode = 0700
		}
		if st.Mode().Perm() != mode || st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
			return errors.New("builder file mode changed")
		}
		if st.Size() > limit {
			return errors.New("worker file too large")
		}
		count++
		if count > builderFiles {
			return errors.New("worker file count exceeded")
		}
		file, e := openArtifactFile(root, path)
		if e != nil {
			return e
		}
		after, e := file.Stat()
		if e != nil || !after.Mode().IsRegular() || !os.SameFile(st, after) || after.Mode() != st.Mode() {
			file.Close()
			return errors.New("worker file identity changed")
		}
		data, e := readLimited(file)
		file.Close()
		if e != nil {
			return e
		}
		total += len(data)
		if total > builderTotalBytes {
			return errors.New("worker output tree too large")
		}
		seen[path] = true
		h := digest(data)
		if h == f.SHA256 {
			return nil
		}
		if !slices.Contains(allowed, path) {
			return errors.New("worker edited outside allowed paths")
		}
		changed = append(changed, BuilderChange{Path: path, Mode: f.Mode, Before: f.SHA256, After: h})
		files[i].SHA256 = h
		files[i].data = data
		return nil
	}
	var walk func(string) error
	walk = func(dir string) error {
		f, e := root.Open(dir)
		if e != nil {
			return e
		}
		defer f.Close()
		for {
			ds, e := f.ReadDir(128)
			for _, d := range ds {
				if err := ctx.Err(); err != nil {
					return err
				}
				path := filepath.ToSlash(filepath.Join(dir, d.Name()))
				if err := visit(path); err != nil {
					if err == fs.SkipDir {
						continue
					}
					return err
				}
				if d.IsDir() {
					if err := walk(path); err != nil {
						return err
					}
				}
			}
			if e == io.EOF {
				return nil
			}
			if e != nil {
				return e
			}
		}
	}
	e = walk(".")
	if e != nil {
		return nil, nil, e
	}
	if len(seen) != len(files) {
		return nil, nil, errors.New("worker removed a source file")
	}
	if len(changed) == 0 {
		return nil, nil, errors.New("worker made no allowed content change")
	}
	slices.SortFunc(changed, func(a, b BuilderChange) int { return strings.Compare(a.Path, b.Path) })
	return files, changed, nil
}

// RunBuilder launches the exact pinned worker once in an independent
// shallow private repo. It never runs a Git command in that repo after
// the worker. The controller rebuilds the allowed resulting content in a
// second private repo and exports a direct child of the approved base.
func (p PinnedWorker) RunBuilder(ctx context.Context, src BuilderSource, allowed []string, brief []byte, timeout, output int) (BuilderRun, error) {
	var r BuilderRun
	if runtime.GOOS != "linux" {
		return r, errors.New("native builder is Linux-only")
	}
	if e := src.CheckPaths(allowed); e != nil {
		return r, e
	}
	root, e := os.MkdirTemp("/tmp", "attractor-builder-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(root)
	home := filepath.Join(root, "private-home")
	if e = os.Mkdir(home, 0700); e != nil {
		return r, e
	}
	work := filepath.Join(root, "worker-repo")
	if e = initArtifactRepo(ctx, work, home, src); e != nil {
		return r, e
	}
	if e = installWorkerBase(ctx, work, home, src); e != nil {
		return r, e
	}
	if e = ctx.Err(); e != nil {
		return r, e
	}
	rootInfo, e := os.Lstat(root)
	if e != nil {
		return r, e
	}
	workInfo, e := os.Lstat(work)
	if e != nil {
		return r, e
	}
	r.Process, e = p.runIn(ctx, root, work, home, brief, timeout, output, true)
	if e != nil {
		return r, e
	}
	if r.Process.Status != "completed" {
		r.Reason = "worker-" + r.Process.Reason
		return r, nil
	}
	if ctx.Err() != nil {
		r.Reason = "artifact-setup-error"
		return r, nil
	}
	rootAfter, e := os.Lstat(root)
	if e != nil || !rootAfter.IsDir() || !os.SameFile(rootInfo, rootAfter) {
		r.Reason = "invalid-artifact"
		return r, nil
	}
	workAfter, e := os.Lstat(work)
	if e != nil || !workAfter.IsDir() || !os.SameFile(workInfo, workAfter) {
		r.Reason = "invalid-artifact"
		return r, nil
	}
	files, changes, e := collectBuilderChanges(ctx, work, src, allowed)
	if e != nil {
		r.Reason = "invalid-artifact"
		return r, nil
	}
	// Use a separate repository and private home, not worker-mutated
	// configuration, filters, hooks, objects, index, or refs.
	ctrlRoot, e := os.MkdirTemp("/tmp", "attractor-artifact-controller-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(ctrlRoot)
	ctrl := filepath.Join(ctrlRoot, "controller-repo")
	ctrlHome := filepath.Join(ctrlRoot, "controller-home")
	if e = os.Mkdir(ctrlHome, 0700); e != nil {
		return r, e
	}
	if e = initArtifactRepo(ctx, ctrl, ctrlHome, src); e != nil {
		return r, e
	}
	if e = installExactBase(ctx, ctrl, ctrlHome, src); e != nil {
		return r, e
	}
	tree, e := buildArtifactTree(ctx, ctrl, ctrlHome, files, false)
	if e != nil || tree == src.Tree {
		return r, errors.New("cannot reconstruct candidate tree")
	}
	candidate, e := artifactGitCall(ctx, ctrl, ctrlHome, []byte("Attractor candidate (unreviewed)\n"), "commit-tree", tree, "-p", src.Commit)
	if e != nil {
		return r, e
	}
	commit := strings.TrimSpace(string(candidate))
	if !oidRE.MatchString(commit) || commit == src.Commit {
		return r, errors.New("invalid candidate identity")
	}
	if _, e = artifactGitCall(ctx, ctrl, ctrlHome, nil, "update-ref", "refs/heads/attractor-candidate", commit); e != nil {
		return r, e
	}
	// Export only new commit/tree/blob objects relative to the exact base.
	// Bound bundle bytes via stdout, avoiding an unbounded file.
	bundle, e := artifactGitCall(ctx, ctrl, ctrlHome, nil, "bundle", "create", "-", "refs/heads/attractor-candidate", "^"+src.Commit)
	if e != nil {
		r.Reason = "artifact-limit-or-export-error"
		return r, nil
	}
	// The bundle prerequisite's human-readable subject is advisory.
	// Preserve its exact object identity and pack; replace only the
	// description so the source's commit message is not disclosed.
	bundle, e = redactBundleSubject(bundle, src.Commit)
	if e != nil {
		r.Reason = "artifact-limit-or-export-error"
		return r, nil
	}
	if len(bundle) > MaxBuilderBundle {
		r.Reason = "artifact-limit"
		return r, nil
	}
	r.Artifact = &BuilderArtifact{Commit: commit, Tree: tree, Parent: src.Commit, BundleBase64: base64.StdEncoding.EncodeToString(bundle), BundleSHA256: digest(bundle), BundleBytes: len(bundle), Changes: changes}
	return r, nil
}

func redactBundleSubject(raw []byte, base string) ([]byte, error) {
	header, pack, ok := bytes.Cut(raw, []byte("\n\n"))
	if !ok || !bytes.HasPrefix(pack, []byte("PACK")) {
		return nil, errors.New("invalid controller bundle")
	}
	rows := strings.Split(string(header), "\n")
	count := 0
	for i, row := range rows {
		if strings.HasPrefix(row, "-"+base+" ") {
			rows[i] = "-" + base + " Attractor approved prerequisite"
			count++
		}
	}
	if count != 1 {
		return nil, errors.New("missing unique bundle prerequisite")
	}
	return append([]byte(strings.Join(rows, "\n")+"\n\n"), pack...), nil
}

// VerifyBuilderArtifact checks saved bundle framing and raw digest without
// executing a pack or importing an object. An imported commit must still
// be checked against the original Git repository using VerifyBuilderCommit.
func VerifyBuilderArtifact(a BuilderArtifact, base, tree string, allowed []string) ([]byte, error) {
	if e := ValidateBuilderPaths(allowed); e != nil {
		return nil, e
	}
	if a.Parent != base || len(a.Commit) != len(base) || len(a.Tree) != len(tree) || !oidRE.MatchString(a.Commit) || !oidRE.MatchString(a.Tree) || a.Commit == base || a.Tree == tree || len(a.Changes) < 1 || len(a.Changes) > len(allowed) {
		return nil, errors.New("invalid artifact identity or change roster")
	}
	last := ""
	for _, c := range a.Changes {
		if !slices.Contains(allowed, c.Path) || last >= c.Path || (c.Mode != "100644" && c.Mode != "100755") || !sha256RE.MatchString(c.Before) || !sha256RE.MatchString(c.After) || c.Before == c.After {
			return nil, errors.New("invalid artifact change claim")
		}
		last = c.Path
	}
	raw, e := base64.StdEncoding.Strict().DecodeString(a.BundleBase64)
	if e != nil || base64.StdEncoding.EncodeToString(raw) != a.BundleBase64 || len(raw) != a.BundleBytes || len(raw) < 1 || len(raw) > MaxBuilderBundle || digest(raw) != a.BundleSHA256 {
		return nil, errors.New("invalid artifact bundle digest/size")
	}
	header, pack, ok := bytes.Cut(raw, []byte("\n\n"))
	if !ok || len(header) > 4096 || !bytes.HasPrefix(pack, []byte("PACK")) {
		return nil, errors.New("invalid Git bundle header")
	}
	rows := strings.Split(string(header), "\n")
	format := "sha1"
	if len(base) == 64 {
		format = "sha256"
	}
	if rows[0] == "# v3 git bundle" {
		if len(rows) != 4 || rows[1] != "@object-format="+format {
			return nil, errors.New("invalid bundle format")
		}
		rows = append(rows[:1], rows[2:]...)
	} else if rows[0] != "# v2 git bundle" || format != "sha1" {
		return nil, errors.New("unsupported bundle format")
	}
	if len(rows) != 3 || !strings.HasPrefix(rows[1], "-"+base+" ") || rows[2] != a.Commit+" refs/heads/attractor-candidate" {
		return nil, errors.New("bundle does not reference exact base and candidate")
	}
	return raw, nil
}

// VerifyBuilderCommit checks an explicitly imported candidate in a trusted
// user-selected Git repository using only read-only plumbing. It does not
// import, fetch, run a checker or approve a submission.
func VerifyBuilderCommit(ctx context.Context, g Git, base, baseTree string, a BuilderArtifact, allowed []string) error {
	if _, e := VerifyBuilderArtifact(a, base, baseTree, allowed); e != nil {
		return e
	}
	bt, e := GitTree(ctx, g, base)
	if e != nil || bt != baseTree {
		return errors.New("frozen base tree mismatch")
	}
	ct, e := GitTree(ctx, g, a.Commit)
	if e != nil || ct != a.Tree {
		return errors.New("imported candidate tree mismatch")
	}
	parent, e := g.call(ctx, "rev-list", "--parents", "-n", "1", a.Commit)
	if e != nil || strings.TrimSpace(string(parent)) != a.Commit+" "+base {
		return errors.New("candidate must be exact direct child of base")
	}
	paths, e := g.call(ctx, "diff-tree", "--no-commit-id", "--no-renames", "--ignore-submodules=none", "--name-only", "-r", "-z", base, a.Commit)
	if e != nil {
		return e
	}
	names := strings.Split(strings.TrimSuffix(string(paths), "\x00"), "\x00")
	slices.Sort(names)
	if len(names) != len(a.Changes) {
		return errors.New("candidate changed path count differs")
	}
	for i, c := range a.Changes {
		if names[i] != c.Path {
			return errors.New("candidate changed path differs")
		}
		bm, e := FileMode(ctx, g, base, c.Path)
		if e != nil || bm != c.Mode {
			return errors.New("candidate source mode differs")
		}
		cm, e := FileMode(ctx, g, a.Commit, c.Path)
		if e != nil || cm != c.Mode {
			return errors.New("candidate mode differs")
		}
		bh, e := BlobDigest(ctx, g, base, c.Path)
		if e != nil || bh != c.Before {
			return errors.New("candidate source blob differs")
		}
		ch, e := BlobDigest(ctx, g, a.Commit, c.Path)
		if e != nil || ch != c.After {
			return errors.New("candidate changed blob differs")
		}
	}
	return nil
}
