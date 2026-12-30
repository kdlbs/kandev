package devcontainer

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/gitbase"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/moby/patternmatcher"
	"github.com/moby/patternmatcher/ignorefile"
)

const gitTimeout = 2 * time.Minute

// Source reads the configuration from a commit of the backend's clone.
//
// It never reads a work tree. The commit is the task's base branch, so a pull
// request cannot choose the image its own task runs in.
type Source struct {
	repoPath string
	commit   string
}

// Fetch updates the clone's copy of the base branch with the credentials Git
// finds by itself. A repository without an origin has nothing to update.
func Fetch(ctx context.Context, repoPath, baseBranch string) error {
	if _, err := runGit(ctx, repoPath, "remote", "get-url", "origin"); err != nil {
		return nil
	}
	branch := branchName(baseBranch)
	refspec := "+refs/heads/" + branch + ":refs/remotes/origin/" + branch
	if _, err := runGit(ctx, repoPath, "fetch", "--quiet", "--no-tags", "origin", refspec); err != nil {
		return fmt.Errorf("devcontainer: fetch base branch %q: %w", branch, err)
	}
	return nil
}

func branchName(baseBranch string) string {
	return strings.TrimPrefix(strings.TrimPrefix(baseBranch, "refs/heads/"), "origin/")
}

