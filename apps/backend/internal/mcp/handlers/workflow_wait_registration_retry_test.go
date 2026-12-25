package handlers

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type mcpBlockingProcessObserver struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
}

func (o *mcpBlockingProcessObserver) ListWorkflowProcesses(context.Context, string) ([]models.WorkflowProcessObservation, error) {
	return nil, nil
}

func (o *mcpBlockingProcessObserver) GetWorkflowProcess(context.Context, string, string) (models.WorkflowProcessObservation, error) {
	o.mu.Lock()
	o.calls++
	call := o.calls
	o.mu.Unlock()
	if call == 2 {
		close(o.entered)
		<-o.release
		return runningMCPProcessObservation(), nil
	}
	if call >= 3 {
		return exitedMCPProcessObservation(), nil
	}
	return runningMCPProcessObservation(), nil
}

func runningMCPProcessObservation() models.WorkflowProcessObservation {
	return models.WorkflowProcessObservation{
		ProcessID: "proc-1", SessionID: "session-wait-process", InstanceID: "instance-a",
		Kind: "custom", ScriptName: "harmless-test", Status: "running", Cursor: "running",
		LogRef: "process:proc-1",
	}
}

func exitedMCPProcessObservation() models.WorkflowProcessObservation {
	observation := runningMCPProcessObservation()
	exitCode := 0
	observation.Status = "exited"
	observation.ExitCode = &exitCode
	observation.Cursor = models.WorkflowProcessCursor(observation.Status, &exitCode)
	observation.ResultRef = models.WorkflowProcessResultRef(observation)
	return observation
}

func TestWorkflowWaitProcessRegistrationRetriesPendingTerminalHint(t *testing.T) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	storeCtx := context.Background()
	ctx := sendOperationTestContext("task-wait-process-retry", "session-wait-process")
	seedStepCompleteTarget(t, repo, "task-wait-process-retry", "session-wait-process", "step-wait", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn-wait-process-retry", "task-wait-process-retry", "session-wait-process")
	task, err := repo.GetTask(storeCtx, "task-wait-process-retry")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(storeCtx, "session-wait-process")
	require.NoError(t, err)
	now := time.Now().UTC()
	source, err := repo.UpsertWorkflowWaitSource(storeCtx, &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: workflowWaitKindProcess,
		CandidateRef: "proc-1", SourceGeneration: "instance-a", Label: "Managed process harmless-test",
		Cursor: "running", ExpiresAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)

	observer := &mcpBlockingProcessObserver{entered: make(chan struct{}), release: make(chan struct{})}
	releaseObserver := closeChannelOnce(observer.release)
	t.Cleanup(releaseObserver)
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	h.SetWorkflowProcessObserver(observer)
	register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-process-retry", "session_id": "session-wait-process",
		"workflow_invocation_id": "turn-wait-process-retry",
		"operation":              "register", "operation_id": uuid.NewString(), "kind": "process",
		"source_ref": source.SourceRef, "cursor": source.Cursor,
		"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	})
	responses := make(chan *ws.Message, 1)
	errs := make(chan error, 1)
	go func() {
		response, handleErr := h.handleWorkflowWait(ctx, register)
		responses <- response
		errs <- handleErr
	}()
	<-observer.entered

	waitID := workflowWaitIDForSession(t, repo, session.ID)
	marked, err := repo.MarkWorkflowWaitEventPending(storeCtx, waitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, marked)
	releaseObserver()
	response := <-responses
	require.NoError(t, <-errs)
	require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, "already_settled", payload["status"])
	require.Equal(t, "exited (exit code 0)", payload["result"])

	stored, err := repo.GetWorkflowWait(storeCtx, task.ID, waitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateReady, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.Zero(t, stored.RestartEvaluations)
	require.False(t, stored.LastEventAt.IsZero())
}

type mcpBlockingVerificationGateReader struct {
	repo    *sqliterepo.Repository
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
}

func (r *mcpBlockingVerificationGateReader) GetTaskCompletionGate(
	ctx context.Context,
	taskID string,
) (*models.TaskCompletionGateSnapshot, error) {
	r.mu.Lock()
	r.calls++
	call := r.calls
	r.mu.Unlock()
	snapshot, err := r.repo.GetTaskCompletionGate(ctx, taskID)
	if call == 2 {
		close(r.entered)
		<-r.release
	}
	return snapshot, err
}

