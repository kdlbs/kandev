package orchestrator

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const spriteProviderRunning = "running"

func (s *Service) focusTaskSession(
	ctx context.Context,
	taskID, sessionID string,
) (*executor.TaskExecution, *models.TaskSession, bool, error) {
	var result focusTaskSessionResult
	err := s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
		var err error
		result, err = s.focusTaskSessionAdmitted(admittedCtx, taskID, sessionID)
		return err
	})
	if err != nil {
		return nil, result.session, false, err
	}
	if result.spriteExecutionID != "" {
		execution, err := s.ResumeTaskSessionWithOptions(ctx, taskID, sessionID, executor.ResumeOptions{
			Origin: string(launchOriginAutomatic), RequireIdleSuspensionProvenance: true,
			FocusedSpriteExecutionID: result.spriteExecutionID,
		})
		if errors.Is(err, ErrIdleSuspensionProvenanceRequired) {
			return nil, result.session, false, nil
		}
		return execution, result.session, execution != nil, err
	}
	if result.resumeSuspended {
		// Resume takes the route and lifecycle locks, which come before queue
		// admission; it rechecks suspension provenance under those locks.
		result, err = s.resumeFocusedIdleSuspension(ctx, taskID, sessionID, result.session)
		if err != nil {
			return nil, result.session, false, err
		}
	}
	return result.execution, result.session, result.resumed, nil
}

type focusTaskSessionResult struct {
	execution         *executor.TaskExecution
	session           *models.TaskSession
	resumed           bool
	resumeSuspended   bool
	spriteExecutionID string
}

