// Package syncclone fetches plugin-contributed sync sources over Git.
//
// A plugin-contributed sync source addresses its repository by Git remote;
// the Git credential is resolved per fetch from the workspace's connection
// through the contributing plugin. Clones are shallow, cached per source
// under BaseDir, and refreshed on every fetch so a re-sync reflects upstream
// changes. Credentials are injected ephemerally through the repoclone
// credential helper and never appear in the remote URL, the sync config, or
// the cache.
package syncclone

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/reposync"
)

const (
	defaultCloneTimeout = 2 * time.Minute
	defaultFetchTimeout = time.Minute
	// maxSyncFileBytes bounds a single definition file read into memory.
	// Definition files are small; the cap only guards against pathological
	// repositories.
	maxSyncFileBytes = 16 << 20
	// maxGitDiagnosticBytes caps the git output carried in an error.
	maxGitDiagnosticBytes = 4096
)

// CredentialFunc resolves the transient Git credential for a
// plugin-contributed provider. host and path identify the repository within
// the remote so the contributing plugin can validate the request.
type CredentialFunc func(ctx context.Context, providerID, workspaceID, host, path string) (username, password string, err error)

// Config configures a Fetcher.
type Config struct {
	// BaseDir is the root of the per-source clone cache. Required.
	BaseDir string
	// Credential resolves the Git credential for each fetch. Required.
	Credential CredentialFunc
	// AllowLocalFile permits file:// remotes (tests only; false in production).
	AllowLocalFile bool
	// CloneTimeout and FetchTimeout bound the Git commands; both default
	// when zero.
	CloneTimeout time.Duration
	FetchTimeout time.Duration
}

// Fetcher clones plugin-contributed sync sources into a per-source cache and
// reads their definition files. One Fetcher is shared by the sync services;
// each cache directory is locked for the duration of a fetch.
type Fetcher struct {
	baseDir        string
	credential     CredentialFunc
	allowLocalFile bool
	cloneTimeout   time.Duration
	fetchTimeout   time.Duration
	locks          sync.Map // cache directory -> *sync.Mutex
}

// NewFetcher returns a Fetcher for the given configuration.
func NewFetcher(cfg Config) *Fetcher {
	f := &Fetcher{
		baseDir: cfg.BaseDir, credential: cfg.Credential,
		allowLocalFile: cfg.AllowLocalFile,
		cloneTimeout:   cfg.CloneTimeout, fetchTimeout: cfg.FetchTimeout,
	}
	if f.cloneTimeout <= 0 {
		f.cloneTimeout = defaultCloneTimeout
	}
	if f.fetchTimeout <= 0 {
		f.fetchTimeout = defaultFetchTimeout
	}
	return f
}

// Fetch shallow-clones (or refreshes the cached clone of) src.GitRemote at
// src.Branch and returns the files under src.Path sorted by path. A missing
// sync directory fails with reposync.ErrSyncDirectoryNotFound; an existing
// empty directory returns an empty file set.
func (f *Fetcher) Fetch(ctx context.Context, src reposync.Source) ([]reposync.SourceFile, error) {
	if f.baseDir == "" {
		return nil, errors.New("sync clone cache directory is not configured")
	}
	if f.credential == nil {
		return nil, errors.New("sync Git credential resolver is not configured")
	}
	remote, err := parseSyncRemote(src.GitRemote, f.allowLocalFile)
	if err != nil {
		return nil, err
	}
	username, password, err := f.credential(ctx, src.Provider, src.WorkspaceID, remote.Host, remote.Path)
	if err != nil {
		return nil, err
	}
	dir := f.cacheDir(src.WorkspaceID, src.Provider, remote)
	unlock := f.lockDir(dir)
	defer unlock()
	if err := f.ensureCheckout(
		ctx, dir, strings.TrimSpace(src.GitRemote), src.Branch, username, password,
	); err != nil {
		return nil, err
	}
	return readSourceFiles(dir, src.Path)
}

// parseSyncRemote validates the configured remote: only HTTPS URLs are
// fetchable by default (file:// requires allowLocalFile for tests), and a
// remote never embeds credentials.
func parseSyncRemote(raw string, allowLocalFile bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && (!allowLocalFile || parsed.Scheme != "file")) {
		if allowLocalFile {
			return nil, errors.New("git remote must be an https URL or a local file path")
		}
		return nil, errors.New("git remote must be an https URL")
	}
	if parsed.User != nil {
		return nil, errors.New("git remote must not contain credentials")
	}
	if parsed.Scheme == "https" && parsed.Host == "" {
		return nil, errors.New("git remote must include a host")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("git remote must not contain a query or fragment")
	}
	return parsed, nil
}

