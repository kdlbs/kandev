package lifecycle

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/repoclone"
)

func TestWorktreePreparerReportsCreationAfterRepositoryRefresh(t *testing.T) {
	repositoryPath := initBareGitRepo(t, "refresh-progress")
	preparer, _, _ := newPreparerForTestWithStore(t)
	refreshStarted := make(chan struct{})
	refreshRelease := make(chan struct{})
	refreshCompleted := make(chan struct{})
	var releaseOnce sync.Once
	releaseRefresh := func() { releaseOnce.Do(func() { close(refreshRelease) }) }
	t.Cleanup(releaseRefresh)

	type outcome struct {
		result *EnvPrepareResult
		err    error
	}
	done := make(chan outcome, 1)
	events := make(chan PrepareStep, 16)
	req := &EnvPrepareRequest{
		TaskID: "task-refresh-progress", SessionID: "session-refresh-progress",
		TaskTitle: "Refresh progress", ExecutorType: executor.NameStandalone,
		TaskDirName: "refresh-progress_abc", UseWorktree: true, RepositoryID: "repo-refresh-progress",
		RepositoryPath: repositoryPath, RepoName: "refresh-progress", BaseBranch: "main",
		RefreshRepositoryWithState: func(context.Context) (repoclone.RemoteRefState, error) {
			close(refreshStarted)
			<-refreshRelease
			close(refreshCompleted)
			return repoclone.RemoteRefStateUnknown, nil
		},
	}
	go func() {
		result, err := preparer.Prepare(context.Background(), req, func(step PrepareStep, _, _ int) {
			events <- step
		})
		done <- outcome{result: result, err: err}
	}()

	select {
	case <-refreshStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("repository refresh did not start")
	}
	reportedEarlyCreation := false
	for {
		select {
		case step := <-events:
			reportedEarlyCreation = reportedEarlyCreation ||
				step.Kind == "worktree_create" && step.Status == PrepareStepRunning
		default:
			goto refreshBlocked
		}
	}

refreshBlocked:
	releaseRefresh()
	result := <-done
	if result.err != nil {
		t.Fatalf("Prepare() error = %v", result.err)
	}
	if result.result == nil || !result.result.Success {
		t.Fatalf("Prepare() result = %+v, want success", result.result)
	}

	reportedCreation := false
	for {
		select {
		case step := <-events:
			if step.Kind == "worktree_create" && step.Status == PrepareStepRunning {
				reportedCreation = true
				select {
				case <-refreshCompleted:
				default:
					t.Fatal("worktree creation started before repository refresh completed")
				}
			}
		default:
			if reportedEarlyCreation {
				t.Fatal("worktree creation was reported while repository refresh was blocked")
			}
			if !reportedCreation {
				t.Fatal("worktree creation running step was not reported")
			}
			return
		}
	}
}
