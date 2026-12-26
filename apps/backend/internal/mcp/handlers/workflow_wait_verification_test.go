package handlers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestWorkflowWaitTrustedVerificationSource(t *testing.T) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	storeCtx := context.Background()
	ctx := sendOperationTestContext("task-wait-verification", "session-wait-verification")
	seedStepCompleteTarget(t, repo, "task-wait-verification", "session-wait-verification", "step-wait", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn-wait-verification", "task-wait-verification", "session-wait-verification")
	snapshot, err := repo.SetTaskCompletionCriteria(storeCtx, models.TaskCompletionCriteriaChange{
		TaskID: "task-wait-verification", WorkspaceID: "ws-step-complete", ExpectedRevision: 0,
		ActorKind: "system", ActorID: "system",
		Criteria: []models.TaskCompletionCriterion{{
			ID:              "criterion-artifact",
			Description:     "Signed artifact verified",
			EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1"},
		}},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), snapshot.Revision)

	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	h.SetWorkflowCompletionGateReader(repo)
	discover := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verification", "session_id": "session-wait-verification",
		"workflow_invocation_id": "turn-wait-verification",
		"operation":              "discover", "kind": "verification",
	})
	response, err := h.handleWorkflowWait(ctx, discover)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
	var discovered map[string]interface{}
	require.NoError(t, json.Unmarshal(response.Payload, &discovered))
	require.Equal(t, "discovered", discovered["status"])
	sources, ok := discovered["sources"].([]interface{})
	require.True(t, ok, "discovery response: %s", response.Payload)
	require.Len(t, sources, 1)
	source, ok := sources[0].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "verification", source["kind"])
	require.Contains(t, source["label"], "Signed artifact verified")
	require.NotEmpty(t, source["source_ref"])
	require.NotEmpty(t, source["cursor"])
	require.NotContains(t, source, "criterion_id")
	require.NotContains(t, source, "candidate_ref")
	require.NotContains(t, source, "source_generation")

	register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verification", "session_id": "session-wait-verification",
		"workflow_invocation_id": "turn-wait-verification",
		"operation":              "register", "operation_id": uuid.NewString(), "kind": "verification",
		"source_ref": source["source_ref"], "cursor": source["cursor"],
		"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	})
	registered, err := h.handleWorkflowWait(ctx, register)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, registered.Type, "response: %s", registered.Payload)
	var registeredPayload map[string]interface{}
	require.NoError(t, json.Unmarshal(registered.Payload, &registeredPayload))
	require.Equal(t, "registered", registeredPayload["status"])
	require.NotEmpty(t, registeredPayload["wait_id"])

	// The same source refuses registration when no trusted verification observer
	// is wired on the runtime, returning an explicit fallback instead of a
	// generic source failure.
	unsupported := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	unsupportedDiscover := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verification", "session_id": "session-wait-verification",
		"workflow_invocation_id": "turn-wait-verification",
		"operation":              "discover", "kind": "verification",
	})
	fallback, err := unsupported.handleWorkflowWait(ctx, unsupportedDiscover)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, fallback.Type, "response: %s", fallback.Payload)
	var fallbackPayload map[string]interface{}
	require.NoError(t, json.Unmarshal(fallback.Payload, &fallbackPayload))
	require.Equal(t, "unsupported", fallbackPayload["status"])
	require.Contains(t, fallbackPayload["reason"], "trusted verification observation is unavailable")
	require.NotEmpty(t, fallbackPayload["next_action"])

	unsupportedRegister := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verification", "session_id": "session-wait-verification",
		"workflow_invocation_id": "turn-wait-verification",
		"operation":              "register", "operation_id": uuid.NewString(), "kind": "verification",
		"source_ref": source["source_ref"], "cursor": source["cursor"],
		"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	})
	refused, err := unsupported.handleWorkflowWait(ctx, unsupportedRegister)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, refused.Type, "response: %s", refused.Payload)
	require.Contains(t, string(refused.Payload), `"status":"unsupported"`)
	require.True(t, workflowWaitDiscoveryKindSupported("verification"))
}

func TestWorkflowWaitTrustedVerificationRegistrationAfterVerificationSettles(t *testing.T) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	storeCtx := context.Background()
	ctx := sendOperationTestContext("task-wait-verified", "session-wait-verified")
	seedStepCompleteTarget(t, repo, "task-wait-verified", "session-wait-verified", "step-wait", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn-wait-verified", "task-wait-verified", "session-wait-verified")
	snapshot, err := repo.SetTaskCompletionCriteria(storeCtx, models.TaskCompletionCriteriaChange{
		TaskID: "task-wait-verified", WorkspaceID: "ws-step-complete", ExpectedRevision: 0,
		ActorKind: "system", ActorID: "system",
		Criteria: []models.TaskCompletionCriterion{{
			ID:              "criterion-already-verified",
			Description:     "Signed artifact already verified",
			EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-verified"},
		}},
	})
	require.NoError(t, err)
	_, err = repo.VerifyTaskCompletionCriterion(storeCtx, models.TaskCompletionEvidenceChange{
		TaskID: "task-wait-verified", WorkspaceID: "ws-step-complete", ExpectedRevision: snapshot.Revision,
		CriterionID: "criterion-already-verified", ActorKind: "plugin", ActorID: "trusted-verifier",
		Evidence: models.TaskCompletionEvidence{
			Subject: models.TaskCompletionEvidenceSubject{
				Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-verified", Revision: "artifact-rev-1",
			},
			Summary: "trusted verification passed", Reference: "artifact://verified/1",
		},
	})
	require.NoError(t, err)

	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	h.SetWorkflowCompletionGateReader(repo)
	discover := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verified", "session_id": "session-wait-verified",
		"workflow_invocation_id": "turn-wait-verified",
		"operation":              "discover", "kind": "verification",
	})
	response, err := h.handleWorkflowWait(ctx, discover)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
	var discovered map[string]interface{}
	require.NoError(t, json.Unmarshal(response.Payload, &discovered))
	sources, ok := discovered["sources"].([]interface{})
	require.True(t, ok)
	require.Len(t, sources, 1)
	source := sources[0].(map[string]interface{})

	register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verified", "session_id": "session-wait-verified",
		"workflow_invocation_id": "turn-wait-verified",
		"operation":              "register", "operation_id": uuid.NewString(), "kind": "verification",
		"source_ref": source["source_ref"], "cursor": source["cursor"],
		"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	})
	registered, err := h.handleWorkflowWait(ctx, register)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, registered.Type, "response: %s", registered.Payload)
	var registeredPayload map[string]interface{}
	require.NoError(t, json.Unmarshal(registered.Payload, &registeredPayload))
	require.Equal(t, "already_settled", registeredPayload["status"])
	require.Equal(t, "verified", registeredPayload["result"])
	require.NotEmpty(t, registeredPayload["wait_id"])
}
