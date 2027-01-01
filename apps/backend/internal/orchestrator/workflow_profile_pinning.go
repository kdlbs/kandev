package orchestrator

import (
	"context"
	"fmt"
	"maps"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// captureWorkflowProfileSnapshot records the task's workflow profiles after
// launch admission and before any session is claimed or created. pinned reports
// whether the task has a record, so profiles resolved before this call must be
// resolved again. It is false for an ad hoc start, which keeps its own profile.
// A failed capture fails the start so routing never launches under an unrecorded
// selection.
func (s *Service) captureWorkflowProfileSnapshot(ctx context.Context, taskID string, adHoc bool) (pinned bool, err error) {
	snapshot, captured, err := s.repo.CaptureWorkflowProfileSnapshot(ctx, taskID, adHoc)
	if err != nil {
		return false, fmt.Errorf("capture workflow profiles for task %q: %w", taskID, err)
	}
	if !captured {
		return snapshot != nil, nil
	}
	s.logger.Info("captured workflow profile snapshot",
		zap.String("task_id", taskID),
		zap.String("workflow_id", snapshot.WorkflowID),
		zap.Int("step_count", len(snapshot.Steps)))
	// The record stays even when this start fails, so publish it now.
	s.publishTaskUpdatedByID(ctx, taskID)
	return true, nil
}

// refreshStartSelection resolves an admitted session-target selection again
// under the record captured for this start.
func (s *Service) refreshStartSelection(
	ctx context.Context, taskID, workflowStepID, profileID string, selection *explicitWorkflowStartSelection,
) error {
	if selection == nil || !selection.resolved {
		return nil
	}
	task, err := s.loadTaskForWorkflowProfile(ctx, taskID)
	if err != nil {
		return err
	}
	return s.captureExecutionGradeStartSelection(ctx, task, admissionRequest{
		taskID: taskID, workflowStepID: workflowStepID, profileID: profileID, startSelection: selection,
	})
}

// pinPreparedSessionProfile captures the task's workflow profiles for a start
// that reuses a prepared workspace, and moves the session to the recorded
// profile when settings changed since it was prepared. An earlier start may have
// recorded the task and failed before it updated the session, so every start of
// a pinned task applies the record.
func (s *Service) pinPreparedSessionProfile(ctx context.Context, session *models.TaskSession) error {
	pinned, err := s.captureWorkflowProfileSnapshot(ctx, session.TaskID, session.IsAdHoc())
	if err != nil || !pinned {
		return err
	}
	profileID, err := s.resolveEffectiveAgentProfile(ctx, session.TaskID, "", session.AgentProfileID, session.AgentProfileID)
	if err != nil {
		return err
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, profileID); err != nil {
			return err
		}
	}
	if err := s.refuseMaterializedRouteProfileChange(ctx, session, profileID); err != nil {
		return err
	}
	return s.applyWorkflowProfileToSession(ctx, session, profileID)
}

// applyWorkflowProfileToSession persists the workflow-selected profile on a
// session that has not started, so its tab names the agent that will run.
func (s *Service) applyWorkflowProfileToSession(
	ctx context.Context, session *models.TaskSession, profileID string,
) error {
	if profileID == session.AgentProfileID {
		return nil
	}
	observedState := session.State
	s.logger.Info("updating session agent profile for workflow step override",
		zap.String("session_id", session.ID),
		zap.String("old_profile", session.AgentProfileID),
		zap.String("new_profile", profileID))
	session.AgentProfileID = profileID
	// Set a minimal snapshot first so stale data is never persisted if
	// resolution fails.
	session.AgentProfileSnapshot = map[string]interface{}{"id": profileID}
	if profileInfo, err := s.agentManager.ResolveAgentProfile(ctx, profileID); err != nil {
		s.logger.Warn("failed to resolve agent profile snapshot for workflow step override",
			zap.String("session_id", session.ID),
			zap.String("profile_id", profileID),
			zap.Error(err))
	} else if profileInfo != nil {
		session.AgentProfileSnapshot = map[string]interface{}{
			"id":             profileInfo.ProfileID,
			"name":           profileInfo.ProfileName,
			"agent_id":       profileInfo.AgentID,
			"agent_name":     profileInfo.AgentName,
			"model":          profileInfo.Model,
			"mode":           profileInfo.Mode,
			"config_options": maps.Clone(profileInfo.ConfigOptions),
		}
	}
	if err := s.persistFullTaskSessionIfCurrent(ctx, session, observedState); err != nil {
		return fmt.Errorf("persist workflow session profile: %w", err)
	}
	// Tag as workflow-spawned provenance only after the guarded profile
	// write succeeds; a concurrent stop owns a rejected session.
	s.tagSessionAsWorkflowSwitchedForSnapshot(ctx, session)
	s.promoteSessionIfTaskHasNoPrimary(ctx, session.TaskID, session)
	return nil
}
