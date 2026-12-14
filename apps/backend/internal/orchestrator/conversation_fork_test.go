package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/queue"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	protocol "github.com/kdlbs/kandev/apps/backend/pkg/codexappserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testCodexNativeAgentID = "5f0f6b9e-8f4e-4f7a-9e2c-3d1b7a6c8e10"

type forkTestTurnService struct {
	TurnService
	turn   *models.Turn
	active *models.Turn
}

func (s *forkTestTurnService) GetTurn(context.Context, string) (*models.Turn, error) {
	return s.turn, nil
}

func (s *forkTestTurnService) GetActiveTurn(context.Context, string) (*models.Turn, error) {
	return s.active, nil
}

type forkTestAgentManager struct {
	*mockAgentManager
	forkCalls        int
	forkID           string
	forkErr          error
	forkSessionID    string
	forkProviderTurn string
}

type failProviderForkMetadataWrite struct {
	sessionExecutorStore
	failed bool
}

func (r *failProviderForkMetadataWrite) SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error {
	operation, ok := value.(map[string]interface{})
	if !r.failed && ok && operation[codexForkStatusKey] == codexForkStatusProviderReady {
		r.failed = true
		return errors.New("provider identity persistence failed")
	}
	return r.sessionExecutorStore.SetSessionMetadataKey(ctx, sessionID, key, value)
}

func (m *forkTestAgentManager) ForkSessionBySessionID(_ context.Context, sessionID, providerTurnID string) (string, error) {
	m.forkCalls++
	m.forkSessionID = sessionID
	m.forkProviderTurn = providerTurnID
	return m.forkID, m.forkErr
}

