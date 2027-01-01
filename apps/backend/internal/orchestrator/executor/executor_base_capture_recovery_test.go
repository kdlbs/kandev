package executor

import (
	"context"
	"errors"
	"github.com/jmoiron/sqlx"
	kandevdb "github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
	"testing/synctest"

	client "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-PLATFORM-GIT-CAPTURE-RECOVERY-001.5
func TestExecutorBaseCaptureRecoveryPersistsEnrichedBaseline(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-123"] = &models.TaskSession{ID: "session-123"}
	manager := &recoveredGitStatusManager{
		mockAgentManager: &mockAgentManager{},
		status: &client.GitStatusResult{
			Success: true, StatusState: "ready", FilesComplete: true, DetailState: "ready",
			HeadCommit: "observed-head", BaseCommit: "recovered-merge-base",
		},
	}
	executor := newTestExecutor(t, manager, repo)

	executor.captureBaseCommit(context.Background(), "session-123", "", "")

	if manager.detailsCalls != 1 {
		t.Fatalf("enriched status calls = %d, want one", manager.detailsCalls)
	}
	if got := repo.sessions["session-123"].BaseCommitSHA; got != "recovered-merge-base" {
		t.Fatalf("saved base commit = %q, want recovered comparison baseline", got)
	}
}

func TestExecutorBaseCaptureRecoveryAcceptsLegacySuccessfulStatus(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-123"] = &models.TaskSession{ID: "session-123"}
	manager := &recoveredGitStatusManager{
		mockAgentManager: &mockAgentManager{},
		status: &client.GitStatusResult{
			Success: true, HeadCommit: "legacy-head", BaseCommit: "legacy-merge-base",
		},
	}
	executor := newTestExecutor(t, manager, repo)

	executor.captureBaseCommit(context.Background(), "session-123", "", "")

	if got := repo.sessions["session-123"].BaseCommitSHA; got != "legacy-merge-base" {
		t.Fatalf("saved base commit = %q, want the baseline from a legacy successful status", got)
	}
}

// @covers AC-PLATFORM-GIT-CAPTURE-RECOVERY-001.5
func TestExecutorBaseCaptureRecoveryRejectsUnavailableDetails(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-123"] = &models.TaskSession{ID: "session-123"}
	manager := &recoveredGitStatusManager{
		mockAgentManager: &mockAgentManager{},
		unavailableReads: 100,
	}
	executor := newTestExecutor(t, manager, repo)

	synctest.Test(t, func(t *testing.T) {
		executor.captureBaseCommit(t.Context(), "session-123", "", "")
	})

	if manager.detailsCalls != baseCommitStatusAttempts {
		t.Fatalf("enriched status calls = %d, want %d", manager.detailsCalls, baseCommitStatusAttempts)
	}
	if got := repo.sessions["session-123"].BaseCommitSHA; got != "" {
		t.Fatalf("saved base commit = %q, want no baseline from unavailable enrichment", got)
	}
}

// @covers AC-PLATFORM-GIT-CAPTURE-RECOVERY-001.5
func TestExecutorBaseCaptureRecoveryReadsAgainAfterBriefRace(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-123"] = &models.TaskSession{ID: "session-123"}
	manager := &recoveredGitStatusManager{
		mockAgentManager: &mockAgentManager{},
		unavailableReads: 1,
		status: &client.GitStatusResult{
			Success: true, StatusState: "ready", FilesComplete: true, DetailState: "ready",
			HeadCommit: "observed-head", BaseCommit: "recovered-merge-base",
		},
	}
	executor := newTestExecutor(t, manager, repo)

	synctest.Test(t, func(t *testing.T) {
		executor.captureBaseCommit(t.Context(), "session-123", "", "")
	})

	if manager.detailsCalls != 2 {
		t.Fatalf("enriched status calls = %d, want two", manager.detailsCalls)
	}
	if got := repo.sessions["session-123"].BaseCommitSHA; got != "recovered-merge-base" {
		t.Fatalf("saved base commit = %q, want the baseline from the second read", got)
	}
}

func TestExecutorBaseCaptureRecoveryStopsAtCallerDeadline(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-123"] = &models.TaskSession{ID: "session-123"}
	manager := &recoveredGitStatusManager{mockAgentManager: &mockAgentManager{}, unavailableReads: 100}
	executor := newTestExecutor(t, manager, repo)

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), baseCommitStatusRetryDelay/2)
		defer cancel()
		executor.captureBaseCommit(ctx, "session-123", "", "")
	})

	if manager.detailsCalls != 1 {
		t.Fatalf("enriched status calls = %d, want one before the deadline", manager.detailsCalls)
	}
}

