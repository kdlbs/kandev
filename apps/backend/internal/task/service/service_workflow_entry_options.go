package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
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
	return s.validateMoveSessionOverrides(ctx, task, recipientTask, targetStep, options, session)
}

// validateMoveSessionOverrides checks the session overrides of a move: an
// Office task takes none, the profile override must be usable, and model,
// option, and mode changes need a recipient that accepts them.
func (s *Service) validateMoveSessionOverrides(
	ctx context.Context, task, recipientTask *models.Task, targetStep *wfmodels.WorkflowStep,
	options *workflowmove.EntryOptions, session *models.TaskSession,
) error {
	if task.IsFromOffice {
		return fmt.Errorf("%w: Office tasks take their agent and settings from the assignee",
			workflowmove.ErrEntryOptionsUnsupported)
	}
	if options.SessionMode != "" && session == nil {
		return fmt.Errorf("%w: session_mode needs an existing agent session",
			workflowmove.ErrEntryOptionsUnsupported)
	}
	if options.AgentProfileID != "" {
		if err := s.ValidateMoveOverrideProfile(ctx, recipientTask, options.AgentProfileID); err != nil {
			return err
		}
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
		return s.moveOverrideProfilePassthrough(ctx, task.WorkspaceID, options.AgentProfileID)
	}
	if resolver, ok := s.workflowMovePreflight.(MoveRecipientResolver); ok {
		if passthrough, err := resolver.MoveRecipientPassthrough(ctx, task, session, step); err == nil {
			return passthrough, nil
		}
	}
	if profileID := routedStepProfileID(task, step); profileID != "" {
		if passthrough, err := s.moveOverrideProfilePassthrough(ctx, task.WorkspaceID, profileID); err == nil {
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
func (s *Service) moveOverrideProfilePassthrough(ctx context.Context, workspaceID, profileID string) (bool, error) {
	profile, err := s.loadMoveProfile(ctx, workspaceID, profileID)
	if err != nil {
		return false, err
	}
	return profile.CLIPassthrough, nil
}

// ValidateMoveOverrideProfile checks a one-off agent profile override the
// way a workflow change checks a replacement profile: the profile must be
// enabled, global or in the task's workspace, and able to run on the task's
// configured executor. Without a configured executor the launch validates it.
func (s *Service) ValidateMoveOverrideProfile(ctx context.Context, task *models.Task, profileID string) error {
	profile, err := s.loadMoveProfile(ctx, task.WorkspaceID, profileID)
	if err != nil {
		return err
	}
	if s.agentProfileExecutorValidator == nil || s.executors == nil {
		return nil
	}
	executor, executorProfile, err := s.workflowChangeExecutor(ctx, task)
	if errors.Is(err, errNoEffectiveExecutor) {
		// The launch resolves the implicit executor and validates the profile
		// against it.
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %v", workflowmove.ErrEntryProfileUnavailable, err)
	}
	ctx, err = s.authorizeWorkflowChangeExecutor(ctx, executor, executorProfile)
	if err != nil {
		return fmt.Errorf("%w: %v", workflowmove.ErrEntryProfileUnavailable, err)
	}
	ctx = models.WithExecutorWorkspace(ctx, task.WorkspaceID)
	if err := s.agentProfileExecutorValidator.ValidateAgentProfileForExecutor(ctx, profile, executor, executorProfile); err != nil {
		return fmt.Errorf("%w: profile %q cannot run on the task's executor: %v",
			workflowmove.ErrEntryProfileUnavailable, profileID, err)
	}
	return nil
}

// loadMoveProfile returns an enabled profile that is global or belongs to
// workspaceID. A store failure other than a missing row is returned as is.
func (s *Service) loadMoveProfile(ctx context.Context, workspaceID, profileID string) (*settingsmodels.AgentProfile, error) {
	if s.agentProfiles == nil {
		return nil, workflowmove.ErrEntryProfileUnavailable
	}
	profile, err := s.agentProfiles.GetAgentProfile(ctx, profileID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("look up move agent profile %q: %w", profileID, err)
	}
	if err != nil || profile == nil || profile.DeletedAt != nil || !profile.Enabled ||
		(profile.WorkspaceID != "" && profile.WorkspaceID != workspaceID) {
		return nil, workflowmove.ErrEntryProfileUnavailable
	}
	return profile, nil
}

func entryOptionsConfigureSession(options *workflowmove.EntryOptions) bool {
	return options.Model != "" || len(options.ConfigOptions) > 0 || options.SessionMode != ""
}