func newForkTestService(t *testing.T, manager executor.AgentManagerClient, active *models.Turn, existing ...*sqliterepo.Repository) (*Service, *sqliterepo.Repository, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	var repo *sqliterepo.Repository
	if len(existing) == 0 {
		repo = setupTestRepo(t)
	} else {
		repo = existing[0]
	}
	seedExecutorRow(t, repo, "executor-local", models.ExecutorTypeLocal)
	seedSession(t, repo, "task-fork", "session-fork", "step1")
	source, err := repo.GetTaskSession(ctx, "session-fork")
	require.NoError(t, err)
	source.State = models.TaskSessionStateWaitingForInput
	source.AgentProfileID = "profile-codex-native"
	source.AgentProfileSnapshot = map[string]interface{}{
		"agent_id":   testCodexNativeAgentID,
		"agent_name": "codex-app-server",
	}
	source.ExecutorID = "executor-local"
	source.ExecutorProfileID = "executor-profile-local"
	require.NoError(t, repo.UpdateTaskSession(ctx, source))

	now := time.Now().UTC()
	completedAt := now
	turn := &models.Turn{
		ID:            "turn-fork",
		TaskSessionID: source.ID,
		TaskID:        source.TaskID,
		StartedAt:     now.Add(-time.Minute),
		CompletedAt:   &completedAt,
		Metadata: map[string]interface{}{
			"agent_type":                        "codex-app-server",
			models.TurnMetaKeyCodexNativeTurnID: "provider-turn-1",
		},
		CreatedAt: now.Add(-time.Minute),
		UpdatedAt: now,
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task-fork"] = &v1.Task{ID: "task-fork"}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, manager)
	svc.config.CodexAppServerEnabled = true
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.queue = queue.NewTaskQueue(10)
	svc.scheduler = scheduler.NewScheduler(svc.queue, svc.executor, taskRepo, testLogger(), scheduler.DefaultSchedulerConfig())
	svc.SetTurnService(&forkTestTurnService{turn: turn, active: active})
	return svc, repo, source
}

func TestForkOwnershipAndIdempotency(t *testing.T) {
	ctx := context.Background()
	requestID := uuid.NewString()

	t.Run("disabled provider does not leave a request marker", func(t *testing.T) {
		manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
		svc, repo, _ := newForkTestService(t, manager, nil)
		svc.config.CodexAppServerEnabled = false

		_, err := svc.ForkConversation(ctx, ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		})
		require.ErrorIs(t, err, ErrCodexForkUnsupported)
		require.Zero(t, manager.forkCalls)
		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		require.NotContains(t, source.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
	})

	t.Run("unavailable fork capability does not claim the request", func(t *testing.T) {
		svc, repo, _ := newForkTestService(t, &mockAgentManager{}, nil)
		_, err := svc.ForkConversation(ctx, ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		})
		require.ErrorIs(t, err, ErrCodexForkUnsupported)
		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		require.NotContains(t, source.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
	})

	t.Run("ambiguous provider result is not retried", func(t *testing.T) {
		manager := &forkTestAgentManager{
			mockAgentManager: &mockAgentManager{},
			forkErr:          errors.New("connection lost after request write"),
		}
		svc, repo, _ := newForkTestService(t, manager, nil)
		req := ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		}
		_, firstErr := svc.ForkConversation(ctx, req)
		require.ErrorIs(t, firstErr, ErrCodexForkUncertain)
		_, secondErr := svc.ForkConversation(ctx, req)
		require.ErrorIs(t, secondErr, ErrCodexForkUncertain)
		require.Equal(t, 1, manager.forkCalls)

		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		record := readCodexForkOperation(source.Metadata[models.SessionMetaKeyCodexForkRequestPrefix+requestID])
		require.Equal(t, codexForkStatusUncertain, record[codexForkStatusKey])
	})

	t.Run("provider success with failed local persistence is uncertain", func(t *testing.T) {
		manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
		svc, repo, _ := newForkTestService(t, manager, nil)
		svc.repo = &failProviderForkMetadataWrite{sessionExecutorStore: svc.repo}
		req := ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		}
		_, firstErr := svc.ForkConversation(ctx, req)
		require.ErrorContains(t, firstErr, "provider identity persistence failed")
		_, secondErr := svc.ForkConversation(ctx, req)
		require.ErrorIs(t, secondErr, ErrCodexForkUncertain)
		require.Equal(t, 1, manager.forkCalls)

		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		record := readCodexForkOperation(source.Metadata[models.SessionMetaKeyCodexForkRequestPrefix+requestID])
		require.Equal(t, codexForkStatusUncertain, record[codexForkStatusKey])
	})

	t.Run("known pre-provider refusal releases the request for retry", func(t *testing.T) {
		manager := &forkTestAgentManager{
			mockAgentManager: &mockAgentManager{},
			forkErr:          protocol.ErrForkPrecondition,
		}
		svc, repo, _ := newForkTestService(t, manager, nil)
		req := ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		}
		_, firstErr := svc.ForkConversation(ctx, req)
		if errors.Is(firstErr, ErrCodexForkUncertain) {
			t.Fatalf("pre-provider refusal was marked uncertain: %v", firstErr)
		}
		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		require.NotContains(t, source.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)

		manager.forkErr = nil
		manager.forkID = "fork-thread"
		second, err := svc.ForkConversation(ctx, req)
		require.NoError(t, err)
		require.NotEmpty(t, second.SessionID)
		require.Equal(t, 2, manager.forkCalls)
	})

	t.Run("source activity is rejected before provider fork", func(t *testing.T) {
		manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
		active := &models.Turn{ID: "active-turn"}
		svc, repo, _ := newForkTestService(t, manager, active)
		_, err := svc.ForkConversation(ctx, ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		})
		require.ErrorIs(t, err, ErrCodexForkActive)
		require.Zero(t, manager.forkCalls)
		source, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		require.NotContains(t, source.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
	})

	t.Run("codex acp source is rejected before provider fork", func(t *testing.T) {
		manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
		svc, repo, source := newForkTestService(t, manager, nil)
		source.AgentProfileSnapshot = map[string]interface{}{
			"agent_id":   testCodexNativeAgentID,
			"agent_name": "codex-acp",
		}
		require.NoError(t, repo.UpdateTaskSession(ctx, source))

		_, err := svc.ForkConversation(ctx, ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		})
		require.ErrorIs(t, err, ErrCodexForkUnsupported)
		require.Zero(t, manager.forkCalls)
		stored, err := repo.GetTaskSession(ctx, "session-fork")
		require.NoError(t, err)
		require.NotContains(t, stored.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
		all, err := repo.ListTaskSessions(ctx, "task-fork")
		require.NoError(t, err)
		require.Len(t, all, 1)
	})

	t.Run("successful request reuses one persisted destination", func(t *testing.T) {
		manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
		svc, repo, source := newForkTestService(t, manager, nil)
		req := ForkConversationRequest{
			TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
		}
		first, err := svc.ForkConversation(ctx, req)
		require.NoError(t, err)
		require.NotEmpty(t, first.SessionID)
		require.Equal(t, string(models.TaskSessionStateCreated), first.State)
		second, err := svc.ForkConversation(ctx, req)
		require.NoError(t, err)
		require.Equal(t, first.SessionID, second.SessionID)
		require.Equal(t, 1, manager.forkCalls)

		destination, err := repo.GetTaskSession(ctx, first.SessionID)
		require.NoError(t, err)
		require.Equal(t, source.AgentProfileID, destination.AgentProfileID)
		require.Equal(t, source.ExecutorID, destination.ExecutorID)
		require.Equal(t, source.ExecutorProfileID, destination.ExecutorProfileID)
		require.Equal(t, "fork-thread", destination.DownstreamACPSessionID)
		require.Equal(t, source.ID, destination.Metadata["codex_fork_source_session_id"])
		require.Equal(t, "turn-fork", destination.Metadata["codex_fork_source_turn_id"])
		all, err := repo.ListTaskSessions(ctx, "task-fork")
		require.NoError(t, err)
		require.Len(t, all, 2)
	})
}

