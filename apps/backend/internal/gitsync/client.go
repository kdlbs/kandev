package gitsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/reposync"
)

// maxGitSourceFileBytes is the per-file read limit shared with the provider
// readers (github/gitlab) and recognized by reposync.IsFileTooLarge.
const maxGitSourceFileBytes = 1 << 20

// execFunc runs one git command and returns its combined output. workDir is
// the command's working directory; cred is the source's HTTPS credential (nil
// for anonymous and SSH fetches). The production implementation routes the
// command through subproc.NewGitCommand + RunGitCombinedOutputClass; tests
// replace it to record calls or simulate server behavior.
type execFunc func(ctx context.Context, workDir string, cred *Credential, args ...string) (string, error)

// Client reads generic git sync sources. One client serves every workspace
// and feature; caches are keyed by repo_url, so branch changes reuse a cache
// and different URLs never share one.
type Client struct {
	rootDir string
	exec    execFunc

	mu     sync.Mutex
	lookup func(context.Context, reposync.Source) (Credential, bool)
	caches map[string]*sync.Mutex
}

// NewClient returns a client caching fetches under rootDir, which must exist.
func NewClient(rootDir string) *Client {
	return &Client{rootDir: rootDir, exec: runGitSyncCommand, caches: map[string]*sync.Mutex{}}
}

// SetCredentialLookup installs the per-fetch credential lookup. Services call
// it once during wiring, before the client serves any source; the lookup is
// consulted per fetch so one client can serve sources with different
// credentials.
func (c *Client) SetCredentialLookup(lookup func(context.Context, reposync.Source) (Credential, bool)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lookup = lookup
}

// ListGitSource refreshes src's cache and lists the immediate entries of the
// configured directory. It is the only read that fetches: Get reads the cache
// this produced.
func (c *Client) ListGitSource(ctx context.Context, src reposync.Source) ([]reposync.Entry, error) {
	if err := validateSource(src); err != nil {
		return nil, err
	}
	dir := c.cacheDir(src.RepoURL)
	unlock := c.lockCache(dir)
	defer unlock()
	cred := c.credentialFor(ctx, src)
	if err := c.ensureCache(ctx, dir, src, cred, true); err != nil {
		return nil, err
	}
	if err := c.checkDirectory(ctx, dir, src, cred); err != nil {
		return nil, err
	}
	return listDirectory(dir, src.Path)
}

// GetGitSourceFile reads one file from src's fetched cache, self-healing a
// missing cache or worktree file. It never fetches: the refresh belongs to
// ListGitSource.
func (c *Client) GetGitSourceFile(ctx context.Context, src reposync.Source, path string) ([]byte, error) {
	if err := validateSource(src); err != nil {
		return nil, err
	}
	if err := validateGitPath(path, false); err != nil {
		return nil, err
	}
	dir := c.cacheDir(src.RepoURL)
	unlock := c.lockCache(dir)
	defer unlock()
	cred := c.credentialFor(ctx, src)
	if err := c.ensureCache(ctx, dir, src, cred, false); err != nil {
		return nil, err
	}
	return c.readCachedFile(ctx, dir, src, path, cred)
}

// RemoveCache deletes src's cache directory, serialized against in-flight
// operations on the same cache. Config removal calls it best-effort.
func (c *Client) RemoveCache(src reposync.Source) error {
	dir := c.cacheDir(src.RepoURL)
	unlock := c.lockCache(dir)
	defer unlock()
	return os.RemoveAll(dir)
}

// ensureCache brings dir into the state src needs: clone when the cache is
// missing or corrupted, fetch + hard reset when refresh is set (a failed
// fetch keeps the usable cache), then apply src's cone sparse rules.
func (c *Client) ensureCache(
	ctx context.Context, dir string, src reposync.Source, cred *Credential, refresh bool,
) error {
	if cacheUsable(dir) {
		if refresh {
			if err := c.refreshCache(ctx, dir, src, cred); err != nil {
				return err
			}
		}
		return c.applySparse(ctx, dir, src, cred)
	}
	// A cache directory without .git is corrupted; RemoveAll is a no-op when
	// the directory is absent. Only an unusable directory is ever deleted —
	// a failed fetch never deletes a usable cache.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := c.cloneCache(ctx, dir, src, cred); err != nil {
		return err
	}
	return c.applySparse(ctx, dir, src, cred)
}

