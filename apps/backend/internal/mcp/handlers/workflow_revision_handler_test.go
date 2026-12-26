package handlers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func seedWorkflowReviewCandidateForHandler(t *testing.T, repo *sqliterepo.Repository, target *models.Task, sessionID string) *models.WorkflowReviewCandidate {
	t.Helper()
	candidate, inserted, err := repo.CreateWorkflowReviewCandidate(context.Background(), &models.WorkflowReviewCandidate{
		TaskID: target.ID, WorkspaceID: target.WorkspaceID, WorkflowID: target.WorkflowID,
		SourceStepID: "step-implement", DestinationStepID: "step-review",
		SourceSessionID: sessionID, ReviewerSessionID: "sender-sess-1",
		LineageID: "lineage-handler", SourceSignalID: "signal-handler",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-handler",
	})
	require.NoError(t, err)
	require.True(t, inserted)
	return candidate
}

func TestWorkflowRevisionHandlerMessages(t *testing.T) {
	t.Run("revision-1/structured_message_records_finding_and_operation_digest", func(t *testing.T) {
		svc, repo := newTestTaskService(t)
		sender, target, session := seedTaskWithSession(t, svc, repo, models.TaskSessionStateWaitingForInput)
		candidate := seedWorkflowReviewCandidateForHandler(t, repo, target, session.ID)
		h, orch := newMessageTaskHandler(t, svc, repo)
		h.SetSendOperationStore(repo)
		ctx := sendOperationTestContext(sender.ID, "sender-sess-1")
		payload := senderPayload(target.ID, "found an issue", sender.ID)
		payload["operation_id"] = "rev-handler-op"
		payload["workflow_message"] = map[string]interface{}{
			"version": 1, "kind": "correction", "request_id": candidate.RequestID,
			"candidate_ref": candidate.CandidateRef,
		}
		resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, resp.Type)
		require.Len(t, orch.promptCalls, 1)
		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(resp.Payload, &body))
		review, ok := body["workflow_message"].(map[string]interface{})
		require.True(t, ok)
		require.NotEmpty(t, review["finding_id"])
		require.Equal(t, false, review["advances_step"])
		require.Equal(t, "changes_requested", review["review_state"])

		stored, err := repo.GetSendOperation(context.Background(), sender.ID, "sender-sess-1", "rev-handler-op")
		require.NoError(t, err)
		require.NotEmpty(t, stored.RequestedWorkflowMessage)

		// Identical replay returns the receipt without recording another finding.
		replay, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, replay.Type)
		require.Len(t, orch.promptCalls, 1)

		// Same operation id with different workflow metadata conflicts.
		payload["workflow_message"] = map[string]interface{}{
			"version": 1, "kind": "evidence", "request_id": candidate.RequestID,
			"candidate_ref": candidate.CandidateRef, "evidence_version": 2,
		}
		conflict, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
		require.NoError(t, err)
		assertWSError(t, conflict, sendOperationErrorConflict)
		require.Len(t, orch.promptCalls, 1)
		open, err := repo.ListOpenWorkflowReviewFindings(context.Background(), target.ID, candidate.LineageID)
		require.NoError(t, err)
		require.Len(t, open, 1)
	})

	t.Run("revision-1/forged_actor_and_stale_request_are_rejected_before_enqueue", func(t *testing.T) {
		svc, repo := newTestTaskService(t)
		sender, target, session := seedTaskWithSession(t, svc, repo, models.TaskSessionStateWaitingForInput)
		candidate := seedWorkflowReviewCandidateForHandler(t, repo, target, session.ID)
		h, orch := newMessageTaskHandler(t, svc, repo)
		h.SetSendOperationStore(repo)
		ctx := sendOperationTestContext(sender.ID, "sender-sess-1")

		// Wrong request id is stale metadata and must not enqueue.
		payload := senderPayload(target.ID, "stale verdict", sender.ID)
		payload["workflow_message"] = map[string]interface{}{
			"version": 1, "kind": "verdict", "request_id": "revreq_stale",
			"candidate_ref": candidate.CandidateRef, "disposition": "pass",
		}
		resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
		require.NoError(t, err)
		assertWSError(t, resp, ws.ErrorCodeConflict)
		require.Empty(t, orch.promptCalls)

		// A non-reviewer actor cannot issue a verdict.
		other, inserted, createErr := repo.CreateWorkflowReviewCandidate(context.Background(), &models.WorkflowReviewCandidate{
			TaskID: target.ID, WorkspaceID: target.WorkspaceID, WorkflowID: target.WorkflowID,
			SourceStepID: "step-implement", DestinationStepID: "step-review",
			SourceSessionID: session.ID, ReviewerSessionID: "actual-reviewer",
			LineageID: "lineage-forged", SourceSignalID: "signal-forged",
			ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-forged",
		})
		require.NoError(t, createErr)
		require.True(t, inserted)
		payload = senderPayload(target.ID, "forged verdict", sender.ID)
		payload["workflow_message"] = map[string]interface{}{
			"version": 1, "kind": "verdict", "request_id": other.RequestID,
			"candidate_ref": other.CandidateRef, "disposition": "pass",
		}
		resp, err = h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
		require.NoError(t, err)
		assertWSError(t, resp, ws.ErrorCodeForbidden)
		require.Empty(t, orch.promptCalls)
	})
}

