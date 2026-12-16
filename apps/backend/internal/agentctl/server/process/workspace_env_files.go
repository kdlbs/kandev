package process

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/subproc"
)

var (
	// ErrEnvFileConflict reports that the file changed after it was listed.
	ErrEnvFileConflict = errors.New("env file changed since it was read")
	// ErrEnvFileNotEditable reports a path that is not a discoverable
	// worktree or shared env file.
	ErrEnvFileNotEditable = errors.New("env file is not editable")
)

type envFileLimits struct {
	maxFiles int
	maxBytes int64
	maxDepth int
}

var defaultEnvFileLimits = envFileLimits{maxFiles: 100, maxBytes: 256 << 10, maxDepth: 6}

// envFileWriteMu serializes env file edits across every instance this process
// serves, so two saves against one hash cannot both succeed.
var envFileWriteMu sync.Mutex

var envFileSkippedDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".venv": true, "venv": true,
	"dist": true, "build": true, "target": true, ".next": true, "__pycache__": true,
}

func isEnvFileName(name string) bool {
	return name == ".env" || (strings.HasPrefix(name, ".env.") && len(name) > len(".env."))
}

// envFileTrackers returns the per-repository trackers of a multi-repository
// workspace, or the root tracker for a single-repository workspace.
func (m *Manager) envFileTrackers() []*WorkspaceTracker {
	root, repos := m.snapshotTrackers()
	if len(repos) > 0 {
		return repos
	}
	if root == nil {
		return nil
	}
	return []*WorkspaceTracker{root}
}

// ListEnvFiles discovers env files in every repository of the workspace.
func (m *Manager) ListEnvFiles(ctx context.Context) types.EnvFileListing {
	return listEnvFiles(ctx, m.envFileTrackers(), defaultEnvFileLimits)
}

// EditEnvFile applies req to one discovered env file.
func (m *Manager) EditEnvFile(ctx context.Context, req types.EnvFileEditRequest) (types.EnvFile, error) {
	return editEnvFile(ctx, m.envFileTrackers(), req)
}

func listEnvFiles(ctx context.Context, trackers []*WorkspaceTracker, limits envFileLimits) types.EnvFileListing {
	listing := types.EnvFileListing{Files: []types.EnvFile{}}
	for _, wt := range trackers {
		if wt == nil {
			continue
		}
		remaining := limits.maxFiles - len(listing.Files)
		files, truncated := discoverRepositoryEnvFiles(ctx, wt, limits, remaining)
		listing.Files = append(listing.Files, files...)
		listing.Truncated = listing.Truncated || truncated
	}
	return listing
}

// discoverRepositoryEnvFiles lists the env files of one repository worktree,
// following symlinked files and directories.
func discoverRepositoryEnvFiles(ctx context.Context, wt *WorkspaceTracker, limits envFileLimits, remaining int) ([]types.EnvFile, bool) {
	root := wt.resolvedWorkDir()
	walk := envFileWalk{ctx: ctx, limits: limits, remaining: remaining, visited: map[string]bool{}}
	walk.dir(root, "", 0)
	files := make([]types.EnvFile, 0, len(walk.paths))
	for _, rel := range walk.paths {
		file := readEnvFile(root, rel, limits.maxBytes)
		file.RepositoryName = wt.RepositoryName()
		files = append(files, file)
	}
	applyEnvFileGitStatus(ctx, wt, files)
	return files, walk.truncated
}

// envFileWalk collects env file paths in lexical order. Each resolved
// directory is visited once, so symlink cycles terminate.
type envFileWalk struct {
	ctx       context.Context
	limits    envFileLimits
	remaining int
	visited   map[string]bool
	paths     []string
	truncated bool
}

// dir walks one directory at depth; it returns false once the walk must stop.
func (w *envFileWalk) dir(abs, rel string, depth int) bool {
	if w.ctx.Err() != nil {
		return false
	}
	canonical := canonicalPath(abs)
	if w.visited[canonical] {
		return true
	}
	w.visited[canonical] = true
	entries, err := os.ReadDir(abs)
	if err != nil {
		return true
	}
	for _, entry := range entries {
		if !w.entry(abs, rel, depth, entry) {
			return false
		}
	}
	return true
}

func (w *envFileWalk) entry(abs, rel string, depth int, entry fs.DirEntry) bool {
	childAbs, childRel := filepath.Join(abs, entry.Name()), filepath.Join(rel, entry.Name())
	if entryIsDir(childAbs, entry) {
		if envFileSkippedDirs[entry.Name()] {
			return true
		}
		if depth+1 > w.limits.maxDepth {
			w.truncated = true
			return true
		}
		return w.dir(childAbs, childRel, depth+1)
	}
	if !isEnvFileName(entry.Name()) {
		return true
	}
	if len(w.paths) >= w.remaining {
		w.truncated = true
		return false
	}
	w.paths = append(w.paths, childRel)
	return true
}

