package orchestrator

import (
	"context"
	"testing"
	"time"

	dynamic "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waitProfileID = "profile-1"

func waitTestService(t *testing.T) (*Service, *countingCapacityManager, *sqliterepo.Repository, func()) {
	t.Helper()
	svc, _, repo := capacityTestService(t, 4)
	manager := useCountingCapacityManager(t, svc, repo)
	resolver := newExplicitOnlyProfileExecutionResolver(t, waitProfileID)
	svc.SetProfileExecutionResolver(resolver)
	resolver.RecordFixedProfileFailure(context.Background(), waitProfileID,
		dynamic.ResourceKey(dynamic.ScopeProfile, waitProfileID), &routingerr.Error{Code: routingerr.CodeAccountBlocked})
	// Disabling the resolver is how a test ends the circuit.
	return svc, manager, repo, func() { resolver.SetEnabled(false) }
}

func seedWaitSession(t *testing.T, repo *sqliterepo.Repository, id string, state models.TaskSessionState, errorMessage string) *models.TaskSession {
	t.Helper()
	ctx := context.Background()
	seedTaskAndSession(t, repo, "task-"+id, "session-"+id, state)
	session, err := repo.GetTaskSession(ctx, "session-"+id)
	require.NoError(t, err)
	session.AgentProfileID = waitProfileID
	session.ErrorMessage = errorMessage
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	return session
}

func loadWaitSession(t *testing.T, repo *sqliterepo.Repository, id string) *models.TaskSession {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), id)
	require.NoError(t, err)
	return session
}

func TestFixedProfileWaitKeepsSessionUsable(t *testing.T) {
	ctx := context.Background()
	svc, _, repo, endCircuit := waitTestService(t)
	events := &mockEventBus{}
	svc.eventBus = events
	session := seedWaitSession(t, repo, "usable", models.TaskSessionStateWaitingForInput, "")

	require.True(t, svc.queueDrainBlockedByFixedProfile(ctx, session.ID))
	require.True(t, svc.queueDrainBlockedByFixedProfile(ctx, session.ID))

	waiting := loadWaitSession(t, repo, session.ID)
	assert.Empty(t, waiting.ErrorMessage, "a wait must not lock the composer")
	wait, ok := waiting.Metadata[fixedProfileWaitMetadataKey].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, waiting.QueueIncarnationID, wait["incarnation_id"])
	assert.Equal(t, string(routingerr.CodeAccountBlocked), wait["code"])
	assert.NotEmpty(t, wait["scope"])
	assert.NotEmpty(t, wait["since"])
	assert.NotContains(t, wait, "reset_at", "an owner hold has no reset")
	assert.Len(t, events.events, 1, "an unchanged wait publishes once")

	endCircuit()
	svc.resumeFixedProfileWaits(ctx)
	cleared := loadWaitSession(t, repo, session.ID)
	value, present := cleared.Metadata[fixedProfileWaitMetadataKey]
	assert.True(t, present, "the clear is stored so clients merge it")
	assert.Nil(t, value)
	listed, err := repo.ListFixedProfileWaitSessions(ctx)
	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestFixedProfileWaitPreservesOtherErrors(t *testing.T) {
	ctx := context.Background()
	svc, _, repo, _ := waitTestService(t)
	other := seedWaitSession(t, repo, "other", models.TaskSessionStateWaitingForInput, "git checkout failed")
	failed := seedWaitSession(t, repo, "failed", models.TaskSessionStateFailed, "boom")

	svc.queueDrainBlockedByFixedProfile(ctx, other.ID)
	svc.queueDrainBlockedByFixedProfile(ctx, failed.ID)

	assert.Equal(t, "git checkout failed", loadWaitSession(t, repo, other.ID).ErrorMessage)
	terminal := loadWaitSession(t, repo, failed.ID)
	assert.Equal(t, "boom", terminal.ErrorMessage)
	assert.Equal(t, models.TaskSessionStateFailed, terminal.State)
	assert.Nil(t, terminal.Metadata[fixedProfileWaitMetadataKey])
}