func (s *Service) focusTaskSessionAdmitted(
	ctx context.Context,
	taskID, sessionID string,
) (focusTaskSessionResult, error) {
	current, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return focusTaskSessionResult{}, err
	}
	result := focusTaskSessionResult{session: current}
	if !eligibleFocusedSession(current, taskID) {
		return result, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || task.ArchivedAt != nil {
		return result, nil
	}
	if allowed, _ := s.autoResumeEligibility(ctx, task, current); !allowed {
		return result, nil
	}
	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	if err != nil || isOfficeTask {
		return result, nil
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil {
		return result, nil
	}
	if running.IdleSuspensionState == models.ExecutorIdleSuspensionSuspended {
		result.resumeSuspended = true
		return result, nil
	}
	if running.IdleSuspensionState != models.ExecutorIdleSuspensionNone {
		return result, nil
	}
	if eligibleSpriteFocus(current, running) {
		status, err := s.agentManager.GetRemoteRuntimeStatusBySession(ctx, sessionID)
		if err != nil || !spriteStatusAllowsFocus(status, running) {
			return result, nil
		}
		if status.State != spriteProviderRunning || !s.agentManager.IsAgentRunningForSession(ctx, sessionID) {
			result.spriteExecutionID = running.AgentExecutionID
			return result, nil
		}
	}
	s.refreshFocusedLiveSession(ctx, taskID, sessionID)
	return result, nil
}

func eligibleFocusedSession(session *models.TaskSession, taskID string) bool {
	if session == nil || session.TaskID != taskID || !idleTaskSessionState(session.State) {
		return false
	}
	_, workflowParked := models.LoadWorkflowParking(session.Metadata)
	return !workflowParked
}

func (s *Service) resumeFocusedIdleSuspension(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
) (focusTaskSessionResult, error) {
	// Opening or refocusing a conversation is passive inspection, not an
	// explicit execution request, so this resume must be admitted as an
	// automatic launch.
	execution, err := s.ResumeTaskSessionWithOptions(ctx, taskID, sessionID, executor.ResumeOptions{
		AllowCompletedSessionResume:     session.State == models.TaskSessionStateCompleted,
		RequireIdleSuspensionProvenance: true,
		Origin:                          string(launchOriginAutomatic),
	})
	if errors.Is(err, ErrIdleSuspensionProvenanceRequired) {
		return focusTaskSessionResult{session: session}, nil
	}
	if err != nil {
		return focusTaskSessionResult{session: session}, err
	}
	s.resetIdleParkingCandidates(sessionID)
	return focusTaskSessionResult{execution: execution, session: session, resumed: execution != nil}, nil
}

// refreshFocusedLiveSession runs under queue admission, which also serializes
// idle-suspension revalidation. A busy lifecycle lock means a lifecycle
// operation owns the session: focus restarts only the in-memory idle interval,
// and the persisted focus record waits for a settled execution.
func (s *Service) refreshFocusedLiveSession(ctx context.Context, taskID, sessionID string) {
	releaseLifecycleLock, acquired := s.tryAcquireSessionLifecycleLock(sessionID)
	if !acquired {
		s.resetIdleParkingCandidates(sessionID)
		return
	}
	defer releaseLifecycleLock()
	latest, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || !eligibleFocusedSession(latest, taskID) {
		return
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil || running.IdleSuspensionState != models.ExecutorIdleSuspensionNone {
		return
	}
	live, ok := s.executor.GetExecutionBySession(sessionID)
	if !ok || live == nil || !s.agentManager.IsAgentReadyForPrompt(ctx, sessionID) {
		return
	}
	now := time.Now().UTC()
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, idleParkingFocusMetadataKey, map[string]interface{}{
		"execution_id": running.AgentExecutionID, "focused_at": now.Format(time.RFC3339Nano),
	}); err != nil {
		s.logger.Warn("failed to persist explicit idle-parking focus", zap.String("session_id", sessionID), zap.Error(err))
	}
	s.resetIdleParkingCandidates(sessionID)
}

const idleParkingFocusMetadataKey = "idle_parking_focus"

func persistedIdleParkingFocusAt(session *models.TaskSession, executionID string, now time.Time) time.Time {
	if session == nil || executionID == "" {
		return time.Time{}
	}
	snapshot, ok := session.Metadata[idleParkingFocusMetadataKey].(map[string]interface{})
	if !ok || snapshot["execution_id"] != executionID {
		return time.Time{}
	}
	encoded, _ := snapshot["focused_at"].(string)
	at, err := time.Parse(time.RFC3339Nano, encoded)
	if err != nil || at.IsZero() || at.After(now) {
		return time.Time{}
	}
	return at
}

func eligibleSpriteFocus(session *models.TaskSession, row *models.ExecutorRunning) bool {
	return row != nil && row.Runtime == agentruntime.RuntimeSprites && row.AgentExecutionID != "" &&
		row.Resumable && strings.TrimSpace(row.ResumeToken) != "" && row.IdleSuspensionState == models.ExecutorIdleSuspensionNone &&
		(row.Status == models.ExecutorRunningStatusRunning || row.Status == models.ExecutorRunningStatusReady) &&
		session != nil && row.SessionID == session.ID && row.TaskID == session.TaskID &&
		(session.State == models.TaskSessionStateWaitingForInput || session.State == models.TaskSessionStateIdle) &&
		eligibleFocusedSession(session, row.TaskID) && !models.HasInterruptedRecoveryPending(session.Metadata)
}

func (s *Service) validateSpriteFocus(ctx context.Context, candidate *resumeSessionCandidate) error {
	session, row := candidate.session, candidate.running
	if !eligibleSpriteFocus(session, row) || row.AgentExecutionID != candidate.options.FocusedSpriteExecutionID {
		return ErrIdleSuspensionProvenanceRequired
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil || task.ArchivedAt != nil {
		return ErrIdleSuspensionProvenanceRequired
	}
	if allowed, _ := s.autoResumeEligibility(ctx, task, session); !allowed {
		return ErrIdleSuspensionProvenanceRequired
	}
	status, err := s.agentManager.GetRemoteRuntimeStatusBySession(ctx, session.ID)
	if err != nil || !spriteStatusAllowsFocus(status, row) {
		return ErrIdleSuspensionProvenanceRequired
	}
	return s.checkSessionRecoveryBlock(ctx, session.ID)
}

func spriteStatusAllowsFocus(status *executor.RemoteRuntimeStatus, row *models.ExecutorRunning) bool {
	return status != nil && status.RuntimeName == agentruntime.RuntimeSprites && status.ErrorMessage == "" &&
		status.RemoteName != "" && status.RemoteName == models.StringFromAny(row.Metadata["sprite_name"]) &&
		(status.State == "warm" || status.State == "cold" || status.State == spriteProviderRunning)
}