// OpenSource resolves the base branch, preferring what was fetched from origin
// over a local branch of the same name that may lag behind. A clone that Kandev
// manages is remoteOnly: its local branch may outlive the one on the remote.
func OpenSource(ctx context.Context, repoPath, baseBranch string, remoteOnly bool) (*Source, error) {
	if repoPath == "" || baseBranch == "" {
		return nil, errors.New("devcontainer: the task has no repository or base branch")
	}
	branch := branchName(baseBranch)
	refs := []string{"refs/remotes/origin/" + branch}
	if !remoteOnly {
		refs = append(refs, "refs/heads/"+branch)
	}
	for _, ref := range refs {
		out, err := runGit(ctx, repoPath, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err == nil {
			return &Source{repoPath: repoPath, commit: strings.TrimSpace(string(out))}, nil
		}
	}
	return nil, fmt.Errorf("devcontainer: base branch %q not found in the repository", branch)
}

// OpenPullRequestTarget resolves the branch a pull request wants to merge into
// when that branch lives in another repository. The clone's origin is then the
// fork, whose branches belong to the author of the pull request.
func OpenPullRequestTarget(ctx context.Context, repoPath string, target models.ComparisonTarget) (*Source, error) {
	if repoPath == "" {
		return nil, errors.New("devcontainer: the task has no repository")
	}
	base, err := gitbase.Materialize(ctx, func(ctx context.Context, args ...string) (string, error) {
		out, err := runGit(ctx, repoPath, args...)
		return string(out), err
	}, models.PRBase{Target: target})
	if err != nil {
		return nil, fmt.Errorf("devcontainer: fetch base branch %q of %s: %w",
			target.TargetBranch, target.TargetRepository.Path, err)
	}
	return &Source{repoPath: repoPath, commit: base.OID}, nil
}

// OriginIs reports whether the clone's origin is the given repository.
func OriginIs(ctx context.Context, repoPath string, repository models.ComparisonTargetRepository) bool {
	origin, err := runGit(ctx, repoPath, "config", "--get", "remote.origin.url")
	return err == nil && gitbase.IsRemoteOf(string(origin), repository)
}

// Config reads and parses the repository's devcontainer.json.
func (s *Source) Config(ctx context.Context) (*Config, error) {
	for _, name := range configPaths {
		listed, err := runGit(ctx, s.repoPath, "ls-tree", "--name-only", s.commit, "--", name)
		if err != nil {
			return nil, fmt.Errorf("devcontainer: look up %s: %w", name, err)
		}
		if strings.TrimSpace(string(listed)) == "" {
			continue
		}
		data, err := runGit(ctx, s.repoPath, "show", s.commit+":"+name)
		if err != nil {
			return nil, fmt.Errorf("devcontainer: read %s: %w", name, err)
		}
		return Parse(name, data)
	}
	return nil, ErrNotFound
}

// treeID identifies the content of a build context.
func (s *Source) treeID(ctx context.Context, dir string) (string, error) {
	out, err := runGit(ctx, s.repoPath, "rev-parse", "--verify", "--quiet", s.tree(dir))
	if err != nil {
		return "", fmt.Errorf("devcontainer: build context %q not found: %w", dir, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *Source) tree(dir string) string {
	if dir == "." {
		return s.commit + "^{tree}"
	}
	return s.commit + ":" + dir
}

// writeArchive writes a build context as a tar stream, with every tracked file
// as the commit stores it, except those .dockerignore excludes. `git archive` is
// no option: it leaves out files that the repository marks as export-ignore.
func (s *Source) writeArchive(ctx context.Context, dir, dockerfile string, w io.Writer) error {
	listed, err := runGit(ctx, s.repoPath, "ls-tree", "-r", "-z", "--full-tree", s.tree(dir))
	if err != nil {
		return fmt.Errorf("devcontainer: list %q: %w", dir, err)
	}
	entries, err := parseTree(string(listed))
	if err != nil {
		return err
	}
	entries, err = s.withoutIgnored(ctx, dockerfile, entries)
	if err != nil {
		return err
	}
	var objects strings.Builder
	for _, entry := range entries {
		if entry.mode != modeSubmodule {
			objects.WriteString(entry.object + "\n")
		}
	}

	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	cmd := subproc.NewGitCommand(ctx, "-C", s.repoPath, "cat-file", "--batch")
	reader, writer := io.Pipe()
	var stderr strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(objects.String()), writer, &stderr
	done := make(chan error, 1)
	go func() {
		err := subproc.RunGitClass(ctx, subproc.GitLifecycle, cmd)
		if err != nil {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		_ = writer.CloseWithError(err)
		done <- err
	}()
	err = writeTar(w, bufio.NewReader(reader), entries)
	_ = reader.Close() // releases git if the tar ended early
	gitErr := <-done
	if err == nil {
		err = gitErr
	}
	if err != nil {
		return fmt.Errorf("devcontainer: archive %q: %w", dir, err)
	}
	return nil
}

// withoutIgnored applies the context's .dockerignore. The daemon expects that
// from its client. Like Docker's own client it keeps the two files the daemon
// itself reads.
func (s *Source) withoutIgnored(ctx context.Context, dockerfile string, entries []treeEntry) ([]treeEntry, error) {
	const ignoreFile = ".dockerignore"
	index := slices.IndexFunc(entries, func(entry treeEntry) bool { return entry.path == ignoreFile })
	if index < 0 || entries[index].mode == modeSymlink || entries[index].mode == modeSubmodule {
		return entries, nil
	}
	content, err := runGit(ctx, s.repoPath, "cat-file", "blob", entries[index].object)
	if err != nil {
		return nil, fmt.Errorf("devcontainer: read %s: %w", ignoreFile, err)
	}
	patterns, err := ignorefile.ReadAll(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("devcontainer: read %s: %w", ignoreFile, err)
	}
	matcher, err := patternmatcher.New(append(patterns, "!"+ignoreFile, "!"+dockerfile))
	if err != nil {
		return nil, fmt.Errorf("devcontainer: read %s: %w", ignoreFile, err)
	}
	kept := make([]treeEntry, 0, len(entries))
	for _, entry := range entries {
		ignored, err := matcher.MatchesOrParentMatches(entry.path)
		if err != nil {
			return nil, fmt.Errorf("devcontainer: apply %s: %w", ignoreFile, err)
		}
		if !ignored {
			kept = append(kept, entry)
		}
	}
	return kept, nil
}

const (
	modeExecutable = "100755"
	modeSymlink    = "120000"
	modeSubmodule  = "160000"
)

type treeEntry struct{ mode, object, path string }

// parseTree reads `git ls-tree -z`: "<mode> <type> <object>\t<path>".
func parseTree(listed string) ([]treeEntry, error) {
	var entries []treeEntry
	for _, line := range strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00") {
		if line == "" {
			continue
		}
		meta, path, found := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 3 {
			return nil, fmt.Errorf("devcontainer: unexpected tree entry %q", line)
		}
		entries = append(entries, treeEntry{mode: fields[0], object: fields[2], path: path})
	}
	return entries, nil
}

// writeTar pairs the entries with the output of `git cat-file --batch`, which
// is "<object> blob <size>\n<content>\n" in the order of the request.
func writeTar(w io.Writer, objects *bufio.Reader, entries []treeEntry) error {
	archive := tar.NewWriter(w)
	now := time.Now()
	for _, entry := range entries {
		header := &tar.Header{Name: entry.path, Mode: 0o644, ModTime: now, Typeflag: tar.TypeReg}
		if entry.mode == modeSubmodule { // its content is not part of the commit
			header.Name, header.Mode, header.Typeflag = entry.path+"/", 0o755, tar.TypeDir
			if err := archive.WriteHeader(header); err != nil {
				return err
			}
			continue
		}
		size, err := readObjectSize(objects, entry)
		if err != nil {
			return err
		}
		content := io.LimitReader(objects, size)
		switch entry.mode {
		case modeSymlink:
			link, err := io.ReadAll(content)
			if err != nil {
				return err
			}
			header.Typeflag, header.Mode, header.Linkname = tar.TypeSymlink, 0o777, string(link)
		case modeExecutable:
			header.Mode, header.Size = 0o755, size
		default:
			header.Size = size
		}
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := io.CopyN(archive, content, size); err != nil {
				return err
			}
		}
		if _, err := objects.Discard(1); err != nil {
			return err
		}
	}
	return archive.Close()
}

func readObjectSize(objects *bufio.Reader, entry treeEntry) (int64, error) {
	line, err := objects.ReadString('\n')
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(line)
	if len(fields) != 3 || fields[0] != entry.object || fields[1] != "blob" {
		return 0, fmt.Errorf("read %s: %s", entry.path, strings.TrimSpace(line))
	}
	return strconv.ParseInt(fields[2], 10, 64)
}

func runGit(ctx context.Context, repoPath string, args ...string) ([]byte, error) {
	out, err, execErr := subproc.RunGitOutputAfterAcquire(ctx, subproc.GitLifecycle, gitTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, append([]string{"-C", repoPath}, args...)...)
			subproc.PrepareGitCommand(cmd)
			return cmd
		})
	if err == nil {
		err = execErr
	}
	return out, err
}
