package orchestrator

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

const (
	titleTask    = "task-title"
	titleSession = "session-title"

	provisionalTitle = "Provisional"
)

// pendingTitleStore applies the same conditional write as the task service.
type pendingTitleStore struct{ repo *sqliterepo.Repository }

func (s pendingTitleStore) SetPendingAgentTitle(
	ctx context.Context, taskID, sessionID, title string,
) (*models.Task, bool, string, error) {
	accepted, err := s.repo.SetTaskTitleIfPending(ctx, taskID, sessionID, title)
	if err != nil {
		return nil, false, "", err
	}
	task, err := s.repo.GetTask(ctx, taskID)
	return task, accepted, "", err
}

func newNativeTitleService(t *testing.T) (*Service, *sqliterepo.Repository) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, titleTask, titleSession, "step1")
	task, err := repo.GetTask(t.Context(), titleTask)
	require.NoError(t, err)
	task.Title = provisionalTitle
	task.Description = "Please repair the login redirect because users are sent to the wrong page"
	require.NoError(t, repo.UpdateTask(t.Context(), task))
	require.NoError(t, repo.SetTaskMetadataKey(t.Context(), titleTask, models.MetaKeyAgentTitlePending, true))
	require.NoError(t, repo.SetTaskMetadataKey(t.Context(), titleTask, models.MetaKeyAgentTitleOwnerSessionID, titleSession))
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.SetPendingTaskTitleSetter(pendingTitleStore{repo})
	return svc, repo
}

func sendNativeTitle(svc *Service, sessionID, title string, candidate bool) {
	svc.handleSessionInfoEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: titleTask, SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			ACPSessionID: "acp-1", SessionTitle: title, TaskTitleCandidate: candidate,
		},
	})
}

func requireTaskTitle(t *testing.T, repo *sqliterepo.Repository, title string, pending bool) {
	t.Helper()
	task, err := repo.GetTask(t.Context(), titleTask)
	require.NoError(t, err)
	require.Equal(t, title, task.Title)
	require.Equal(t, pending, models.IsAgentTitlePending(task.Metadata))
}

func TestNativeTaskTitleFirstAcceptedTitleWins(t *testing.T) {
	svc, repo := newNativeTitleService(t)

	sendNativeTitle(svc, titleSession, "Repair login redirect", true)
	requireTaskTitle(t, repo, "Repair login redirect", false)

	sendNativeTitle(svc, titleSession, "A later provider title", true)
	requireTaskTitle(t, repo, "Repair login redirect", false)
	session, err := repo.GetTaskSession(t.Context(), titleSession)
	require.NoError(t, err)
	info, ok := session.Metadata["acp"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "A later provider title", info["title"], "the provider title still updates")
}

func TestNativeTaskTitleKeepsTitleChosenByTool(t *testing.T) {
	svc, repo := newNativeTitleService(t)
	accepted, err := repo.SetTaskTitleIfPending(t.Context(), titleTask, titleSession, "Chosen by the tool")
	require.NoError(t, err)
	require.True(t, accepted)

	sendNativeTitle(svc, titleSession, "Repair login redirect", true)

	requireTaskTitle(t, repo, "Chosen by the tool", false)
}

func TestNativeTaskTitleLeavesHandoffPending(t *testing.T) {
	cases := map[string]struct {
		session, title string
		candidate      bool
	}{
		"not qualified":        {titleSession, "Repair login redirect", false},
		"not the owner":        {"another-session", "Repair login redirect", true},
		"empty":                {titleSession, "  ", true},
		"copied prompt":        {titleSession, "Please repair the login redirect because…", true},
		"copied system tag":    {titleSession, "<kandev-system>KANDEV", true},
		"escaped system tag":   {titleSession, "&lt;kandev-system&gt; KANDEV", true},
		"copied system prompt": {titleSession, "KANDEV MCP TOOLS", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, repo := newNativeTitleService(t)
			sendNativeTitle(svc, tc.session, tc.title, tc.candidate)
			requireTaskTitle(t, repo, provisionalTitle, true)
		})
	}
}

func TestNativeTaskTitleRejectsCopyInAnotherUnicodeForm(t *testing.T) {
	require.False(t, usableNativeTitle("Caf\u00e9 login", []string{"Cafe\u0301 login is broken"}))
	require.False(t, usableNativeTitle("Cafe\u0301 login", []string{"Caf\u00e9 login is broken"}))
}

func TestTitleBranchWorkersStopWithTheService(t *testing.T) {
	var workers titleBranchWorkers
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	var cause error
	workers.launch(ctx, func(workCtx context.Context) {
		close(started)
		<-workCtx.Done()
		cause = workCtx.Err()
	})
	cancel() // the event context does not own the rename
	<-started

	workers.shutdown()

	require.ErrorIs(t, cause, context.Canceled, "shutdown must drain the worker")
}

