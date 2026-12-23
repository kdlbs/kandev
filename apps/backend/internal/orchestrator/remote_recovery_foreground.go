package orchestrator

import (
	"context"
	"errors"
	"strings"

	agentruntimeapi "github.com/kandev/kandev/internal/agent/runtime"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
)

type foregroundRemoteRecoveryRequester interface {
	RequestForegroundRemoteRecovery(
		ctx context.Context, sessionID string,
	) (agentruntimeapi.RemoteRecoveryForegroundResult, error)
}

func (s *Service) retryForegroundRemoteRecovery(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (*SessionDeliveryRecoveryResponse, bool, error) {
	if session == nil || !s.hasPendingRemoteRecovery(session.ID, session.AgentExecutionID) {
		return nil, false, nil
	}
	requester, ok := s.agentManager.(foregroundRemoteRecoveryRequester)
	if !ok || requester == nil {
		return nil, false, nil
	}
	revision, identity := foregoundRecoveryResponseIdentity(session)
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, true, err
	}
	if allowed, _ := s.autoResumeEligibility(ctx, task, session); !allowed {
		return sessionDeliveryRecoveryResponse(taskID, session.ID, SessionDeliveryRecoveryBlocked,
			recoveryUnavailableReason, revision, identity), true, nil
	}
	result, err := requester.RequestForegroundRemoteRecovery(ctx, session.ID)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return sessionDeliveryRecoveryResponse(taskID, session.ID, SessionDeliveryRecoveryUnavailable,
				recoveryUnavailableReason, revision, identity), true, nil
		}
		return nil, true, err
	}
	if !result.Checked {
		return nil, false, nil
	}
	if result.Attached {
		if latest, loadErr := s.repo.GetTaskSession(ctx, session.ID); loadErr == nil && latest != nil {
			revision, identity = foregoundRecoveryResponseIdentity(latest)
		}
		return sessionDeliveryRecoveryResponse(taskID, session.ID, SessionDeliveryRecoveryAttached,
			"", revision, identity), true, nil
	}
	return sessionDeliveryRecoveryResponse(taskID, session.ID, SessionDeliveryRecoveryBlocked,
		publicForegroundRecoveryReason(result.Reason), revision, identity), true, nil
}

func foregoundRecoveryResponseIdentity(
	session *models.TaskSession,
) (int64, *SessionDeliveryRecoveryIdentity) {
	recovery, ok := models.LoadAgentDeliveryRecovery(session.Metadata)
	if !ok {
		return 0, nil
	}
	return recovery.Revision, &SessionDeliveryRecoveryIdentity{
		SubmissionID: recovery.SubmissionID, StreamID: recovery.StreamID,
		IncarnationID: recovery.IncarnationID, HarnessGeneration: recovery.HarnessGeneration,
		PromptGeneration: recovery.PromptGeneration,
	}
}

func publicForegroundRecoveryReason(reason string) string {
	switch reason {
	case taskdto.RecoveryReasonOwnerMismatch, taskdto.RecoveryReasonProviderAuth:
		return deliveryIdentityMismatchReason
	case taskdto.RecoveryReasonMissingSubmission:
		return missingCanonicalSubmissionReason
	case taskdto.RecoveryReasonReplayGap:
		return "delivery_history_gap"
	default:
		return recoveryUnavailableReason
	}
}

// foregroundRemoteRecoveryLaunchResponse routes an authorized resume into the
// existing retry_connection branch before a guarded launch can claim STARTING.
func (s *Service) foregroundRemoteRecoveryLaunchResponse(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (*LaunchSessionResponse, bool, error) {
	if session == nil || session.TaskID != taskID ||
		!s.hasPendingRemoteRecovery(session.ID, session.AgentExecutionID) {
		return nil, false, nil
	}
	response, handled, err := s.retryForegroundRemoteRecovery(ctx, taskID, session)
	if err != nil || !handled {
		return nil, handled, err
	}
	if response != nil && response.Outcome == SessionDeliveryRecoveryAttached {
		latest, loadErr := s.repo.GetTaskSession(ctx, session.ID)
		if loadErr != nil || latest == nil {
			latest = session
		}
		return &LaunchSessionResponse{
			Success:   true,
			TaskID:    taskID,
			SessionID: session.ID,
			State:     string(latest.State),
		}, true, nil
	}
	return nil, true, &SessionRecoveryGuardError{
		Cause: agentruntimeapi.ErrSessionRecoveryGuarded, SessionID: session.ID, Retryable: true,
	}
}

func (s *Service) prepareForegroundRecoveryLaunch(
	ctx context.Context,
	req *LaunchSessionRequest,
	intent SessionIntent,
) (*LaunchSessionResponse, error) {
	if req == nil || req.SessionID == "" || intent != IntentResume || s.repo == nil {
		return nil, nil
	}
	if req.ActivationSource != "" && req.ActivationSource != LaunchActivationSourceSessionOpen &&
		req.ActivationSource != LaunchActivationSourceSessionFocus &&
		req.ActivationSource != LaunchActivationSourceUserAction {
		return nil, nil
	}
	session, err := s.repo.GetTaskSession(ctx, req.SessionID)
	if err != nil || session == nil || session.TaskID != req.TaskID {
		return nil, nil
	}
	if !s.hasPendingRemoteRecovery(session.ID, session.AgentExecutionID) {
		return nil, nil
	}
	response, handled, err := s.foregroundRemoteRecoveryLaunchResponse(ctx, req.TaskID, session)
	if err != nil || !handled {
		return nil, err
	}
	return response, nil
}

func isSessionRecoveryGuardRefusal(err error) bool {
	var guardErr *SessionRecoveryGuardError
	return errors.As(err, &guardErr) && guardErr.Retryable &&
		strings.TrimSpace(guardErr.SessionID) != ""
}
