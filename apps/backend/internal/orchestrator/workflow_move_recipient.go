package orchestrator

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// MoveRecipientPassthrough reports whether the session that will receive a
// move's entry runs as a CLI passthrough. It routes like the entry itself: an
// explicit session target names its session (or the profile that would start
// it); otherwise the current session keeps the entry when the step routes to
// no profile or to the current one under the reuse policy; otherwise a new
// session starts on the routed profile. step must be the move's overlaid
// step, and task carries any candidate workflow change.
func (s *Service) MoveRecipientPassthrough(
	ctx context.Context, task *models.Task, currentSession *models.TaskSession, step *wfmodels.WorkflowStep,
) (bool, error) {
	if task == nil || step == nil {
		return false, fmt.Errorf("move recipient needs a task and a step")
	}
	if step.SessionTarget != nil {
		target, profileID, err := s.resolvePreviewWorkflowSessionTarget(ctx, task.ID, task, step)
		if err != nil {
			return false, err
		}
		if target != nil {
			return target.IsPassthrough, nil
		}
		return s.profilePassthrough(ctx, profileID)
	}
	profileID, err := s.moveEntryProfile(ctx, step, task, currentSession == nil)
	if err != nil {
		return false, err
	}
	if currentSession != nil && shouldKeepCurrentWorkflowStepSession(
		profileID, currentSession.AgentProfileID, s.resolveStepProfileSessionStartPolicy(step),
	) {
		return currentSession.IsPassthrough, nil
	}
	return s.profilePassthrough(ctx, profileID)
}

// moveEntryProfile returns the profile a step entry without an explicit
// session target routes to, or "" when the entry keeps the current session.
// A completing entry with no agent work keeps the current session, as
// resolveWorkflowStepProfileForTask decides at runtime.
func (s *Service) moveEntryProfile(
	ctx context.Context, step *wfmodels.WorkflowStep, task *models.Task, sessionless bool,
) (string, error) {
	if !sessionless {
		keepCurrent, err := s.completingEntryKeepsCurrentSession(ctx, task, step)
		if err != nil {
			return "", err
		}
		if keepCurrent {
			return "", nil
		}
	}
	return s.previewStepAgentProfile(ctx, step, task, sessionless)
}

// MoveEntryAwaitsFirstStart reports whether a move's entry is the task's
// first start although session exists: a workspace-only prepared primary
// with a pending start-when-unblocked launch. TaskMoved routes such an entry
// like a session-less one, so validation and preview must too.
func (s *Service) MoveEntryAwaitsFirstStart(ctx context.Context, task *models.Task, session *models.TaskSession) bool {
	return session != nil && models.HasStartWhenUnblockedIntent(task) && s.isWorkspaceOnlyPreparedPrimary(ctx, session)
}

func (s *Service) profilePassthrough(ctx context.Context, profileID string) (bool, error) {
	if profileID == "" || s.agentManager == nil {
		return false, nil
	}
	profile, err := s.agentManager.ResolveAgentProfile(ctx, profileID)
	if err != nil {
		return false, err
	}
	return profile != nil && profile.CLIPassthrough, nil
}

var _ taskservice.MoveRecipientResolver = (*Service)(nil)