func TestWorkflowCompletionReviewAcknowledgment(t *testing.T) {
	svc, repo := newTestTaskService(t)
	_, target, session := seedTaskWithSession(t, svc, repo, models.TaskSessionStateWaitingForInput)
	ctx := context.Background()
	target.WorkflowStepID = "step-review"
	require.NoError(t, repo.UpdateTask(ctx, target))
	candidate := seedWorkflowReviewCandidateForHandler(t, repo, target, session.ID)
	finding, err := repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"sender-sess-1", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindCorrection,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.NoError(t, err)

	created := time.Now().UTC().Add(time.Millisecond).Truncate(time.Microsecond)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-review-msg", TaskID: target.ID, TaskSessionID: session.ID,
		StartedAt: created, CreatedAt: created, UpdatedAt: created,
	}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "legacy-correction-msg", TaskID: target.ID, TaskSessionID: session.ID, TurnID: "turn-review-msg",
		AuthorType: models.MessageAuthorUser, Content: "legacy correction",
		Metadata:  map[string]interface{}{"sender_task_id": "sender-task", "sender_session_id": "sender-sess-1"},
		CreatedAt: created, UpdatedAt: created,
	}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "typed-correction-msg", TaskID: target.ID, TaskSessionID: session.ID, TurnID: "turn-review-msg",
		AuthorType: models.MessageAuthorUser, Content: "typed correction",
		Metadata: map[string]interface{}{
			"sender_task_id": "sender-task",
			"workflow_message": map[string]interface{}{
				"version": 1, "kind": "correction", "request_id": candidate.RequestID,
				"candidate_ref": candidate.CandidateRef,
			},
		},
		CreatedAt: created.Add(time.Millisecond), UpdatedAt: created.Add(time.Millisecond),
	}))
	h, _ := newMessageTaskHandler(t, svc, repo)
	msg := makeWSMessage(t, ws.ActionMCPStepComplete, map[string]interface{}{})
	reloaded, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	task, err := repo.GetTask(ctx, target.ID)
	require.NoError(t, err)

	blocked, err := h.enforceWorkflowCompletionReview(ctx, msg, task, reloaded, nil)
	require.NoError(t, err)
	require.NotNil(t, blocked)
	var blockedPayload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(blocked.Payload, &blockedPayload))
	require.Equal(t, ws.ErrorCodeConflict, blockedPayload.Code)
	require.Equal(t, "review_disposition_required", blockedPayload.Details["reason"])

	// Approve with explicit finding resolution, then legacy acknowledgment is required.
	_, err = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"sender-sess-1", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindVerdict,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			Disposition: models.WorkflowReviewDispositionPass, RelatedFindingIDs: []string{finding.FindingID},
		})
	require.NoError(t, err)
	task, err = repo.GetTask(ctx, target.ID)
	require.NoError(t, err)
	blocked, err = h.enforceWorkflowCompletionReview(ctx, msg, task, reloaded, nil)
	require.NoError(t, err)
	require.NotNil(t, blocked)
	blockedPayload = ws.ErrorPayload{}
	require.NoError(t, json.Unmarshal(blocked.Payload, &blockedPayload))
	require.Equal(t, "acknowledgment_required", blockedPayload.Details["reason"])
	require.Equal(t, []interface{}{"legacy-correction-msg"}, blockedPayload.Details["pending_message_ids"])

	allowed, err := h.enforceWorkflowCompletionReview(ctx, msg, task, reloaded, []string{"legacy-correction-msg"})
	require.NoError(t, err)
	require.Nil(t, allowed)
	reloaded, err = repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	acked := workflowAcknowledgedMessageIDs(reloaded.Metadata)
	require.True(t, acked["legacy-correction-msg"])
	open, err := repo.ListOpenWorkflowReviewFindings(ctx, target.ID, candidate.LineageID)
	require.NoError(t, err)
	require.Empty(t, open, "the explicit typed verdict resolved the finding, not the legacy acknowledgment")
}