func TestContextWindowKnownStateWithoutSizeUsesLegacyResolution(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())

	svc.handleContextWindowUpdated(t.Context(), watcher.ContextWindowData{
		TaskID: "task1", TaskSessionID: "session1",
		ContextWindowState: streams.ContextWindowStateKnown, ContextWindowUsed: 10,
	})

	session, err := repo.GetTaskSession(t.Context(), "session1")
	require.NoError(t, err)
	require.NotContains(t, session.Metadata, models.SessionMetaKeyContextWindow,
		"without a size or a catalog entry there is nothing to show")
}

func TestNativeTaskTitleRenamesGeneratedBranch(t *testing.T) {
	svc, repo := newNativeTitleService(t)
	ctx, now, root := t.Context(), time.Now().UTC(), t.TempDir()
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-1", WorkspaceID: "ws1", Name: "backend", DefaultBranch: "main",
		WorktreeBranchTemplate: "feature/{title}", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-repo-1", TaskID: titleTask, RepositoryID: "repo-1", BaseBranch: "main",
	}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-1", TaskID: titleTask, ExecutorType: string(models.ExecutorTypeWorktree),
		WorkspacePath: root, Status: models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{{
			ID: "env-repo-1", RepositoryID: "repo-1", BranchSlug: "main", WorktreeID: "wt-1",
			WorktreePath: filepath.Join(root, "backend"), WorktreeBranch: "feature/provisional",
		}},
	}))
	session, err := repo.GetTaskSession(ctx, titleSession)
	require.NoError(t, err)
	session.TaskEnvironmentID = "env-1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	renamed := make(chan struct{})
	runtime := &titleBranchRuntimeStub{onRename: func() { close(renamed) }}
	svc.SetTitleBranchRuntime(runtime)

	sendNativeTitle(svc, titleSession, "Repair login", true)

	select {
	case <-renamed:
	case <-time.After(5 * time.Second):
		t.Fatal("the generated branch was not renamed")
	}
	require.Equal(t, "feature/repair-login", runtime.calls[0].newName)
	require.Eventually(t, func() bool {
		worktrees, listErr := repo.ListTaskSessionWorktrees(ctx, titleSession)
		return listErr == nil && len(worktrees) == 1 && worktrees[0].WorktreeBranch == "feature/repair-login"
	}, 5*time.Second, 10*time.Millisecond)
}

type titleForwardingManager struct {
	*mockAgentManager
	forward func(ctx context.Context, sessionID, title string) (string, error)
}

func (m *titleForwardingManager) SetSessionTitleBySessionID(
	ctx context.Context, sessionID, title string,
) (string, error) {
	return m.forward(ctx, sessionID, title)
}

func TestRenameSessionForwardsSavedName(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateRunning)
	var forwarded []string
	manager := &titleForwardingManager{mockAgentManager: &mockAgentManager{}}
	manager.forward = func(ctx context.Context, sessionID, title string) (string, error) {
		deadline, bounded := ctx.Deadline()
		require.True(t, bounded)
		require.LessOrEqual(t, time.Until(deadline), providerTitleRenameTimeout)
		saved, err := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, err)
		require.Equal(t, title, saved.Name, "the local name must be saved first")
		forwarded = append(forwarded, title)
		return "", errors.New("the agent rejected the title")
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

	require.NoError(t, svc.RenameSession(t.Context(), "session1", "  reviewer  "))
	require.NoError(t, svc.RenameSession(t.Context(), "session1", ""))

	require.Equal(t, []string{"reviewer"}, forwarded, "clearing the local name keeps the provider title")
}

func TestContextWindowUpdateWithUnknownUse(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	bus := &recordingEventBus{}
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.eventBus = bus
	known := func(used int64) watcher.ContextWindowData {
		return watcher.ContextWindowData{
			TaskID: "task1", TaskSessionID: "session1", ContextWindowState: streams.ContextWindowStateKnown,
			ContextWindowSize: 200_000, ContextWindowUsed: used, ContextWindowRemaining: 200_000 - used,
		}
	}
	svc.handleContextWindowUpdated(t.Context(), known(150_000))
	svc.handleContextWindowUpdated(t.Context(), watcher.ContextWindowData{
		TaskID: "task1", TaskSessionID: "session1",
		ContextWindowState: streams.ContextWindowStateUsedUnknown, ContextWindowSize: 200_000,
	})

	session, err := repo.GetTaskSession(t.Context(), "session1")
	require.NoError(t, err)
	window, ok := session.Metadata[models.SessionMetaKeyContextWindow].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, streams.ContextWindowStateUsedUnknown, window["state"])
	require.EqualValues(t, 200_000, window["size"])
	require.NotContains(t, window, "used")
	require.Len(t, bus.events, 2, "clients must learn that the reading was withdrawn")

	svc.handleContextWindowUpdated(t.Context(), known(20_000))
	session, err = repo.GetTaskSession(t.Context(), "session1")
	require.NoError(t, err)
	require.EqualValues(t, 1, session.Metadata[models.SessionMetaKeyContextCompactionCount],
		"the drop across the gap is still one compaction")
}
