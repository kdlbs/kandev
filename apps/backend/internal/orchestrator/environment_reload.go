package orchestrator

import (
	"context"
	"errors"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

// SessionEnvironmentReloader is implemented by the agent manager adapter.
type SessionEnvironmentReloader interface {
	EnvironmentReloadEligibility(ctx context.Context, sessionID string) agentruntime.EnvironmentReloadEligibility
	EnvironmentReloadPending(ctx context.Context, sessionID string) (bool, error)
	ReloadAgentEnvironment(ctx context.Context, sessionID string) error
}

// Environment reload result codes. Codes that name an eligibility reason use
// the eligibility value itself.
const (
	EnvironmentReloadCodeBusy                    = "busy"
	EnvironmentReloadCodeInProgress              = "in_progress"
	EnvironmentReloadCodeStaleView               = "stale_view"
	EnvironmentReloadCodeNotPending              = "not_pending"
	EnvironmentReloadCodeResetActive             = "reset_active"
	EnvironmentReloadCodeConflict                = "conflict"
	EnvironmentReloadCodeSecretUnavailable       = "secret_unavailable"
	EnvironmentReloadCodeAuthChanged             = "auth_changed"
	EnvironmentReloadCodeAgentctlUpgradeRequired = "agentctl_upgrade_required"
	EnvironmentReloadCodeRestartFailed           = "restart_failed"
	EnvironmentReloadCodeRestoreFailed           = "restore_failed"
	EnvironmentReloadCodeRecordFailed            = "record_failed"
	EnvironmentReloadCodeReloadFailed            = "reload_failed"
)

const (
	environmentReloadStateRunning   = "running"
	environmentReloadStateSucceeded = "succeeded"
	environmentReloadStateFailed    = "failed"
)

// EnvironmentReloadError is a refused or failed environment reload. Code is a
// stable result code; Key names the environment key a conflict or unavailable
// secret is about. Neither carries a value or a secret identifier.
type EnvironmentReloadError struct {
	Code string
	Key  string
}

func (e *EnvironmentReloadError) Error() string {
	return "environment reload " + e.Code
}

func environmentReloadRefused(code string) error {
	return &EnvironmentReloadError{Code: code}
}

// environmentReloadFailure maps a lifecycle error to its result code.
func environmentReloadFailure(err error) *EnvironmentReloadError {
	var conflict *runtimeenv.ConflictError
	var secret *runtimeenv.SecretError
	switch {
	case errors.As(err, &conflict):
		return &EnvironmentReloadError{Code: EnvironmentReloadCodeConflict, Key: conflict.Key}
	case errors.As(err, &secret):
		return &EnvironmentReloadError{Code: EnvironmentReloadCodeSecretUnavailable, Key: secret.Key}
	}
	codes := []struct {
		err  error
		code string
	}{
		{agentruntime.ErrProfileSecretUnavailable, EnvironmentReloadCodeSecretUnavailable},
		{agentruntime.ErrAgentctlUpgradeRequired, EnvironmentReloadCodeAgentctlUpgradeRequired},
		{agentruntime.ErrEnvironmentReloadAuthChanged, EnvironmentReloadCodeAuthChanged},
		{agentruntime.ErrEnvironmentReloadRestartFailed, EnvironmentReloadCodeRestartFailed},
		{agentruntime.ErrEnvironmentReloadRestoreFailed, EnvironmentReloadCodeRestoreFailed},
		{agentruntime.ErrEnvironmentReloadRecordFailed, EnvironmentReloadCodeRecordFailed},
		{agentruntime.ErrEnvironmentReloadNotRecorded, EnvironmentReloadCodeNotPending},
		{agentruntime.ErrEnvironmentReloadUnavailable, string(agentruntime.EnvironmentReloadNotRunning)},
	}
	for _, candidate := range codes {
		if errors.Is(err, candidate.err) {
			return &EnvironmentReloadError{Code: candidate.code}
		}
	}
	return &EnvironmentReloadError{Code: EnvironmentReloadCodeReloadFailed}
}

// RequestEnvironmentReload restarts the session's agent in place with the
// current environment and restores its conversation. executionID is the
// execution the caller displayed. It returns once the reload has finished; a
// refusal or failure is an *EnvironmentReloadError.
func (s *Service) RequestEnvironmentReload(ctx context.Context, sessionID, executionID string) error {
	if err := s.authorizeSessionControl(ctx, sessionID); err != nil {
		return err
	}
	reloader, ok := s.agentManager.(SessionEnvironmentReloader)
	if !ok || reloader == nil {
		return environmentReloadRefused(string(agentruntime.EnvironmentReloadNotRunning))
	}
	if _, running := s.environmentReloads.LoadOrStore(sessionID, struct{}{}); running {
		return environmentReloadRefused(EnvironmentReloadCodeInProgress)
	}
	defer s.environmentReloads.Delete(sessionID)
	release, acquired := s.tryAcquireSessionLifecycleLock(sessionID)
	if !acquired {
		return environmentReloadRefused(EnvironmentReloadCodeBusy)
	}
	defer release()
	session, err := s.claimSessionForEnvironmentReload(ctx, reloader, sessionID, executionID)
	if err != nil {
		return err
	}
	return s.runEnvironmentReload(context.WithoutCancel(ctx), reloader, session, executionID)
}

// claimSessionForEnvironmentReload moves a settled session with a verified
// pending change to STARTING under prompt admission, so no prompt starts a
// turn during the reload. STARTING is written before the cleanup barrier is
// read, and Reset environment claims the barrier before it re-reads session
// state, so a reload and a reset never both proceed.
func (s *Service) claimSessionForEnvironmentReload(
	ctx context.Context, reloader SessionEnvironmentReloader, sessionID, executionID string,
) (*models.TaskSession, error) {
	var claimed *models.TaskSession
	err := s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
		current, err := s.repo.GetTaskSession(admittedCtx, sessionID)
		if err != nil || current == nil {
			return environmentReloadRefused(string(agentruntime.EnvironmentReloadNotRunning))
		}
		if err := s.environmentReloadAdmissible(admittedCtx, reloader, current, executionID); err != nil {
			return err
		}
		updated, changed := s.updateTaskSessionStateWithHook(
			admittedCtx, current.TaskID, sessionID, models.TaskSessionStateStarting, "", false, nil, current,
		)
		if !changed || updated == nil {
			return environmentReloadRefused(EnvironmentReloadCodeBusy)
		}
		claimed = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.environmentResetActive(ctx, claimed) {
		s.setSessionWaitingForInput(context.WithoutCancel(ctx), claimed.TaskID, sessionID)
		return nil, environmentReloadRefused(EnvironmentReloadCodeResetActive)
	}
	return claimed, nil
}

// environmentReloadAdmissible requires a settled session whose current
// execution is the one the caller saw, can reload in place, and has at least
// one verified pending key.
func (s *Service) environmentReloadAdmissible(
	ctx context.Context, reloader SessionEnvironmentReloader, session *models.TaskSession, executionID string,
) error {
	if session.State != models.TaskSessionStateWaitingForInput || s.isSessionResetInProgress(session.ID) ||
		s.sessionHasAgentWork(ctx, session.ID) {
		return environmentReloadRefused(EnvironmentReloadCodeBusy)
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil || running == nil || running.AgentExecutionID == "" {
		return environmentReloadRefused(string(agentruntime.EnvironmentReloadNotRunning))
	}
	if running.AgentExecutionID != executionID {
		return environmentReloadRefused(EnvironmentReloadCodeStaleView)
	}
	if eligibility := reloader.EnvironmentReloadEligibility(ctx, session.ID); eligibility != agentruntime.EnvironmentReloadAvailable {
		return environmentReloadRefused(string(eligibility))
	}
	pending, err := reloader.EnvironmentReloadPending(ctx, session.ID)
	if err != nil {
		return environmentReloadFailure(err)
	}
	if !pending {
		return environmentReloadRefused(EnvironmentReloadCodeNotPending)
	}
	return nil
}

// environmentResetActive reports whether a reset holds the cleanup barrier of
// the session's task or of the task that owns its inherited environment. An
// environment that cannot be read counts as being reset.
func (s *Service) environmentResetActive(ctx context.Context, session *models.TaskSession) bool {
	if s.taskCleanupActive(ctx, session.TaskID) {
		return true
	}
	if session.TaskEnvironmentID == "" {
		return false
	}
	environment, err := s.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil || environment == nil {
		return true
	}
	return environment.TaskID != session.TaskID && s.taskCleanupActive(ctx, environment.TaskID)
}

// taskCleanupActive reports whether a reset or other task cleanup holds the
// task's cleanup barrier. An unreadable barrier counts as active.
func (s *Service) taskCleanupActive(ctx context.Context, taskID string) bool {
	reader, ok := s.repo.(interface {
		HasActiveTaskResourceCleanupJob(ctx context.Context, taskID string) (bool, error)
	})
	if !ok {
		return false
	}
	active, err := reader.HasActiveTaskResourceCleanupJob(ctx, taskID)
	return err != nil || active
}

// runEnvironmentReload runs the lifecycle reload behind the context-reset
// fence, so agent boot events neither advance the workflow nor complete a
// turn, then returns the session to WAITING_FOR_INPUT. The caller holds the
// session lifecycle lock.
func (s *Service) runEnvironmentReload(
	ctx context.Context, reloader SessionEnvironmentReloader, session *models.TaskSession, executionID string,
) error {
	s.publishEnvironmentReload(ctx, session, executionID, environmentReloadStateRunning, nil)
	keepFenced := s.isSessionResetInProgress(session.ID)
	s.setSessionResetInProgress(session.ID, true)
	err := reloader.ReloadAgentEnvironment(ctx, session.ID)
	if !keepFenced {
		s.setSessionResetInProgress(session.ID, false)
	}
	s.setSessionWaitingForInput(ctx, session.TaskID, session.ID)
	if err != nil {
		failure := environmentReloadFailure(err)
		s.logger.Warn("environment reload failed",
			zap.String("session_id", session.ID), zap.String("execution_id", executionID),
			zap.String("outcome", environmentReloadStateFailed), zap.String("code", failure.Code))
		s.publishEnvironmentReload(ctx, session, executionID, environmentReloadStateFailed, failure)
		return failure
	}
	s.logger.Info("environment reloaded",
		zap.String("session_id", session.ID), zap.String("execution_id", executionID),
		zap.String("outcome", environmentReloadStateSucceeded))
	s.publishEnvironmentReload(ctx, session, executionID, environmentReloadStateSucceeded, nil)
	return nil
}

// publishEnvironmentReload sends a reload's progress to the session's
// subscribers. The payload carries codes and key names only.
func (s *Service) publishEnvironmentReload(
	ctx context.Context, session *models.TaskSession, executionID, state string, failure *EnvironmentReloadError,
) {
	if s.eventBus == nil {
		return
	}
	payload := map[string]any{
		"task_id": session.TaskID, "session_id": session.ID, "agent_execution_id": executionID, "state": state,
	}
	if failure != nil {
		payload["code"] = failure.Code
		if failure.Key != "" {
			payload["key"] = failure.Key
		}
	}
	event := bus.NewEvent(events.SessionEnvironmentReload, "orchestrator", payload)
	if err := s.eventBus.Publish(ctx, events.BuildSessionEnvironmentReloadSubject(session.ID), event); err != nil {
		s.logger.Warn("failed to publish environment reload", zap.String("session_id", session.ID), zap.Error(err))
	}
}