func TestWorkflowWaitVerificationRegistrationRetriesPendingTerminalHint(t *testing.T) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	storeCtx := context.Background()
	ctx := sendOperationTestContext("task-wait-verify-retry", "session-wait-verify-retry")
	seedStepCompleteTarget(t, repo, "task-wait-verify-retry", "session-wait-verify-retry", "step-wait", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn-wait-verify-retry", "task-wait-verify-retry", "session-wait-verify-retry")
	snapshot, err := repo.SetTaskCompletionCriteria(storeCtx, models.TaskCompletionCriteriaChange{
		TaskID: "task-wait-verify-retry", WorkspaceID: "ws-step-complete", ExpectedRevision: 0,
		ActorKind: "system", ActorID: "system",
		Criteria: []models.TaskCompletionCriterion{{
			ID:              "criterion-artifact",
			Description:     "Signed artifact verified",
			EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1"},
		}},
	})
	require.NoError(t, err)
	task, err := repo.GetTask(storeCtx, "task-wait-verify-retry")
	require.NoError(t, err)
	session, err := repo.GetTaskSession(storeCtx, "session-wait-verify-retry")
	require.NoError(t, err)
	criterion := snapshot.Criteria[0]
	now := time.Now().UTC()
	source, err := repo.UpsertWorkflowWaitSource(storeCtx, &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: models.WorkflowWaitKindVerification,
		CandidateRef:     criterion.ID,
		SourceGeneration: models.WorkflowVerificationSourceGeneration(task.ID, criterion),
		Label:            models.WorkflowVerificationSourceLabel(criterion),
		Cursor:           models.WorkflowVerificationWaitCursor(snapshot.Revision, criterion),
		ExpiresAt:        now.Add(time.Hour),
	}, now)
	require.NoError(t, err)

	reader := &mcpBlockingVerificationGateReader{
		repo: repo, entered: make(chan struct{}), release: make(chan struct{}),
	}
	releaseReader := closeChannelOnce(reader.release)
	t.Cleanup(releaseReader)
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	h.SetWorkflowCompletionGateReader(reader)
	register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
		"task_id": "task-wait-verify-retry", "session_id": "session-wait-verify-retry",
		"workflow_invocation_id": "turn-wait-verify-retry",
		"operation":              "register", "operation_id": uuid.NewString(), "kind": "verification",
		"source_ref": source.SourceRef, "cursor": source.Cursor,
		"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
	})
	responses := make(chan *ws.Message, 1)
	errs := make(chan error, 1)
	go func() {
		response, handleErr := h.handleWorkflowWait(ctx, register)
		responses <- response
		errs <- handleErr
	}()
	<-reader.entered

	waitID := workflowWaitIDForSession(t, repo, session.ID)
	marked, err := repo.MarkWorkflowWaitEventPending(storeCtx, waitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, marked)
	_, err = repo.VerifyTaskCompletionCriterion(storeCtx, models.TaskCompletionEvidenceChange{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, ExpectedRevision: snapshot.Revision,
		CriterionID: criterion.ID, ActorKind: "plugin", ActorID: "trusted-verifier",
		Evidence: models.TaskCompletionEvidence{
			Subject: models.TaskCompletionEvidenceSubject{
				Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1", Revision: "artifact-rev-1",
			},
			Summary: "trusted verification passed", Reference: "artifact://verified/1",
		},
	})
	require.NoError(t, err)
	releaseReader()
	response := <-responses
	require.NoError(t, <-errs)
	require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, "already_settled", payload["status"])
	require.Equal(t, "verified", payload["result"])

	stored, err := repo.GetWorkflowWait(storeCtx, task.ID, waitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateReady, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(criterion.ID), stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.Zero(t, stored.RestartEvaluations)
	require.False(t, stored.LastEventAt.IsZero())
}

func closeChannelOnce(channel chan struct{}) func() {
	var once sync.Once
	return func() {
		once.Do(func() { close(channel) })
	}
}

func workflowWaitIDForSession(t *testing.T, repo *sqliterepo.Repository, sessionID string) string {
	t.Helper()
	var waitID string
	err := repo.DB().QueryRowContext(context.Background(),
		`SELECT wait_id FROM workflow_waits WHERE session_id = ? ORDER BY created_at DESC LIMIT 1`, sessionID).Scan(&waitID)
	require.NoError(t, err)
	return waitID
}

type mcpStaticProcessObserver struct {
	observation models.WorkflowProcessObservation
}

func (o *mcpStaticProcessObserver) ListWorkflowProcesses(context.Context, string) ([]models.WorkflowProcessObservation, error) {
	return []models.WorkflowProcessObservation{o.observation}, nil
}

func (o *mcpStaticProcessObserver) GetWorkflowProcess(context.Context, string, string) (models.WorkflowProcessObservation, error) {
	return o.observation, nil
}