func TestForkConversationRequiresSessionPromptScope(t *testing.T) {
	manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
	svc, repo, _ := newForkTestService(t, manager, nil)
	svc.SetSessionAccessChecker(func(context.Context, string) error { return nil })
	svc.SetTaskAccessChecker(func(context.Context, string) error { return nil })
	denied := errors.New("session.prompt denied")
	svc.SetSessionPromptChecker(func(context.Context, string) error { return denied })
	requestID := uuid.NewString()

	_, err := svc.ForkConversation(context.Background(), ForkConversationRequest{
		TaskID: "task-fork", SourceSessionID: "session-fork", TurnID: "turn-fork", RequestID: requestID,
	})
	require.ErrorIs(t, err, denied)
	require.Zero(t, manager.forkCalls)
	source, err := repo.GetTaskSession(context.Background(), "session-fork")
	require.NoError(t, err)
	require.NotContains(t, source.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
}

func TestForkConversationRetiredRetryRequiresExplicitCreationAndBlocksPendingOwnership(t *testing.T) {
	ctx := context.Background()
	base := setupAutomationRetentionFixture(t)
	manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
	svc, repo, source := newForkTestService(t, manager, nil, base.repo)
	svc.SetAutomationService(base.autoSvc)
	_, err := base.db.Exec(`INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) VALUES ('retired-retry',?,-1)`, source.TaskID)
	require.NoError(t, err)
	response, err := svc.ForkConversation(ctx, ForkConversationRequest{TaskID: source.TaskID, SourceSessionID: source.ID, TurnID: "turn-fork", RequestID: uuid.NewString()})
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)
	require.Equal(t, 1, manager.forkCalls)
	var permits int
	require.NoError(t, base.db.Get(&permits, `SELECT COUNT(*) FROM task_creation_authorizations`))
	require.Zero(t, permits)
	a := &automation.Automation{WorkspaceID: "workspace", Name: "pending retry", Enabled: true}
	require.NoError(t, base.autoStore.CreateAutomation(ctx, a))
	run := &automation.AutomationRun{ID: "pending-fork-retry", AutomationID: a.ID, TaskID: source.TaskID, SessionID: source.ID, TurnID: "turn-fork", Status: automation.RunStatusTaskCreated, RetryGroupID: "pending-fork-group", RetryGroupGeneration: 1, RetryState: automation.RetryStateTriggered}
	require.NoError(t, base.autoStore.CreateRetryGroup(ctx, &automation.RetryGroup{ID: run.RetryGroupID, AutomationID: a.ID, Generation: 1, State: automation.RetryGroupLive}))
	require.NoError(t, base.autoStore.CreateRun(ctx, run))
	requestID := uuid.NewString()
	_, err = svc.ForkConversation(ctx, ForkConversationRequest{TaskID: source.TaskID, SourceSessionID: source.ID, TurnID: "turn-fork", RequestID: requestID})
	require.ErrorIs(t, err, automation.ErrRetryLaunchUncertain)
	require.Equal(t, 1, manager.forkCalls, "unresolved ownership cannot fork at the provider boundary")
	updated, err := repo.GetTaskSession(ctx, source.ID)
	require.NoError(t, err)
	require.NotContains(t, updated.Metadata, models.SessionMetaKeyCodexForkRequestPrefix+requestID)
}

