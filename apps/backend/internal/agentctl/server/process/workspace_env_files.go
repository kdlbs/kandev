package process

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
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
	return listEnvFiles(ctx, m.envFileTrackers(), m.currentWorkspaceSourceRoots(), defaultEnvFileLimits)
}

// EditEnvFile applies req to one discovered env file.
func (m *Manager) EditEnvFile(ctx context.Context, req types.EnvFileEditRequest) (types.EnvFile, error) {
	return editEnvFile(ctx, m.envFileTrackers(), m.currentWorkspaceSourceRoots(), req)
}

func listEnvFiles(ctx context.Context, trackers []*WorkspaceTracker, sourceRoots []string, limits envFileLimits) types.EnvFileListing {
	listing := types.EnvFileListing{Files: []types.EnvFile{}}
	for _, wt := range trackers {
		if wt == nil {
			continue
		}
		remaining := limits.maxFiles - len(listing.Files)
		files, truncated := discoverRepositoryEnvFiles(ctx, wt, sourceRoots, limits, remaining)
		listing.Files = append(listing.Files, files...)
		if truncated {
			listing.Truncated = true
			break
		}
	}
	return listing
}

func discoverRepositoryEnvFiles(ctx context.Context, wt *WorkspaceTracker, sourceRoots []string, limits envFileLimits, remaining int) ([]types.EnvFile, bool) {
	root := wt.resolvedWorkDir()
	var paths []string
	truncated := false
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return skipWalkEntry(d)
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		if d.IsDir() {
			if rel != "." && (envFileSkippedDirs[d.Name()] || envFileDepth(rel) > limits.maxDepth) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isEnvFileName(d.Name()) {
			return nil
		}
		if len(paths) >= remaining {
			truncated = true
			return filepath.SkipAll
		}
		paths = append(paths, rel)
		return nil
	})
	tracked := trackedEnvFiles(ctx, wt, paths)
	files := make([]types.EnvFile, 0, len(paths))
	for _, rel := range paths {
		file := readEnvFile(root, rel, sourceRoots, limits.maxBytes)
		file.RepositoryName = wt.RepositoryName()
		file.Tracked = tracked[filepath.ToSlash(rel)]
		files = append(files, file)
	}
	return files, truncated
}

func skipWalkEntry(d fs.DirEntry) error {
	if d != nil && d.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// envFileDepth counts the directory segments of rel, a path to a directory.
func envFileDepth(rel string) int {
	if rel == "." || rel == "" {
		return 0
	}
	return strings.Count(filepath.ToSlash(rel), "/") + 1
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
func readEnvFile(root, rel string, sourceRoots []string, maxBytes int64) types.EnvFile {
	file := types.EnvFile{Path: filepath.ToSlash(rel), Entries: []envfile.Entry{}}
	kind, target := classifyEnvFile(root, filepath.Join(root, rel), sourceRoots)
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
	file.Entries = envfile.Effective(envfile.Parse(content))
	if kind == types.EnvFileKindShared {
		file.LinkTarget = target
	}
	return file
}

// classifyEnvFile returns the file kind and the canonical path an edit
// writes. Symlink targets are accepted only inside the repository root or a
// workspace source root, which includes each repository's main checkout.
func classifyEnvFile(root, path string, sourceRoots []string) (string, string) {
	info, err := os.Lstat(path)
	if err != nil {
		return types.EnvFileKindExternal, ""
	}
	if info.Mode().IsRegular() {
		return types.EnvFileKindWorktree, path
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return types.EnvFileKindExternal, ""
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return types.EnvFileKindExternal, ""
	}
	if st, statErr := os.Stat(target); statErr != nil || !st.Mode().IsRegular() {
		return types.EnvFileKindExternal, ""
	}
	if pathWithin(root, target) {
		return types.EnvFileKindWorktree, target
	}
	for _, sourceRoot := range sourceRoots {
		if pathWithin(canonicalPath(sourceRoot), target) {
			return types.EnvFileKindShared, target
		}
	}
	return types.EnvFileKindExternal, ""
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

func contentSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func editEnvFile(ctx context.Context, trackers []*WorkspaceTracker, sourceRoots []string, req types.EnvFileEditRequest) (types.EnvFile, error) {
	wt, rel, err := resolveEnvFileRequest(trackers, req, defaultEnvFileLimits)
	if err != nil {
		return types.EnvFile{}, err
	}
	root := wt.resolvedWorkDir()
	kind, target := classifyEnvFile(root, filepath.Join(root, rel), sourceRoots)
	if kind == types.EnvFileKindExternal {
		return types.EnvFile{}, fmt.Errorf("%w: %s", ErrEnvFileNotEditable, req.Path)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return types.EnvFile{}, fmt.Errorf("read env file: %w", err)
	}
	if contentSHA256(content) != req.ExpectedSHA256 {
		return types.EnvFile{}, ErrEnvFileConflict
	}
	updated, err := envfile.Apply(content, req.Ops)
	if err != nil {
		return types.EnvFile{}, err
	}
	if err := writeFileAtomically(target, updated); err != nil {
		return types.EnvFile{}, err
	}
	file := readEnvFile(root, rel, sourceRoots, defaultEnvFileLimits.maxBytes)
	file.RepositoryName = wt.RepositoryName()
	file.Tracked = trackedEnvFiles(ctx, wt, []string{rel})[filepath.ToSlash(rel)]
	return file, nil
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

// writeFileAtomically replaces target through a sibling temporary file so a
// symlink that points at target keeps pointing at the new content.
func writeFileAtomically(target string, content []byte) error {
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("stat env file: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".kandev-env-*")
	if err != nil {
		return fmt.Errorf("create env file temp: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write env file temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close env file temp: %w", err)
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		return fmt.Errorf("chmod env file temp: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace env file: %w", err)
	}
	return nil
}
