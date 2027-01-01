package process

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/subproc"
	"go.uber.org/zap"
)

const (
	// maxIgnoredEntriesPerRepo bounds the Changes listing only. Tree flags and
	// search are not limited by it.
	maxIgnoredEntriesPerRepo = 2000
	ignoredSearchTimeout     = 2 * time.Second
)

// maxIgnoredSearchFiles bounds the files one search examines inside ignored
// folders. It is a variable so tests can reach the bound cheaply.
var maxIgnoredSearchFiles = 10_000

var errIgnoredSearchBound = errors.New("ignored file search bound reached")

type ignoredRecord struct {
	path  string
	isDir bool
}

// listIgnored returns the repository's ignored entries, collapsing wholly
// ignored folders. It never writes the index.
func (wt *WorkspaceTracker) listIgnored(ctx context.Context) ([]ignoredRecord, error) {
	out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(ctx, subproc.GitInteractive, gitCommandTimeout,
		func(execCtx context.Context) *exec.Cmd {
			return wt.gitCommand(execCtx, true, "--no-optional-locks", "status", "--porcelain=v1", "-z",
				"--ignored=matching", "--untracked-files=normal")
		})
	if err := gitCommandError(runErr, execCtxErr); err != nil {
		return nil, err
	}
	var records []ignoredRecord
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if len(field) < 4 {
			continue
		}
		// Renames and copies carry their source path as a second field.
		if field[0] == 'R' || field[0] == 'C' {
			i++
			continue
		}
		if field[:2] != "!!" {
			continue
		}
		path := strings.TrimSuffix(field[3:], "/")
		records = append(records, ignoredRecord{path: path, isDir: path != field[3:]})
	}
	return wt.withoutHiddenRecords(records), nil
}

func (wt *WorkspaceTracker) withoutHiddenRecords(records []ignoredRecord) []ignoredRecord {
	wt.mu.RLock()
	defer wt.mu.RUnlock()
	return slices.DeleteFunc(records, func(record ignoredRecord) bool {
		return isRootOwnershipMarkerPath(record.path) || wt.workspacePathExcludedLocked(record.path)
	})
}

// gitTrackers returns every tracker backed by a Git checkout, with the
// task-root-relative directory of each.
func (m *Manager) gitTrackers() []ignoreScope {
	root, repositories := m.snapshotTrackers()
	if root == nil {
		return nil
	}
	rootDir := filepath.Clean(root.workDir)
	var scopes []ignoreScope
	if !root.suppressGitPublication && root.gitIndexPath != "" {
		scopes = append(scopes, ignoreScope{tracker: root})
	}
	for _, tracker := range repositories {
		if tracker == nil {
			continue
		}
		rel, err := filepath.Rel(rootDir, filepath.Clean(tracker.workDir))
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			continue
		}
		scopes = append(scopes, ignoreScope{tracker: tracker, dir: filepath.ToSlash(rel)})
	}
	return scopes
}

type ignoreScope struct {
	tracker *WorkspaceTracker
	// dir is the task-root-relative checkout directory, empty for the root.
	dir string
}

func (s ignoreScope) treePath(repoPath string) string {
	if s.dir == "" {
		return repoPath
	}
	return s.dir + "/" + repoPath
}

// repoPath returns the path of a node below this checkout. The checkout root
// itself belongs to its parent scope.
func (s ignoreScope) repoPath(treePath string) (string, bool) {
	if s.dir == "" {
		return treePath, true
	}
	return strings.CutPrefix(treePath, s.dir+"/")
}