func TestForkConversationOfficeSourceDoesNotUseLaunchProfilePreview(t *testing.T) {
	ctx := context.Background()
	svc, repoView, _ := newOfficeEnsureService(t)
	sqlRepo, ok := repoView.(*sqliterepo.Repository)
	require.True(t, ok)
	now := time.Now().UTC()
	source := &models.TaskSession{
		ID: "session-office-fork", TaskID: "t-prepare", AgentProfileID: "agent-ceo",
		ExecutionProfileID: "agent-ceo", State: models.TaskSessionStateWaitingForInput,
		AgentProfileSnapshot: map[string]interface{}{
			"agent_id":   testCodexNativeAgentID,
			"agent_name": "codex-app-server",
		},
		Metadata:  map[string]interface{}{"acp_session_id": "source-acp-session"},
		StartedAt: now, UpdatedAt: now,
	}
	require.NoError(t, sqlRepo.CreateTaskSession(ctx, source))

	manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-office-thread"}
	svc.agentManager = manager
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, sqlRepo, testLogger(), executor.ExecutorConfig{}))
	svc.config.CodexAppServerEnabled = true
	completedAt := time.Now().UTC()
	turnService := &forkTestTurnService{turn: &models.Turn{
		ID: "turn-office-fork", TaskID: source.TaskID, TaskSessionID: source.ID,
		StartedAt: time.Now().Add(-time.Minute), CompletedAt: &completedAt,
		Metadata: map[string]interface{}{
			"agent_type":                        "codex-app-server",
			models.TurnMetaKeyCodexNativeTurnID: "provider-turn-office",
		},
	}}
	svc.SetTurnService(turnService)
	previewCalls := 0
	svc.SetOfficeLaunchProfilePreview(func(context.Context, string, string) (string, error) {
		previewCalls++
		return "profile-routed", nil
	})

	response, err := svc.ForkConversation(ctx, ForkConversationRequest{
		TaskID: source.TaskID, SourceSessionID: source.ID, TurnID: turnService.turn.ID, RequestID: uuid.NewString(),
	})
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)
	assert.Zero(t, previewCalls, "fork preparation must not route and rebind its source session")
	updatedSource, err := svc.repo.GetTaskSession(ctx, source.ID)
	require.NoError(t, err)
	assert.Equal(t, "agent-ceo", updatedSource.ExecutionProfileID)
	assert.Equal(t, "source-acp-session", updatedSource.Metadata["acp_session_id"])
}