func (c *Client) refreshCache(ctx context.Context, dir string, src reposync.Source, cred *Credential) error {
	out, err := c.exec(ctx, dir, cred, "fetch", "--depth", "1", "origin", src.Branch)
	if err != nil {
		return classifyGitFailure(out, err, cred)
	}
	out, err = c.exec(ctx, dir, cred, "reset", "--hard", "FETCH_HEAD")
	if err != nil {
		return classifyGitFailure(out, err, cred)
	}
	return nil
}

// cloneCache shallow-clones src.Branch into dir, attempting the partial-clone
// filter first and dropping it when the server rejects it. Any failed clone
// may leave a partial directory behind, which is removed before the next
// attempt or the returned error.
func (c *Client) cloneCache(ctx context.Context, dir string, src reposync.Source, cred *Credential) error {
	args := []string{
		"clone", "--depth", "1", "--no-checkout", "--single-branch",
		"--branch", src.Branch, gitFilterFlag, "--", src.RepoURL, dir,
	}
	out, err := c.exec(ctx, c.rootDir, cred, args...)
	if err == nil {
		return nil
	}
	_ = os.RemoveAll(dir)
	if !filterRejected(out) {
		return classifyGitFailure(out, err, cred)
	}
	out, err = c.exec(ctx, c.rootDir, cred, withoutCloneFilter(args)...)
	if err != nil {
		return classifyGitFailure(out, err, cred)
	}
	return nil
}

func withoutCloneFilter(args []string) []string {
	result := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == gitFilterFlag {
			continue
		}
		result = append(result, arg)
	}
	return result
}

// applySparse limits the checkout to src.Path (the whole tree for an empty
// path) and materializes it. sparse-checkout disable is idempotent, so a
// cache that never had sparse rules stays valid.
func (c *Client) applySparse(ctx context.Context, dir string, src reposync.Source, cred *Credential) error {
	args := []string{"sparse-checkout", "disable"}
	if src.Path != "" {
		args = []string{"sparse-checkout", "set", "--cone", src.Path}
	}
	if out, err := c.exec(ctx, dir, cred, args...); err != nil {
		return classifyGitFailure(out, err, cred)
	}
	if out, err := c.exec(ctx, dir, cred, "read-tree", "-mu", "HEAD"); err != nil {
		return classifyGitFailure(out, err, cred)
	}
	return nil
}

// checkDirectory fails the run when src.Path is not a directory in the
// fetched tree, before any listing happens.
func (c *Client) checkDirectory(ctx context.Context, dir string, src reposync.Source, cred *Credential) error {
	if src.Path == "" {
		return nil
	}
	out, err := c.exec(ctx, dir, cred, "ls-tree", "-d", "-z", "HEAD", "--", src.Path)
	if err != nil {
		return classifyGitFailure(out, err, cred)
	}
	if strings.TrimSpace(out) == "" {
		return fmt.Errorf("%w: %q is not a directory of %s",
			reposync.ErrGitSourceDirectoryMissing, src.Path, src.RepoURL)
	}
	return nil
}

// readCachedFile reads one worktree file, restoring it from HEAD first when
// the worktree lost it, and enforcing the shared per-file size limit.
func (c *Client) readCachedFile(
	ctx context.Context, dir string, src reposync.Source, path string, cred *Credential,
) ([]byte, error) {
	target := filepath.Join(dir, filepath.FromSlash(path))
	if _, err := os.Stat(target); errors.Is(err, fs.ErrNotExist) {
		out, runErr := c.exec(ctx, dir, cred, "checkout", "HEAD", "--", path)
		if runErr != nil {
			return nil, classifyGitFailure(out, runErr, cred)
		}
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxGitSourceFileBytes {
		return nil, fmt.Errorf("%w: %s", reposync.ErrGitSourceFileTooLarge, path)
	}
	return os.ReadFile(target)
}

func listDirectory(dir, path string) ([]reposync.Entry, error) {
	root := dir
	if path != "" {
		root = filepath.Join(dir, filepath.FromSlash(path))
	}
	contents, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %q vanished from the checkout",
				reposync.ErrGitSourceDirectoryMissing, path)
		}
		return nil, err
	}
	entries := make([]reposync.Entry, 0, len(contents))
	for _, content := range contents {
		name := content.Name()
		if name == ".git" {
			continue
		}
		entryPath := name
		if path != "" {
			entryPath = path + "/" + name
		}
		// Symlinks are files: the listing never follows them, and Get reads
		// through them like any other file.
		entries = append(entries, reposync.Entry{
			Name: name, Path: entryPath,
			IsDir: content.IsDir(), IsFile: !content.IsDir(),
		})
	}
	slices.SortFunc(entries, func(a, b reposync.Entry) int {
		return strings.Compare(a.Name, b.Name)
	})
	return entries, nil
}