// WorkspaceIgnoredEntries lists ignored entries across every task repository.
// One failed repository does not discard the others.
func (m *Manager) WorkspaceIgnoredEntries(ctx context.Context) (types.WorkspaceIgnoredFiles, error) {
	listing := types.WorkspaceIgnoredFiles{
		Entries:               []types.IgnoredEntry{},
		TruncatedRepositories: []string{},
		FailedRepositories:    []string{},
	}
	for _, scope := range m.gitTrackers() {
		name := scope.tracker.RepositoryName()
		records, err := scope.tracker.listIgnored(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return listing, ctx.Err()
			}
			scope.tracker.logger.Warn("failed to list ignored files", zap.Error(err))
			listing.FailedRepositories = append(listing.FailedRepositories, name)
			continue
		}
		if len(records) > maxIgnoredEntriesPerRepo {
			records = records[:maxIgnoredEntriesPerRepo]
			listing.TruncatedRepositories = append(listing.TruncatedRepositories, name)
		}
		for _, record := range records {
			listing.Entries = append(listing.Entries, types.IgnoredEntry{
				RepositoryName: name,
				Path:           record.path,
				TreePath:       scope.treePath(record.path),
				IsDir:          record.isDir,
			})
		}
	}
	return listing, nil
}

// WorkspaceFileTree returns the task file tree. With includeIgnored it keeps
// dependency folders, flags ignored nodes, and names the repositories whose
// ignore status could not be read.
func (m *Manager) WorkspaceFileTree(
	ctx context.Context, path string, depth int, includeIgnored bool,
) (*types.FileTreeNode, []string, error) {
	tree, err := m.GetWorkspaceTracker().getFileTree(path, depth, includeIgnored)
	if err != nil || !includeIgnored {
		return tree, nil, err
	}
	return tree, m.flagIgnoredNodes(ctx, tree), nil
}

func (m *Manager) flagIgnoredNodes(ctx context.Context, tree *types.FileTreeNode) []string {
	scopes := m.gitTrackers()
	// Deepest checkout first, so each node uses its nearest repository.
	slices.SortFunc(scopes, func(a, b ignoreScope) int { return len(b.dir) - len(a.dir) })
	batches := make([]map[string]*types.FileTreeNode, len(scopes))
	var visit func(*types.FileTreeNode)
	visit = func(node *types.FileTreeNode) {
		for _, child := range node.Children {
			treePath := filepath.ToSlash(child.Path)
			for i, scope := range scopes {
				if repoPath, ok := scope.repoPath(treePath); ok {
					if batches[i] == nil {
						batches[i] = map[string]*types.FileTreeNode{}
					}
					batches[i][repoPath] = child
					break
				}
			}
			visit(child)
		}
	}
	visit(tree)

	var failed []string
	for i, batch := range batches {
		if len(batch) == 0 {
			continue
		}
		if err := scopes[i].tracker.flagIgnored(ctx, batch); err != nil {
			scopes[i].tracker.logger.Warn("failed to read ignore status", zap.Error(err))
			failed = append(failed, scopes[i].tracker.RepositoryName())
		}
	}
	return failed
}

// flagIgnored marks nodes keyed by repository-relative path. check-ignore
// consults the index, so tracked files and folders holding them are not marked.
func (wt *WorkspaceTracker) flagIgnored(ctx context.Context, nodes map[string]*types.FileTreeNode) error {
	var input bytes.Buffer
	for path := range nodes {
		if wt.beyondSymlink(path) {
			continue
		}
		// The prefix keeps a leading ':' from being read as pathspec magic.
		input.WriteString("./" + path + "\x00")
	}
	if input.Len() == 0 {
		return nil
	}
	out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(ctx, subproc.GitInteractive, gitCommandTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := wt.gitCommand(execCtx, true, "--no-optional-locks", "check-ignore", "--stdin", "-z")
			cmd.Stdin = &input
			return cmd
		})
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 && execCtxErr == nil {
		return nil // no path is ignored
	}
	if err := gitCommandError(runErr, execCtxErr); err != nil {
		return err
	}
	for _, path := range strings.Split(string(out), "\x00") {
		if node := nodes[strings.TrimPrefix(path, "./")]; node != nil {
			node.IsIgnored = true
		}
	}
	return nil
}