func TestWorkflowRevision(t *testing.T) {
	t.Run("revision-1/public_step_complete_offers_review_once_and_discovery_exposes_reference", func(t *testing.T) {
		repoCtx := context.Background()
		ctx := sendOperationTestContext("task-public-review", "session-public")
		svc, repo := newTestTaskService(t)
		seedStepCompleteTarget(t, repo, "task-public-review", "session-public", "step-review", models.TaskSessionStateRunning)
		createStepCompleteRecoveryTurn(t, repo, "turn-public-review", "task-public-review", "session-public")
		eventBus := &mcpRecordingEventBus{}
		h := newStepCompleteHandler(t, svc, repo, eventBus)

		first := makeWSMessage(t, ws.ActionMCPStepComplete, map[string]interface{}{
			"task_id": "task-public-review", "session_id": "session-public",
			"workflow_invocation_id": "turn-public-review", "summary": "ready for review",
		})
		resp, err := h.handleStepComplete(ctx, first)
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, resp.Type, "response: %s", resp.Payload)
		session, err := repo.GetTaskSession(repoCtx, "session-public")
		require.NoError(t, err)
		signal, has := models.LoadPendingStepSignal(session.Metadata)
		require.True(t, has)
		require.False(t, signal.ReviewRequest, "default offer is false")

		// A same-turn retry with review_request=true cannot change the first payload.
		second := makeWSMessage(t, ws.ActionMCPStepComplete, map[string]interface{}{
			"task_id": "task-public-review", "session_id": "session-public",
			"workflow_invocation_id": "turn-public-review", "summary": "later payload",
			"review_request": true,
		})
		retry, err := h.handleStepComplete(ctx, second)
		require.NoError(t, err)
		require.NotEqual(t, ws.MessageTypeError, retry.Type)
		session, err = repo.GetTaskSession(repoCtx, "session-public")
		require.NoError(t, err)
		signal, has = models.LoadPendingStepSignal(session.Metadata)
		require.True(t, has)
		require.False(t, signal.ReviewRequest, "same-turn first payload wins")
		require.Equal(t, "ready for review", signal.Summary)

		candidate, inserted, err := repo.CreateWorkflowReviewCandidate(repoCtx, &models.WorkflowReviewCandidate{
			TaskID: "task-public-review", WorkspaceID: "ws-step-complete", WorkflowID: "",
			SourceStepID: "step-review", DestinationStepID: "step-done",
			SourceSessionID: "session-public", ReviewerSessionID: "session-reviewer",
			LineageID: "lineage-public", SourceSignalID: signal.SignalID,
			ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-public",
		})
		require.NoError(t, err)
		require.True(t, inserted)
		discover := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
			"task_id": "task-public-review", "session_id": "session-public",
			"workflow_invocation_id": "turn-public-review", "operation": "discover",
		})
		discovered, err := h.handleWorkflowWait(ctx, discover)
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, discovered.Type, "response: %s", discovered.Payload)
		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(discovered.Payload, &body))
		var found map[string]interface{}
		for _, raw := range body["sources"].([]interface{}) {
			source := raw.(map[string]interface{})
			if source["kind"] == "reviewer_reply" {
				found = source
			}
		}
		require.NotNil(t, found, "reviewer_reply source must be discoverable")
		require.Equal(t, candidate.CandidateRef, found["candidate_ref"])
		require.Equal(t, candidate.RequestID, found["request_id"])
	})
}