func (c *Client) cacheDir(repoURL string) string {
	sum := sha256.Sum256([]byte(repoURL))
	return filepath.Join(c.rootDir, hex.EncodeToString(sum[:]))
}

// lockCache serializes operations on one cache directory. The registry mutex
// is never held while a cache mutex is acquired, so concurrent sources cannot
// deadlock.
func (c *Client) lockCache(dir string) func() {
	c.mu.Lock()
	mutex, ok := c.caches[dir]
	if !ok {
		mutex = &sync.Mutex{}
		c.caches[dir] = mutex
	}
	c.mu.Unlock()
	mutex.Lock()
	return mutex.Unlock
}

func cacheUsable(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && info.IsDir()
}

// credentialFor returns the credential for an HTTP(S) source, or nil for SSH
// sources: those authenticate with the backend host's SSH identities and
// never consult the lookup, so a configured HTTPS credential can never leak
// into an SSH fetch.
func (c *Client) credentialFor(ctx context.Context, src reposync.Source) *Credential {
	if !isHTTPScheme(src.RepoURL) {
		return nil
	}
	c.mu.Lock()
	lookup := c.lookup
	c.mu.Unlock()
	if lookup == nil {
		return nil
	}
	cred, ok := lookup(ctx, src)
	if !ok || !usableCredential(&cred) {
		return nil
	}
	return &cred
}

func isHTTPScheme(repoURL string) bool {
	return strings.HasPrefix(repoURL, "https://") || strings.HasPrefix(repoURL, "http://")
}

// validateSource rejects coordinates that must never reach a git argv. The
// URL scheme policy (credential-free HTTPS or SSH) is owned by reposync's
// save-time validation; here only the parts git itself would misparse are
// re-checked.
func validateSource(src reposync.Source) error {
	if src.Provider != reposync.ProviderGit {
		return fmt.Errorf("gitsync: source provider %q is not %q", src.Provider, reposync.ProviderGit)
	}
	if strings.TrimSpace(src.RepoURL) == "" {
		return errors.New("gitsync: repo_url is required")
	}
	if !securityutil.IsValidBranchName(src.Branch) {
		return fmt.Errorf("gitsync: branch %q is not a valid git branch name", src.Branch)
	}
	return validateGitPath(src.Path, true)
}

// validateGitPath checks a repository-relative path for argv safety: no
// absolute paths, backslashes, empty or "." segments, ".." traversal, or
// segments git would parse as options. An empty path is the repository root
// and is only allowed where the caller means "everything" (the source path).
func validateGitPath(path string, allowEmpty bool) error {
	if path == "" {
		if allowEmpty {
			return nil
		}
		return errors.New("gitsync: file path is required")
	}
	if strings.HasPrefix(path, "/") || strings.Contains(path, "\\") {
		return fmt.Errorf("gitsync: path %q must be repository-relative", path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, "-") {
			return fmt.Errorf("gitsync: path %q contains an invalid segment", path)
		}
	}
	return nil
}

// runGitSyncCommand is the production exec seam: one managed git command
// through subproc.NewGitCommand + RunGitCombinedOutputClass with the
// restricted sync environment. The clone URL travels in the command arguments,
// so the runner needs no separate URL parameter.
func runGitSyncCommand(ctx context.Context, workDir string, cred *Credential, args ...string) (string, error) {
	cmd := subproc.NewGitCommand(ctx, args...)
	cmd.Dir = workDir
	cmd.Env = gitEnvironment(cred)
	out, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitBackground, cmd)
	return string(out), err
}