// beyondSymlink reports whether a parent of path is a symbolic link, which
// check-ignore rejects for the whole batch.
func (wt *WorkspaceTracker) beyondSymlink(path string) bool {
	for dir := filepath.Dir(filepath.FromSlash(path)); dir != "."; dir = filepath.Dir(dir) {
		info, err := os.Lstat(filepath.Join(wt.workDir, dir))
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// SearchWorkspaceFiles searches task files. With includeIgnored it also scans
// ignored files outside dependency and build folders, within fixed bounds, and
// reports whether a bound was reached.
func (m *Manager) SearchWorkspaceFiles(
	ctx context.Context, query string, limit int, includeIgnored bool,
) ([]types.FileSearchResult, bool, error) {
	revision := m.currentWorkspaceFileExclusionRevision()
	candidates := m.fileSearchCandidates()
	truncated := false
	if includeIgnored && query != "" {
		var ignored []fileSearchCandidate
		ignored, truncated = m.ignoredSearchCandidates(ctx)
		candidates = append(candidates, ignored...)
	}
	results := searchFileCandidates(candidates, query, limit)
	if m.currentWorkspaceFileExclusionRevision() != revision {
		return nil, false, ErrWorkspaceExclusionsChanged
	}
	return results, truncated, nil
}

func (m *Manager) ignoredSearchCandidates(ctx context.Context) ([]fileSearchCandidate, bool) {
	walk := &ignoredSearchWalk{}
	// One budget covers listing and walking in every repository.
	ctx, cancel := context.WithTimeout(ctx, ignoredSearchTimeout)
	defer cancel()
	walk.searchScopes(ctx, m.gitTrackers())
	return walk.candidates, walk.truncated
}

type ignoredSearchWalk struct {
	candidates []fileSearchCandidate
	truncated  bool
}

func (w *ignoredSearchWalk) searchScopes(ctx context.Context, scopes []ignoreScope) {
	for _, scope := range scopes {
		if w.exhausted(ctx) {
			return
		}
		if len(w.candidates) >= maxIgnoredSearchFiles {
			w.truncated = true
			return
		}
		records, err := scope.tracker.listIgnored(ctx)
		if err != nil {
			scope.tracker.logger.Warn("failed to search ignored files", zap.Error(err))
			w.truncated = true
			continue
		}
		w.scan(ctx, scope, records)
	}
}

// exhausted reports, and records, that the search budget is spent.
func (w *ignoredSearchWalk) exhausted(ctx context.Context) bool {
	if ctx.Err() == nil {
		return false
	}
	w.truncated = true
	return true
}

func (w *ignoredSearchWalk) add(ctx context.Context, scope ignoreScope, repoPath string) error {
	if w.exhausted(ctx) || len(w.candidates) >= maxIgnoredSearchFiles {
		w.truncated = true
		return errIgnoredSearchBound
	}
	name := scope.tracker.RepositoryName()
	w.candidates = append(w.candidates, fileSearchCandidate{
		path:           scope.treePath(repoPath),
		matchPath:      repoPath,
		repositoryName: name,
	})
	return nil
}

func (w *ignoredSearchWalk) scan(ctx context.Context, scope ignoreScope, records []ignoredRecord) {
	for _, record := range records {
		if w.exhausted(ctx) {
			return
		}
		if insideDependencyOrBuildDir(record) {
			continue
		}
		if !record.isDir {
			if w.add(ctx, scope, record.path) != nil {
				return
			}
			continue
		}
		if w.walkDir(ctx, scope, record.path) != nil {
			return
		}
	}
}

func insideDependencyOrBuildDir(record ignoredRecord) bool {
	segments := strings.Split(record.path, "/")
	if !record.isDir {
		segments = segments[:len(segments)-1]
	}
	return slices.ContainsFunc(segments, isDependencyOrBuildDir)
}

// walkDir adds the files below an ignored folder without following symlinks.
func (w *ignoredSearchWalk) walkDir(ctx context.Context, scope ignoreScope, dir string) error {
	root := scope.tracker.workDir
	return filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, entry fs.DirEntry, err error) error {
		if w.exhausted(ctx) {
			return errIgnoredSearchBound
		}
		if err != nil {
			return nil // an unreadable entry does not stop the search
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		scope.tracker.mu.RLock()
		excluded := scope.tracker.workspacePathExcludedLocked(rel)
		scope.tracker.mu.RUnlock()
		if entry.IsDir() {
			if excluded || entry.Name() == gitMetadataDir || isDependencyOrBuildDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if excluded {
			return nil
		}
		return w.add(ctx, scope, rel)
	})
}
