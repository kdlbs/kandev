package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// validateMoveEntryOptions checks normalized one-shot entry options before a
// move changes the task. Entry options need a recipient: a step that does not
// auto-start for this entry can still receive them through a task session,
// but a session-less move would otherwise accept and permanently drop them.
// Session overrides must also name a usable profile and a recipient that can
// accept model, option, and mode changes.
//
// recipientTask is the task as the destination will see it, including a
// candidate workflow change.
func (s *Service) validateMoveEntryOptions(
	ctx context.Context, task, recipientTask *models.Task, targetStep *wfmodels.WorkflowStep, options *workflowmove.EntryOptions,
) error {
	if options == nil || targetStep == nil {
		return nil
	}
	session := s.moveEntrySession(ctx, task)
	waitingStart := models.HasStartWhenUnblockedIntent(task)
	if workflowmove.EntryOptionsRequireRecipient(options) &&
		!workflowmove.ShouldAutoStartAgent(targetStep, options) && session == nil && !waitingStart {
		return workflowmove.ErrEntryTargetUnavailable
	}
	if !options.HasSessionOverrides() {
		return nil
	}
	if task.IsFromOffice {
		return fmt.Errorf("%w: Office tasks take their agent and settings from the assignee",
			workflowmove.ErrEntryOptionsUnsupported)
	}
	if options.SessionMode != "" && session == nil {
		return fmt.Errorf("%w: session_mode needs an existing agent session",
			workflowmove.ErrEntryOptionsUnsupported)
	}
	recipientStep := workflowmove.OverlayStep(targetStep, options)
	recipientPassthrough, err := s.moveRecipientPassthrough(ctx, recipientTask, recipientStep, options, session)
	if err != nil {
		return err
	}
	if entryOptionsConfigureSession(options) && recipientPassthrough {
		return fmt.Errorf("%w: model, config_options, and session_mode need an ACP session",
			workflowmove.ErrEntryOptionsUnsupported)
	}
	return nil
}

// moveEntrySession returns the session a move's entry reaches, or nil when the
// entry is the task's first start, including a prepared primary the
// orchestrator routes as one.
func (s *Service) moveEntrySession(ctx context.Context, task *models.Task) *models.TaskSession {
	session := s.resolvePrimaryOrActiveSession(ctx, task.ID)
	if resolver, ok := s.workflowMovePreflight.(MoveRecipientResolver); ok && resolver.MoveEntryAwaitsFirstStart(ctx, task, session) {
		return nil
	}
	return session
}

// MoveRecipientResolver routes a move's entry the way the orchestrator
// dispatches it (explicit session targets, routed step profiles, and the
// session-less first start) to classify its recipient.
type MoveRecipientResolver interface {
	MoveRecipientPassthrough(ctx context.Context, task *models.Task, currentSession *models.TaskSession, step *wfmodels.WorkflowStep) (bool, error)
	// MoveEntryAwaitsFirstStart reports whether session is a prepared primary
	// whose entry the orchestrator routes as the task's first start.
	MoveEntryAwaitsFirstStart(ctx context.Context, task *models.Task, session *models.TaskSession) bool
}

// moveRecipientPassthrough reports whether the session that will receive the
// entry runs as a CLI passthrough. A one-off profile override decides first.
// Otherwise the orchestrator's routing decides when it is wired; without it the
// recipient is the task's fixed-step replacement, the step's own profile, then
// the current session. A routing failure falls back to that order because
// routing, not this check, owns that failure.
func (s *Service) moveRecipientPassthrough(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
	options *workflowmove.EntryOptions, session *models.TaskSession,
) (bool, error) {
	if options.AgentProfileID != "" {
		return s.moveOverrideProfilePassthrough(ctx, options.AgentProfileID)
	}
	if resolver, ok := s.workflowMovePreflight.(MoveRecipientResolver); ok {
		if passthrough, err := resolver.MoveRecipientPassthrough(ctx, task, session, step); err == nil {
			return passthrough, nil
		}
	}
	if profileID := routedStepProfileID(task, step); profileID != "" {
		if passthrough, err := s.moveOverrideProfilePassthrough(ctx, profileID); err == nil {
			return passthrough, nil
		}
	}
	return session != nil && session.IsPassthrough, nil
}

// routedStepProfileID returns the profile a step entry routes to without a
// one-off override. An explicit session target keeps its own session.
func routedStepProfileID(task *models.Task, step *wfmodels.WorkflowStep) string {
	if step.SessionTarget != nil {
		return ""
	}
	if task.WorkflowID == step.WorkflowID {
		if replacement, ok := task.WorkflowAgentOverrides.ReplacementFor(task.WorkflowID, step.ID); ok {
			return replacement
		}
	}
	return step.AgentProfileID
}

// moveOverrideProfilePassthrough loads a recipient profile and reports
// whether it runs as a CLI passthrough session.
func (s *Service) moveOverrideProfilePassthrough(ctx context.Context, profileID string) (bool, error) {
	if s.agentProfiles == nil {
		return false, workflowmove.ErrEntryProfileUnavailable
	}
	profile, err := s.agentProfiles.GetAgentProfile(ctx, profileID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("look up move agent profile %q: %w", profileID, err)
	}
	if err != nil || profile == nil || !profile.Enabled {
		return false, workflowmove.ErrEntryProfileUnavailable
	}
	return profile.CLIPassthrough, nil
}

func entryOptionsConfigureSession(options *workflowmove.EntryOptions) bool {
	return options.Model != "" || len(options.ConfigOptions) > 0 || options.SessionMode != ""
}