func TestWorkflowWaitPendingRetriesSettleExhaustedBudget(t *testing.T) {
	t.Run("process", func(t *testing.T) {
		svc, repo, _ := newTestTaskServiceWithEventBus(t)
		storeCtx := context.Background()
		ctx := sendOperationTestContext("task-wait-process-exhausted", "session-wait-process-exhausted")
		seedStepCompleteTarget(t, repo, "task-wait-process-exhausted", "session-wait-process-exhausted", "step-wait", models.TaskSessionStateRunning)
		createStepCompleteRecoveryTurn(t, repo, "turn-wait-process-exhausted", "task-wait-process-exhausted", "session-wait-process-exhausted")
		task, err := repo.GetTask(storeCtx, "task-wait-process-exhausted")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(storeCtx, "session-wait-process-exhausted")
		require.NoError(t, err)
		now := time.Now().UTC()
		source, err := repo.UpsertWorkflowWaitSource(storeCtx, &models.WorkflowWaitSource{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
			SessionIncarnationID: session.QueueIncarnationID, Kind: workflowWaitKindProcess,
			CandidateRef: "proc-1", SourceGeneration: "instance-a", Label: "Managed process harmless-test",
			Cursor: "running", ExpiresAt: now.Add(time.Hour),
		}, now)
		require.NoError(t, err)
		observation := runningMCPProcessObservation()
		observation.SessionID = session.ID
		observer := &mcpStaticProcessObserver{observation: observation}
		h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
		h.SetWorkflowProcessObserver(observer)
		register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
			"task_id": task.ID, "session_id": session.ID,
			"workflow_invocation_id": "turn-wait-process-exhausted",
			"operation":              "register", "operation_id": uuid.NewString(), "kind": "process",
			"source_ref": source.SourceRef, "cursor": source.Cursor,
			"deadline": now.Add(2 * time.Minute).Format(time.RFC3339Nano),
		})
		response, err := h.handleWorkflowWait(ctx, register)
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
		waitID := workflowWaitIDForSession(t, repo, session.ID)
		_, err = repo.DB().ExecContext(storeCtx,
			`UPDATE workflow_waits SET evaluations = 3, next_attempt_at = ? WHERE wait_id = ?`,
			now.Add(-time.Second), waitID)
		require.NoError(t, err)
		settled := h.retryPendingRegisteredProcessWait(ctx, task.ID, session.ID, waitID, repo)
		require.NotNil(t, settled)
		stored, err := repo.GetWorkflowWait(storeCtx, task.ID, waitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateReady, stored.State)
		require.Equal(t, "process:observation_budget_exhausted", stored.ResultRef)
	})

	t.Run("verification", func(t *testing.T) {
		svc, repo, _ := newTestTaskServiceWithEventBus(t)
		storeCtx := context.Background()
		ctx := sendOperationTestContext("task-wait-verify-exhausted", "session-wait-verify-exhausted")
		seedStepCompleteTarget(t, repo, "task-wait-verify-exhausted", "session-wait-verify-exhausted", "step-wait", models.TaskSessionStateRunning)
		createStepCompleteRecoveryTurn(t, repo, "turn-wait-verify-exhausted", "task-wait-verify-exhausted", "session-wait-verify-exhausted")
		snapshot, err := repo.SetTaskCompletionCriteria(storeCtx, models.TaskCompletionCriteriaChange{
			TaskID: "task-wait-verify-exhausted", WorkspaceID: "ws-step-complete", ExpectedRevision: 0,
			ActorKind: "system", ActorID: "system",
			Criteria: []models.TaskCompletionCriterion{{
				ID:              "criterion-exhausted",
				Description:     "Signed artifact verified",
				EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1"},
			}},
		})
		require.NoError(t, err)
		task, err := repo.GetTask(storeCtx, "task-wait-verify-exhausted")
		require.NoError(t, err)
		session, err := repo.GetTaskSession(storeCtx, "session-wait-verify-exhausted")
		require.NoError(t, err)
		criterion := snapshot.Criteria[0]
		now := time.Now().UTC()
		source, err := repo.UpsertWorkflowWaitSource(storeCtx, &models.WorkflowWaitSource{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
			SessionIncarnationID: session.QueueIncarnationID, Kind: models.WorkflowWaitKindVerification,
			CandidateRef:     criterion.ID,
			SourceGeneration: models.WorkflowVerificationSourceGeneration(task.ID, criterion),
			Label:            models.WorkflowVerificationSourceLabel(criterion),
			Cursor:           models.WorkflowVerificationWaitCursor(snapshot.Revision, criterion),
			ExpiresAt:        now.Add(time.Hour),
		}, now)
		require.NoError(t, err)
		h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
		h.SetWorkflowCompletionGateReader(repo)
		register := makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]interface{}{
			"task_id": task.ID, "session_id": session.ID,
			"workflow_invocation_id": "turn-wait-verify-exhausted",
			"operation":              "register", "operation_id": uuid.NewString(), "kind": "verification",
			"source_ref": source.SourceRef, "cursor": source.Cursor,
			"deadline": now.Add(2 * time.Minute).Format(time.RFC3339Nano),
		})
		response, err := h.handleWorkflowWait(ctx, register)
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, response.Type, "response: %s", response.Payload)
		waitID := workflowWaitIDForSession(t, repo, session.ID)
		_, err = repo.DB().ExecContext(storeCtx,
			`UPDATE workflow_waits SET evaluations = 3, next_attempt_at = ? WHERE wait_id = ?`,
			now.Add(-time.Second), waitID)
		require.NoError(t, err)
		settled := h.retryPendingRegisteredVerificationWait(ctx, task.ID, waitID, repo)
		require.NotNil(t, settled)
		stored, err := repo.GetWorkflowWait(storeCtx, task.ID, waitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateReady, stored.State)
		require.Equal(t, "verification:observation_budget_exhausted", stored.ResultRef)
	})
}