// entryIsDir reports whether entry is a directory or a symlink to one.
func entryIsDir(path string, entry fs.DirEntry) bool {
	if entry.Type()&fs.ModeSymlink == 0 {
		return entry.IsDir()
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// envFileDepth counts the directory segments of rel, a path to a directory.
func envFileDepth(rel string) int {
	if rel == "." || rel == "" {
		return 0
	}
	return strings.Count(filepath.ToSlash(rel), "/") + 1
}

// applyEnvFileGitStatus sets Tracked and IgnoreStatus on files of one
// repository worktree.
func applyEnvFileGitStatus(ctx context.Context, wt *WorkspaceTracker, files []types.EnvFile) {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	tracked := trackedEnvFiles(ctx, wt, paths)
	candidates := make([]string, 0, len(files))
	for i := range files {
		files[i].Tracked = tracked[files[i].Path]
		if files[i].Kind == types.EnvFileKindWorktree && !files[i].Tracked {
			candidates = append(candidates, files[i].Path)
		}
	}
	ignored, ok := ignoredEnvFiles(ctx, wt, candidates)
	for i := range files {
		if files[i].Kind != types.EnvFileKindWorktree || files[i].Tracked {
			files[i].IgnoreStatus = types.EnvFileIgnoreNotApplicable
			continue
		}
		switch isIgnored, known := ignored[files[i].Path]; {
		case !ok || !known:
			files[i].IgnoreStatus = types.EnvFileIgnoreUnknown
		case isIgnored:
			files[i].IgnoreStatus = types.EnvFileIgnored
		default:
			files[i].IgnoreStatus = types.EnvFileNotIgnored
		}
	}
}

// ignoredEnvFiles asks Git whether each path is ignored. ok is false when Git
// is unavailable or its output cannot be read.
func ignoredEnvFiles(ctx context.Context, wt *WorkspaceTracker, paths []string) (map[string]bool, bool) {
	ignored := make(map[string]bool, len(paths))
	if len(paths) == 0 {
		return ignored, true
	}
	input := []byte(strings.Join(paths, "\x00") + "\x00")
	class := gitWorkClass(ctx)
	out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(ctx, class, gitCommandTimeout, func(execCtx context.Context) *exec.Cmd {
		cmd := wt.gitCommand(execCtx, class == subproc.GitBackground, "check-ignore", "-z", "--stdin", "--verbose", "--non-matching")
		cmd.Stdin = bytes.NewReader(input)
		return cmd
	})
	err := gitCommandError(runErr, execCtxErr)
	// check-ignore exits 1 when no path is ignored; the output is still valid.
	var exitErr *exec.ExitError
	if err != nil && (!errors.As(err, &exitErr) || exitErr.ExitCode() != 1) {
		return nil, false
	}
	// Each record is <source> NUL <line> NUL <pattern> NUL <path> NUL; a
	// non-matching path has an empty source, and a path matched last by a
	// negated ("!") pattern is not ignored.
	fields := bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0})
	if len(fields)%4 != 0 {
		return nil, false
	}
	for i := 0; i+3 < len(fields); i += 4 {
		ignored[string(fields[i+3])] = len(fields[i]) > 0 && !bytes.HasPrefix(fields[i+2], []byte("!"))
	}
	return ignored, true
}

func trackedEnvFiles(ctx context.Context, wt *WorkspaceTracker, paths []string) map[string]bool {
	tracked := make(map[string]bool, len(paths))
	if len(paths) == 0 {
		return tracked
	}
	args := append([]string{"ls-files", "-z", "--"}, paths...)
	out, err := wt.runGitOutput(ctx, args...)
	if err != nil {
		return tracked
	}
	for _, name := range bytes.Split(out, []byte{0}) {
		if len(name) > 0 {
			tracked[string(name)] = true
		}
	}
	return tracked
}

// readEnvFile classifies and, unless external, reads one env file.
func readEnvFile(root, rel string, maxBytes int64) types.EnvFile {
	file := types.EnvFile{Path: filepath.ToSlash(rel), Entries: []envfile.Entry{}}
	kind, target := classifyEnvFile(root, filepath.Join(root, rel))
	file.Kind = kind
	if kind == types.EnvFileKindExternal {
		return file
	}
	info, err := os.Stat(target)
	if err != nil {
		file.Kind = types.EnvFileKindExternal
		return file
	}
	if info.Size() > maxBytes {
		file.TooLarge = true
		return file
	}
	content, err := os.ReadFile(target)
	if err != nil {
		file.Kind = types.EnvFileKindExternal
		return file
	}
	file.SHA256 = contentSHA256(content)
	file.TargetID = envFileTargetID(target)
	file.Entries = envfile.Effective(envfile.Parse(content))
	if kind == types.EnvFileKindShared {
		file.LinkTarget = target
	}
	return file
}

// classifyEnvFile returns the file kind and the canonical path an edit
// writes. Every symlink on the path, including linked parent directories, is
// resolved first: a file resolving inside the repository root is a worktree
// file, any other regular file is shared through a link, and a link that does
// not resolve to a regular file is external.
func classifyEnvFile(root, path string) (string, string) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return types.EnvFileKindExternal, ""
	}
	if st, statErr := os.Stat(target); statErr != nil || !st.Mode().IsRegular() {
		return types.EnvFileKindExternal, ""
	}
	if pathWithin(canonicalPath(root), target) {
		return types.EnvFileKindWorktree, target
	}
	return types.EnvFileKindShared, target
}