// cacheDir is the stable per-source cache directory. The key covers the
// workspace, the provider, and the remote; a branch change refreshes within
// the same cache.
func (f *Fetcher) cacheDir(workspaceID, provider string, remote *url.URL) string {
	key := workspaceID + "\x00" + strings.ToLower(strings.TrimSpace(provider)) + "\x00" + remote.String()
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(f.baseDir, hex.EncodeToString(sum[:]))
}

func (f *Fetcher) lockDir(dir string) func() {
	value, _ := f.locks.LoadOrStore(dir, &sync.Mutex{})
	mu, _ := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ensureCheckout refreshes the cached clone when healthy and clones fresh
// otherwise. Auth rejections, missing branches, and cancelled contexts return
// immediately instead of wiping a healthy cache and hitting the remote twice.
func (f *Fetcher) ensureCheckout(ctx context.Context, dir, remoteURL, branch, username, password string) error {
	if gitCheckoutExists(dir) {
		err := f.refreshCheckout(ctx, dir, remoteURL, branch, username, password)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil ||
			errors.Is(err, reposync.ErrCredentialRejected) ||
			errors.Is(err, reposync.ErrBranchNotFound) {
			return err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove sync clone cache: %w", err)
	}
	return f.cloneCheckout(ctx, dir, remoteURL, branch, username, password)
}

func gitCheckoutExists(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && (info.IsDir() || info.Mode().IsRegular())
}

func (f *Fetcher) refreshCheckout(ctx context.Context, dir, remoteURL, branch, username, password string) error {
	if err := f.runGit(ctx, f.fetchTimeout, remoteURL, username, password,
		"-C", dir, "fetch", "--depth", "1", "--no-tags", "origin", branch); err != nil {
		return classifySyncGitError(err)
	}
	return classifySyncGitError(f.runGit(ctx, f.fetchTimeout, remoteURL, username, password,
		"-C", dir, "reset", "--hard", "FETCH_HEAD"))
}

func (f *Fetcher) cloneCheckout(ctx context.Context, dir, remoteURL, branch, username, password string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create sync clone cache directory: %w", err)
	}
	staging, err := os.MkdirTemp(parent, ".clone-")
	if err != nil {
		return fmt.Errorf("create sync clone staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	checkout := filepath.Join(staging, "checkout")
	if err := f.runGit(ctx, f.cloneTimeout, remoteURL, username, password,
		"clone", "--depth", "1", "--no-tags", "--single-branch", "--branch", branch, "--", remoteURL, checkout); err != nil {
		return classifySyncGitError(err)
	}
	if err := os.Rename(checkout, dir); err != nil {
		return fmt.Errorf("publish sync clone: %w", err)
	}
	return nil
}

// syncGitError carries the redacted Git diagnostic output separately from the
// command arguments so error classification never matches a URL or branch name.
type syncGitError struct {
	args   string
	output string
	err    error
}

func (e *syncGitError) Error() string {
	return fmt.Sprintf("git %s: %s: %v", e.args, e.output, e.err)
}

func (e *syncGitError) Unwrap() error {
	return e.err
}

// runGit runs one git command through the shared subproc admission seam with
// the credential injected ephemerally for HTTPS remotes. The execution timeout
// starts only after a Git slot is acquired. Output is redacted and capped
// before it joins an error, so a failure never carries a secret.
func (f *Fetcher) runGit(ctx context.Context, timeout time.Duration, remoteURL, username, password string, args ...string) error {
	template := subproc.NewGitCommand(ctx, args...)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(remoteURL)), "https://") {
		cleanup, err := repoclone.ConfigureGitAuthCommand(template, remoteURL, username, password)
		if err != nil {
			return err
		}
		defer cleanup()
	}
	out, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		timeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, args...)
			cmd.Dir = template.Dir
			cmd.Env = append([]string(nil), template.Env...)
			cmd.ExtraFiles = append([]*os.File(nil), template.ExtraFiles...)
			return cmd
		},
	)
	if runErr == nil {
		runErr = execCtxErr
	}
	if runErr == nil {
		return nil
	}
	return &syncGitError{
		args:   strings.Join(args, " "),
		output: redactGitOutput(string(out), password),
		err:    runErr,
	}
}

