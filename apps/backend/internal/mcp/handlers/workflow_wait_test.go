package handlers

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestWorkflowWaitDiscoveryPayloadKeepsSourceReferencesScoped(t *testing.T) {
	deadline := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	payload := workflowWaitDiscoveryPayload([]*models.WorkflowWaitSource{{
		SourceRef: "waitsrc_opaque", CandidateRef: "private-candidate", SourceGeneration: "private-head",
		Kind: "ci", Label: "CI for pull request #42", Cursor: "head-cursor", ExpiresAt: deadline,
	}}, []*models.WorkflowWait{{
		WaitID: "wait_opaque", Kind: "ci", State: models.WorkflowWaitStateWaiting, Deadline: deadline,
	}})
	require.Equal(t, "discovered", payload["status"])
	sources, ok := payload["sources"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, sources, 1)
	require.Equal(t, "waitsrc_opaque", sources[0]["source_ref"])
	require.Equal(t, "CI for pull request #42", sources[0]["label"])
	require.NotContains(t, sources[0], "candidate_ref")
	require.NotContains(t, sources[0], "source_generation")
	waits, ok := payload["active_waits"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, waits, 1)
	require.Equal(t, "wait_opaque", waits[0]["wait_id"])
}

// @covers AC-TASKS-STEP-AUTHORITY-006.2
func TestWorkflowWaitCIRegistration(t *testing.T) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	ctx := sendOperationTestContext("task-ci", "session-ci")
	seedStepCompleteTarget(t, repo, "task-ci", "session-ci", "step-ci", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn-ci", "task-ci", "session-ci")
	task, err := repo.GetTask(ctx, "task-ci")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(ctx, "session-ci")
	require.NoError(t, err)
	now := time.Now().UTC()
	pr := TaskPRInfo{CandidateID: "candidate", Number: 42, State: "open", HeadSHA: "head", WorkflowWaitCI: models.WorkflowWaitCIObservation{Cursor: "ci2:failed", State: "failure"}}
	source, err := repo.UpsertWorkflowWaitSource(ctx, workflowWaitSourceForPR(task, session, pr, now), now)
	require.NoError(t, err)
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	lister := &fakeTaskPRLister{byTask: map[string][]TaskPRInfo{task.ID: {pr}}}
	h.SetTaskPRLister(lister)
	msg := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]any{
		"task_id": task.ID, "session_id": session.ID, "workflow_invocation_id": "turn-ci", "operation": "register",
		"operation_id": uuid.NewString(), "kind": "ci", "source_ref": source.SourceRef, "cursor": source.Cursor, "deadline": now.Add(time.Hour).Format(time.RFC3339Nano),
	})
	response, err := h.handleWorkflowWait(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))
	waitID := workflowWaitIDForSession(t, repo, session.ID)
	wait, err := repo.GetWorkflowWait(ctx, task.ID, waitID)
	require.NoError(t, err)
	require.Empty(t, wait.ResultRef)
	lister.byTask[task.ID][0].WorkflowWaitCI = models.WorkflowWaitCIObservation{Cursor: "ci2:pending", State: "pending"}
	h.reconcileClaimedCIWorkflowWait(ctx, task.ID, wait, wait, repo)
	pending, err := repo.GetWorkflowWait(ctx, task.ID, waitID)
	require.NoError(t, err)
	require.Empty(t, pending.ResultRef)
	require.Equal(t, "ci2:pending", pending.SourceCursor)
	require.Equal(t, wait.Deadline, pending.Deadline)
	require.Equal(t, wait.Evaluations, pending.Evaluations)
	lister.byTask[task.ID][0] = pr
	settled := h.reconcileClaimedCIWorkflowWait(ctx, task.ID, pending, pending, repo)
	require.Equal(t, "ci:updated:failure", settled.ResultRef)
}