func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && !filepath.IsAbs(rel) && !pathEscapesRoot(rel)
}

// envFileTargetID identifies the canonical file an edit writes without
// exposing its path.
func envFileTargetID(target string) string {
	return contentSHA256([]byte(target))
}

func contentSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func editEnvFile(ctx context.Context, trackers []*WorkspaceTracker, req types.EnvFileEditRequest) (types.EnvFile, error) {
	wt, rel, err := resolveEnvFileRequest(trackers, req, defaultEnvFileLimits)
	if err != nil {
		return types.EnvFile{}, err
	}
	root := wt.resolvedWorkDir()
	envFileWriteMu.Lock()
	defer envFileWriteMu.Unlock()
	kind, target := classifyEnvFile(root, filepath.Join(root, rel))
	if kind == types.EnvFileKindExternal {
		return types.EnvFile{}, fmt.Errorf("%w: %s", ErrEnvFileNotEditable, req.Path)
	}
	if kind != req.ExpectedKind || (kind == types.EnvFileKindShared && target != req.ExpectedLinkTarget) ||
		(req.ExpectedTargetID != "" && envFileTargetID(target) != req.ExpectedTargetID) {
		return types.EnvFile{}, ErrEnvFileConflict
	}
	if err := replaceEnvFile(target, req.ExpectedSHA256, req.Ops, defaultEnvFileLimits.maxBytes); err != nil {
		return types.EnvFile{}, err
	}
	file := readEnvFile(root, rel, defaultEnvFileLimits.maxBytes)
	file.RepositoryName = wt.RepositoryName()
	files := []types.EnvFile{file}
	applyEnvFileGitStatus(ctx, wt, files)
	return files[0], nil
}

func resolveEnvFileRequest(trackers []*WorkspaceTracker, req types.EnvFileEditRequest, limits envFileLimits) (*WorkspaceTracker, string, error) {
	var wt *WorkspaceTracker
	for _, candidate := range trackers {
		if candidate != nil && candidate.RepositoryName() == req.RepositoryName {
			wt = candidate
			break
		}
	}
	rel := filepath.Clean(filepath.FromSlash(req.Path))
	if wt == nil || req.Path == "" || filepath.IsAbs(rel) || pathEscapesRoot(rel) || !isEnvFileName(filepath.Base(rel)) {
		return nil, "", fmt.Errorf("%w: %s", ErrEnvFileNotEditable, req.Path)
	}
	dir := filepath.Dir(rel)
	if envFileDepth(dir) > limits.maxDepth {
		return nil, "", fmt.Errorf("%w: %s", ErrEnvFileNotEditable, req.Path)
	}
	for _, segment := range strings.Split(filepath.ToSlash(dir), "/") {
		if envFileSkippedDirs[segment] {
			return nil, "", fmt.Errorf("%w: %s", ErrEnvFileNotEditable, req.Path)
		}
	}
	return wt, rel, nil
}

// replaceEnvFile edits target through a handle on its directory: the file is
// read, checked against expectedSHA, and replaced by renaming a sibling
// temporary file, so a later swap of a parent directory cannot redirect the
// write. Callers hold envFileWriteMu.
func replaceEnvFile(target, expectedSHA string, ops []envfile.Op, maxBytes int64) error {
	dir, err := os.OpenRoot(filepath.Dir(target))
	if err != nil {
		return fmt.Errorf("open env file directory: %w", err)
	}
	defer func() { _ = dir.Close() }()
	name := filepath.Base(target)
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ErrEnvFileConflict
	}
	if info.Size() > maxBytes {
		return fmt.Errorf("%w: file is too large", ErrEnvFileNotEditable)
	}
	content, err := dir.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read env file: %w", err)
	}
	if contentSHA256(content) != expectedSHA {
		return ErrEnvFileConflict
	}
	updated, err := envfile.Apply(content, ops)
	if err != nil {
		return err
	}
	if int64(len(updated)) > maxBytes {
		return fmt.Errorf("%w: edited file is too large", envfile.ErrInvalidValue)
	}
	return renameIntoPlace(dir, name, updated, info.Mode().Perm())
}

func renameIntoPlace(dir *os.Root, name string, content []byte, perm os.FileMode) error {
	tmpName := ".kandev-env-" + rand.Text()
	tmp, err := dir.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("create env file temp: %w", err)
	}
	defer func() { _ = dir.Remove(tmpName) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write env file temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close env file temp: %w", err)
	}
	if err := dir.Chmod(tmpName, perm); err != nil {
		return fmt.Errorf("chmod env file temp: %w", err)
	}
	if err := dir.Rename(tmpName, name); err != nil {
		return fmt.Errorf("replace env file: %w", err)
	}
	return nil
}