// recoveredGitStatusManager reports unavailable details, in the shape the
// agentctl client returns them, for the first unavailableReads reads.
type recoveredGitStatusManager struct {
	*mockAgentManager
	status           *client.GitStatusResult
	unavailableReads int
	detailsCalls     int
}

func (m *recoveredGitStatusManager) GetGitStatusWithDetails(context.Context, string) (*client.GitStatusResult, error) {
	m.detailsCalls++
	if m.detailsCalls <= m.unavailableReads {
		return &client.GitStatusResult{
			StatusState: "ready", FilesComplete: true, DetailState: "unavailable",
			HeadCommit: "unrelated-head", ErrorCode: gitStatusDetailsUnavailableCode,
		}, errors.New("git status details unavailable: details_unavailable")
	}
	return m.status, nil
}

// @covers AC-EXECUTORS-REPOSITORY-BRANCH-003.1
func TestSSHCloneCapture(t *testing.T) {
	for _, status := range []string{models.ExecutorRunningStatusReady, models.ExecutorRunningStatusPrepared} {
		for _, specs := range [][]RepoSpec{nil, {{RepositoryID: "repo", BranchIdentitySlug: "main"}}} {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "capture.db")
			open := func() *tasksqlite.Repository {
				conn, err := kandevdb.OpenSQLite(path)
				require.NoError(t, err)
				db := sqlx.NewDb(conn, "sqlite3")
				t.Cleanup(func() { _ = db.Close() })
				repo, err := tasksqlite.NewWithDB(db, db, nil)
				require.NoError(t, err)
				return repo
			}
			repo := open()
			require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "Workspace"}))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", WorkspaceID: "ws", Title: "Task"}))
			require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "repo", WorkspaceID: "ws", Name: "repo"}))
			require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: "task", RepositoryID: "repo", BaseBranch: "main"}))
			req := &LaunchAgentRequest{ExecutorType: "ssh", RepositoryID: "repo", BranchIdentitySlug: "main", Repositories: specs}
			rows := environmentReposForLaunch(req, &LaunchAgentResponse{WorktreeBranch: "intent"})
			require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
				ID:           "env",
				TaskID:       "task",
				ExecutorType: "ssh",
				Status:       models.TaskEnvironmentStatusReady,
				Repos:        rows,
			}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID:                "session",
				TaskID:            "task",
				TaskEnvironmentID: "env",
				State:             models.TaskSessionStateRunning,
			}))
			require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				SessionID:        "session",
				TaskID:           "task",
				AgentExecutionID: "exec",
				Runtime:          "ssh",
				Status:           status,
			}))
			manager := &recoveredGitStatusManager{mockAgentManager: &mockAgentManager{getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return "exec", nil }}, status: &client.GitStatusResult{Success: true, Branch: "feature/actual", HeadCommit: "head", BaseCommit: "base", StatusState: "ready", FilesComplete: true, DetailState: "ready"}}
			e := newTestExecutor(t, manager, repo)
			e.captureBaseCommit(ctx, "session", "exec", "env")
			require.NoError(t, repo.DeleteExecutorRunningBySessionID(ctx, "session"))
			require.NoError(t, repo.Close())
			require.NoError(t, repo.DB().Close())
			sessions, err := open().ListTaskSessions(ctx, "task")
			require.NoError(t, err)
			require.Len(t, sessions, 1)
			require.Equal(t, "base", sessions[0].BaseCommitSHA)
			require.Empty(t, sessions[0].AgentExecutionID)
			require.Len(t, sessions[0].Worktrees, 1)
			row := sessions[0].Worktrees[0]
			require.Equal(t, "feature/actual", row.WorktreeBranch)
			require.Empty(t, row.WorktreePath)
			require.Empty(t, row.WorktreeID)
		}
	}
}
