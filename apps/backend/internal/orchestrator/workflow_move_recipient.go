package orchestrator

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// MoveRecipientPassthrough reports whether the session that will receive a
// move's entry runs as a CLI passthrough. It routes like the move preview: an
// explicit session target names its session (or the profile that would start
// it); otherwise a routed step profile that differs from the current session's
// starts a new session on that profile; otherwise the current session keeps
// the entry. step must already carry the move's profile override, and task
// carries any candidate workflow change.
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
	profileID, err := s.previewStepAgentProfile(ctx, step, task, currentSession == nil)
	if err != nil {
		return false, err
	}
	if currentSession != nil && (profileID == "" || profileID == currentSession.AgentProfileID) {
		return currentSession.IsPassthrough, nil
	}
	return s.profilePassthrough(ctx, profileID)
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
