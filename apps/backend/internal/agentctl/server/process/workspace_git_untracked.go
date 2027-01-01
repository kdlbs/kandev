package process

import (
	"bytes"
	"context"
	"os"
	"strconv"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/subproc"
)

// gitUntrackedFilesArgs is the shared query for eligible untracked paths.
// Git applies the dependency-tree exclusion while walking the worktree, and
// NUL termination keeps valid paths independent from quoting or newlines.
var gitUntrackedFilesArgs = []string{
	"ls-files",
	"--others",
	"--exclude-standard",
	"--exclude=node_modules/",
	"-z",
}

func parseGitUntrackedOutput(ctx context.Context, output []byte) ([]string, error) {
	paths := make([]string, 0)
	for len(output) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		end := bytes.IndexByte(output, 0)
		if end < 0 {
			end = len(output)
		}
		if end > 0 {
			paths = append(paths, string(output[:end]))
		}
		if end == len(output) {
			break
		}
		output = output[end+1:]
	}
	return paths, nil
}

func (wt *WorkspaceTracker) applyUntrackedOutput(
	ctx context.Context,
	output []byte,
	update *types.GitStatusUpdate,
) error {
	paths, err := parseGitUntrackedOutput(ctx, output)
	if err != nil {
		return err
	}
	for _, filePath := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		update.Untracked = append(update.Untracked, filePath)
		fileInfo := types.FileInfo{
			Path:   filePath,
			Status: fileStatusUntracked,
		}
		if existing, ok := update.Files[filePath]; ok && existing.Staged {
			stagedChange := existing.StagedChange
			if stagedChange == nil {
				stagedChange = &types.FileChangeFacet{
					Status:  existing.Status,
					OldPath: existing.OldPath,
				}
			}
			fileInfo.StagedChange = stagedChange
			fileInfo.UnstagedChange = &types.FileChangeFacet{Status: fileStatusUntracked}
		}
		update.Files[filePath] = fileInfo
	}
	return nil
}

// A monitor reads the live index while a status observation pins its index.
// Only reuse the live read when the pinned file was current throughout.
type untrackedRead struct {
	output []byte
	stderr string
	index  os.FileInfo
}

func (wt *WorkspaceTracker) backgroundUntracked(ctx context.Context) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	key := "untracked:" + strconv.FormatUint(wt.gitStatusObservationID.Load(), 10)
	ch := wt.gitStatusGroup.DoChan(key, func() (any, error) {
		shared, finish, err := wt.beginGitStatusObservation()
		if err != nil {
			return nil, err
		}
		defer finish()
		before, _ := os.Stat(wt.gitIndexPath)
		output, stderr, err := wt.runPollingGitOutputWithStderr(shared, gitUntrackedFilesArgs...)
		after, _ := os.Stat(wt.gitIndexPath)
		read := untrackedRead{output: output, stderr: stderr}
		if before != nil && after != nil && os.SameFile(before, after) {
			read.index = before
		}
		return read, err
	})
	select {
	case <-ctx.Done():
		return nil, "", ctx.Err()
	case result := <-ch:
		read, _ := result.Val.(untrackedRead)
		if path := gitIndexFile(ctx); path != "" && result.Err == nil {
			pinned, err := os.Stat(path)
			if err != nil || read.index == nil || !os.SameFile(pinned, read.index) {
				out, err := wt.runGitOutputClass(ctx, subproc.GitBackground, true, gitUntrackedFilesArgs...)
				return out, "", err
			}
		}
		return read.output, read.stderr, result.Err
	}
}