func TestFixedProfileWaitNormalizesLegacyErrorOnce(t *testing.T) {
	ctx := context.Background()
	svc, _, repo, _ := waitTestService(t)
	events := &mockEventBus{}
	svc.eventBus = events
	legacy := seedWaitSession(t, repo, "legacy", models.TaskSessionStateWaitingForInput,
		"resource suspended: scope=credential code=quota_limited reset=2026-01-01T00:00:00Z")
	newer := seedWaitSession(t, repo, "newer", models.TaskSessionStateWaitingForInput, "newer diagnostic")
	for _, session := range []*models.TaskSession{legacy, newer} {
		require.NoError(t, repo.SetSessionMetadataKey(ctx, session.ID, fixedProfileWaitMetadataKey,
			map[string]interface{}{"incarnation_id": session.QueueIncarnationID, "since": time.Now().UTC().Format(time.RFC3339)}))
	}

	svc.resumeFixedProfileWaits(ctx)
	published := len(events.events)
	svc.resumeFixedProfileWaits(ctx)

	assert.Empty(t, loadWaitSession(t, repo, legacy.ID).ErrorMessage)
	assert.Equal(t, "newer diagnostic", loadWaitSession(t, repo, newer.ID).ErrorMessage)
	assert.Equal(t, 2, published, "one event for each normalized record")
	assert.Len(t, events.events, published, "a second sweep must not write again")
}

func TestFixedProfileWaitStartsCreatedSessionFromQueue(t *testing.T) {
	ctx := context.Background()
	svc, manager, repo, endCircuit := waitTestService(t)
	session := seedWaitSession(t, repo, "created", models.TaskSessionStateCreated, "")
	seedCapacityTaskRepo(t, svc, session.TaskID)

	_, err := svc.StartCreatedSession(ctx, session.TaskID, session.ID, waitProfileID, "first message", true, true, false, nil, nil)
	require.True(t, isFixedProfileSuspendedError(err), "got %v", err)
	require.NoError(t, svc.QueueUserPrompt(ctx, session.TaskID, session.ID, "first message", "", true, nil,
		map[string]interface{}{messagequeue.MetadataDurableTranscriptMessageID: "message-1"}, true))
	waiting := loadWaitSession(t, repo, session.ID)
	require.Equal(t, models.TaskSessionStateWaitingForInput, waiting.State)
	require.Empty(t, waiting.ErrorMessage)

	endCircuit()
	svc.resumeFixedProfileWaits(ctx)
	svc.retryMessageCapacityWaits(ctx)
	require.Equal(t, int32(1), manager.launches.Load(), "the queue starts the never-started agent")

	manager.promptDone = make(chan struct{})
	// Boot readiness must follow the asynchronous start callback, as it does live.
	require.Eventually(t, func() bool {
		return loadWaitSession(t, repo, session.ID).State != models.TaskSessionStateStarting
	}, 3*time.Second, 5*time.Millisecond)
	// The mock launch does not persist the runtime the lifecycle manager would.
	started := loadWaitSession(t, repo, session.ID)
	started.AgentExecutionID = "execution-1"
	require.NoError(t, repo.UpdateTaskSession(ctx, started))
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "execution-1")
	svc.handleAgentBootReady(ctx, watcher.AgentEventData{
		TaskID: session.TaskID, SessionID: session.ID, AgentExecutionID: "execution-1",
	})
	waitForCapacityPrompt(t, manager.mockAgentManager)

	manager.mu.Lock()
	defer manager.mu.Unlock()
	require.Len(t, manager.capturedPrompts, 1)
	assert.Contains(t, manager.capturedPrompts[0], "first message")
	assert.Equal(t, int32(1), manager.launches.Load())
}