func redactGitOutput(out, password string) string {
	if password != "" {
		out = strings.ReplaceAll(out, password, "[redacted]")
	}
	out = strings.TrimSpace(out)
	if len(out) > maxGitDiagnosticBytes {
		out = out[:maxGitDiagnosticBytes]
	}
	return out
}

// authFailureMarkers are lowercase git diagnostic signatures of a rejected credential.
var authFailureMarkers = []string{
	"authentication failed", "invalid username or password", "access denied",
	"unauthorized", "could not read username", "authorization failed",
	"terminal prompts disabled", "http 401", "http 403",
	"error: 401", "error: 403", "returned error: 401", "returned error: 403",
}

// branchMissingMarkers are lowercase git diagnostic signatures of a missing branch.
var branchMissingMarkers = []string{
	"couldn't find remote ref", "could not find remote branch", "branch not found",
	"no such branch", "not found in upstream origin",
}

// classifySyncGitError maps a failed git command to an actionable sync
// sentinel: a rejected credential, a missing branch, or the wrapped transient
// failure. Only the redacted diagnostic output is inspected when available so
// URLs, branch names, and paths cannot trigger false matches.
func classifySyncGitError(err error) error {
	if err == nil {
		return nil
	}
	var gitErr *syncGitError
	message := strings.ToLower(err.Error())
	if errors.As(err, &gitErr) {
		message = strings.ToLower(gitErr.output)
	}
	if containsAny(message, authFailureMarkers) {
		return fmt.Errorf("%w: %v", reposync.ErrCredentialRejected, err)
	}
	if containsAny(message, branchMissingMarkers) {
		return fmt.Errorf("%w: %v", reposync.ErrBranchNotFound, err)
	}
	return err
}

func containsAny(message string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// walkNoSymlinkComponents advances from root through each slash-separated
// segment of cleaned, rejecting parent traversals and symlink components.
func walkNoSymlinkComponents(root, cleaned string) (string, error) {
	current := root
	for _, segment := range strings.Split(cleaned, "/") {
		if segment == "" || segment == "." {
			continue
		}
		if segment == ".." {
			return "", errors.New("sync directory escapes checkout")
		}
		current = filepath.Join(current, segment)
		info, err := os.Lstat(current)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("%w", reposync.ErrSyncDirectoryNotFound)
			}
			return "", fmt.Errorf("stat sync directory component: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("sync directory cannot contain symlinks")
		}
	}
	return current, nil
}

// resolveContainedDir verifies that no path component of syncPath under
// checkoutDir is a symlink and that the resolved target directory stays within
// the resolved checkout root.
func resolveContainedDir(checkoutDir, syncPath string) (string, error) {
	cleaned := path.Clean(strings.Trim(strings.TrimSpace(syncPath), "/"))
	if cleaned == "." || cleaned == "" {
		return filepath.Clean(checkoutDir), nil
	}
	current, err := walkNoSymlinkComponents(filepath.Clean(checkoutDir), cleaned)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(checkoutDir)
	if err != nil {
		return "", fmt.Errorf("resolve checkout root: %w", err)
	}
	dirReal, err := filepath.EvalSymlinks(current)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w", reposync.ErrSyncDirectoryNotFound)
		}
		return "", fmt.Errorf("resolve sync directory: %w", err)
	}
	rel, err := filepath.Rel(rootReal, dirReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("sync directory escapes checkout")
	}
	return dirReal, nil
}

// readSourceFiles returns the regular files directly under syncPath in the
// checkout, sorted by repository path. Directory entries and symlinks are
// rejected/skipped: sync fetch is non-recursive and never follows links.
func readSourceFiles(checkoutDir, syncPath string) ([]reposync.SourceFile, error) {
	targetDir, err := resolveContainedDir(checkoutDir, syncPath)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w", reposync.ErrSyncDirectoryNotFound)
		}
		return nil, fmt.Errorf("read sync directory: %w", err)
	}
	files := make([]reposync.SourceFile, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		content, tooLarge, err := readFileCapped(filepath.Join(targetDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		files = append(files, reposync.SourceFile{
			Path: path.Join(syncPath, entry.Name()), Content: content, TooLarge: tooLarge,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// readFileCapped reads one synced file. A file above the cap is reported
// with tooLarge and no content — the consumer applies its own size policy —
// while a real read failure fails the fetch.
func readFileCapped(filePath string) ([]byte, bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, false, fmt.Errorf("open synced file: %w", err)
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxSyncFileBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("read synced file: %w", err)
	}
	if len(content) > maxSyncFileBytes {
		return nil, true, nil
	}
	return content, false, nil
}
