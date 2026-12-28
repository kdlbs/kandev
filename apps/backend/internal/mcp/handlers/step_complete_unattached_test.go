package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type failSecondWorkflowTurnLookup struct {
	*sqliterepo.Repository
}

func (r *failSecondWorkflowTurnLookup) GetTurn(ctx context.Context, turnID string) (*models.Turn, error) {
	return nil, errors.New("turn lookup failed")
}

type failWorkflowTurnListing struct {
	*sqliterepo.Repository
}

func (r *failWorkflowTurnListing) ListTurnsBySession(context.Context, string) ([]*models.Turn, error) {
	return nil, errors.New("turn listing failed")
}

func setWorkflowEndpointReason(t *testing.T, f *selfStartedFixture, reason string) {
	t.Helper()
	_, _, err := f.repo.PatchTurnMetadata(t.Context(), "session", selfStartedPrompt, map[string]interface{}{
		models.TurnMetaKeyWorkflowEndpointUnattachedReason: reason,
	})
	require.NoError(t, err)
}

func TestStepCompleteUnattachedOwner(t *testing.T) {
	for _, test := range []struct {
		name    string
		reason  string
		message string
	}{
		{name: "unsupported", reason: "unsupported", message: stepCompletionEndpointUnsupported},
		{name: "background work", reason: "background_work", message: stepCompletionEndpointBackgroundWork},
		{name: "unverified", reason: "unverified", message: stepCompletionOwnerUnavailableMessage},
		{name: "unknown", reason: "future_reason", message: stepCompletionOwnerUnavailableMessage},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newSelfStartedFixture(t)
			setWorkflowEndpointReason(t, f, test.reason)
			payload := f.signal(t, "session", selfStartedPrompt)
			require.Equal(t, "VALIDATION_ERROR", payload["code"])
			require.Equal(t, test.message, payload["message"])
			f.requireUntouched(t)
		})
	}
}

func TestStepCompleteAcceptsLateVerifiedWorkflowEndpoint(t *testing.T) {
	f := newSelfStartedFixture(t)
	turnID := f.wake(t, "text")
	_, _, err := f.repo.PatchTurnMetadata(t.Context(), "session", turnID, map[string]interface{}{
		models.TurnMetaKeyWorkflowEndpointUnattachedReason: "unverified",
	})
	require.NoError(t, err)
	response, err := f.handlers.handleStepComplete(t.Context(), makeWSMessage(t, ws.ActionMCPStepComplete, map[string]any{
		"task_id": "task", "session_id": "session", "workflow_invocation_id": turnID,
		"workflow_invocation_connected": true, "summary": "late MCP handshake completed",
	}))
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, true, payload["accepted"])
	session, err := f.repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	signal, ok := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, turnID, signal.SourceTurnID)
}

func TestStepCompleteUnattachedOwnerLookupFailuresStayUnavailable(t *testing.T) {
	t.Run("turn lookup", func(t *testing.T) {
		f := newSelfStartedFixture(t)
		setWorkflowEndpointReason(t, f, "unsupported")
		task, err := f.repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		launch, err := f.handlers.stepCompletionLaunchStep(t.Context(), "session", task.WorkflowStepID, selfStartedPrompt)
		require.NoError(t, err)
		f.handlers.sessionRepo = &failSecondWorkflowTurnLookup{Repository: f.repo}
		require.Equal(t, stepCompletionOwnerUnavailableMessage,
			f.handlers.stepCompletionOwnerMessage(t.Context(), task, "session", launch))
	})

	t.Run("turn listing", func(t *testing.T) {
		f := newSelfStartedFixture(t)
		task, err := f.repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		launch, err := f.handlers.stepCompletionLaunchStep(t.Context(), "session", task.WorkflowStepID, selfStartedPrompt)
		require.NoError(t, err)
		f.handlers.sessionRepo = &failWorkflowTurnListing{Repository: f.repo}
		require.Equal(t, stepCompletionOwnerUnavailableMessage,
			f.handlers.stepCompletionOwnerMessage(t.Context(), task, "session", launch))
	})
}

func TestStepCompleteUnattachedPeerKeepsOwnerMessage(t *testing.T) {
	f := newSelfStartedFixture(t)
	setWorkflowEndpointReason(t, f, "unsupported")
	require.NoError(t, f.repo.CreateTaskSession(t.Context(), &models.TaskSession{
		ID: "peer", TaskID: "task", State: models.TaskSessionStateRunning,
	}))
	createStepCompleteRecoveryTurn(t, f.repo, "peer-turn", "task", "peer")
	_, _, err := f.repo.PatchTurnMetadata(t.Context(), "peer", "peer-turn", map[string]interface{}{
		models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart: uint64(1),
	})
	require.NoError(t, err)
	require.Equal(t, stepCompletionOwnerRequiredMessage, f.signal(t, "peer", "peer-turn")["message"])
	f.requireUntouched(t)
}
