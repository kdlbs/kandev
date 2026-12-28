package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

// claimReusablePreparedPrimary claims the prepared primary for the launches that
// may start it instead of allocating a session. PreserveWorkflowSourceBinding
// marks an explicit spawn.
func (s *Service) claimReusablePreparedPrimary(
	ctx context.Context,
	taskID, profileID, executorID, executorProfileID string,
	opts startTaskOptions,
) (string, func(), error) {
	switch {
	case opts.reusePreparedPrimary:
		return s.claimPreparedDependencyPrimary(ctx, taskID, profileID, executorID, executorProfileID)
	case opts.PreserveWorkflowSourceBinding:
		return s.claimPreparedSpawnPrimary(ctx, taskID, profileID, executorID, executorProfileID)
	default:
		return "", func() {}, nil
	}
}

// claimPreparedDependencyPrimary preserves the workspace-only conversation
// under its lifecycle lock. Workflow recipient selection precedes this claim.
func (s *Service) claimPreparedDependencyPrimary(ctx context.Context, taskID, profileID, executorID, executorProfileID string) (string, func(), error) {
	return s.claimPreparedPrimary(ctx, taskID, profileID, executorID, executorProfileID,
		func(primary *models.TaskSession, sessions []*models.TaskSession) (bool, error) {
			if primary.IsAdHoc() {
				return false, nil
			}
			if s.dependencyLaunchHasActiveSession(ctx, sessions, primary.ID) {
				return false, executor.ErrExecutionAlreadyRunning
			}
			return true, nil
		})
}

// claimPreparedSpawnPrimary lets an explicit spawn start the task's only,
// never-used session when no workflow step owns it. An ineligible session is
// not an error: the spawn allocates its own.
func (s *Service) claimPreparedSpawnPrimary(ctx context.Context, taskID, profileID, executorID, executorProfileID string) (string, func(), error) {
	return s.claimPreparedPrimary(ctx, taskID, profileID, executorID, executorProfileID,
		func(primary *models.TaskSession, sessions []*models.TaskSession) (bool, error) {
			if len(sessions) != 1 {
				return false, nil
			}
			recipient, err := s.isWorkflowRecipientSession(ctx, taskID, primary.ID)
			return !recipient, err
		})
}

// isWorkflowRecipientSession reports whether the task's workflow route or the
// current step's source binding names the session.
func (s *Service) isWorkflowRecipientSession(ctx context.Context, taskID, sessionID string) (bool, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("load task for prepared session claim: %w", err)
	}
	if route, ok := models.LoadWorkflowSessionRoute(task.Metadata); ok && route.DestinationID == sessionID {
		return true, nil
	}
	store, ok := s.repo.(workflowSessionBindingStore)
	if !ok || task.WorkflowStepID == "" {
		return false, nil
	}
	binding, err := store.GetWorkflowSessionBinding(ctx, taskID, workflowSessionBindingTargetKey(task.WorkflowStepID))
	if err != nil {
		return false, fmt.Errorf("load workflow source binding for prepared session claim: %w", err)
	}
	return binding != nil && binding.SessionID == sessionID, nil
}

// claimPreparedPrimary returns the never-started primary with its lifecycle
// lock held. The caller releases it after the launch.
func (s *Service) claimPreparedPrimary(
	ctx context.Context,
	taskID, profileID, executorID, executorProfileID string,
	admit func(*models.TaskSession, []*models.TaskSession) (bool, error),
) (string, func(), error) {
	noop := func() {}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return "", noop, fmt.Errorf("list prepared sessions: %w", err)
	}
	primary := preparedDependencyPrimary(taskID, sessions)
	if primary == nil {
		return "", noop, nil
	}
	release := s.acquireSessionLifecycleLock(primary.ID)
	keep := false
	defer func() {
		if !keep {
			release()
		}
	}()
	primary, err = s.repo.GetTaskSession(ctx, primary.ID)
	if err != nil {
		return "", noop, err
	}
	if primary == nil || primary.TaskID != taskID || !primary.IsPrimary {
		return "", noop, nil
	}
	sessions, err = s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return "", noop, err
	}
	admitted, err := admit(primary, sessions)
	if err != nil || !admitted || !s.isPreparedDependencyPrimary(primary, profileID, executorID, executorProfileID) {
		return "", noop, err
	}
	empty, err := s.preparedDependencyConversationEmpty(ctx, primary)
	if err != nil || !empty {
		return "", noop, err
	}
	keep = true
	return primary.ID, release, nil
}

func (s *Service) preparedDependencyConversationEmpty(ctx context.Context, session *models.TaskSession) (bool, error) {
	messages, err := s.repo.ListMessages(ctx, session.ID)
	if err != nil || len(messages) != 0 {
		return false, err
	}
	turns, ok := s.repo.(interface {
		ListTurnsBySession(context.Context, string) ([]*models.Turn, error)
	})
	if !ok {
		return false, nil
	}
	history, err := turns.ListTurnsBySession(ctx, session.ID)
	if err != nil || len(history) != 0 {
		return false, err
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil && !errors.Is(err, models.ErrExecutorRunningNotFound) && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if running != nil && running.ResumeToken != "" {
		return false, nil
	}
	_, generation, err := s.recoverySessionIdentity(ctx, session.ID)
	return generation == 0, err
}

func preparedDependencyPrimary(taskID string, sessions []*models.TaskSession) *models.TaskSession {
	var primary *models.TaskSession
	for _, session := range sessions {
		if session != nil && session.IsPrimary && session.TaskID == taskID {
			if primary != nil {
				return nil
			}
			primary = session
		}
	}
	return primary
}

func (s *Service) isPreparedDependencyPrimary(primary *models.TaskSession, profileID, executorID, executorProfileID string) bool {
	if !s.isPreparedSessionCandidate(primary) {
		return false
	}
	return primary.AgentProfileID == profileID &&
		(executorID == "" || primary.ExecutorID == executorID) &&
		primary.ExecutorProfileID == executorProfileID
}

func (s *Service) isPreparedSessionCandidate(primary *models.TaskSession) bool {
	if primary == nil || primary.State != models.TaskSessionStateCreated || !primary.IsPrimary ||
		primary.CompletedAt != nil || primary.ErrorMessage != "" ||
		primary.DownstreamACPSessionID != "" || s.currentACPSessionID(primary.ID) != "" {
		return false
	}
	if _, submitted := primary.Metadata[models.SessionMetaKeyInitialPromptSubmission]; submitted {
		return false
	}
	acp, ok := primary.Metadata["acp"].(map[string]interface{})
	return !ok || acp["session_id"] == nil || acp["session_id"] == ""
}

func (s *Service) isWorkspaceOnlyPreparedPrimary(
	ctx context.Context, session *models.TaskSession,
) bool {
	if session == nil || !s.isPreparedSessionCandidate(session) {
		return false
	}
	empty, err := s.preparedDependencyConversationEmpty(ctx, session)
	return err == nil && empty
}

func (s *Service) dependencyLaunchHasActiveSession(ctx context.Context, sessions []*models.TaskSession, primaryID string) bool {
	for _, session := range sessions {
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			return true
		}
		// The CREATED primary can own a booting workspace. The executor serializes
		// that preparation with its first agent launch under the session lock.
		if session.ID == primaryID && session.State == models.TaskSessionStateCreated {
			continue
		}
		if s.agentManager.IsAgentRunningForSession(ctx, session.ID) {
			return true
		}
	}
	return false
}
