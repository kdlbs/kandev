package orchestrator

import (
	"context"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// WorkflowMovePreviewToggle is a predicted on/off setting. Known is false when
// the preview cannot tell. Reason names a cause the step itself does not show.
type WorkflowMovePreviewToggle struct {
	Known   bool   `json:"known"`
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason,omitempty"`
}

// WorkflowMovePreviewToggleReasonSessionSwitch marks an agent start that only
// the switch to another session causes.
const WorkflowMovePreviewToggleReasonSessionSwitch = "session_switch"

// WorkflowMovePreviewDefaults are the values each step-settings control shows
// before the user overrides it: what the entry would use if that control were
// not overridden. Model and plan mode keep only the chosen profile and the
// Start agent choice; Start agent keeps every other chosen setting, because
// plan mode can turn an otherwise empty entry into a turn.
type WorkflowMovePreviewDefaults struct {
	ProfileID string                        `json:"profile_id,omitempty"`
	Model     WorkflowMovePreviewModelValue `json:"model"`
	PlanMode  WorkflowMovePreviewToggle     `json:"plan_mode"`
	AutoStart WorkflowMovePreviewToggle     `json:"auto_start"`
}

// previewMoveDefaults projects the entry without the session overrides that
// the step-settings controls own. The profile default comes from a pass that
// keeps only the Start agent choice, Start agent from a pass with every
// override except its own, and the rest from a pass that keeps the chosen
// profile and the Start agent choice.
func (s *Service) previewMoveDefaults(
	ctx context.Context, request WorkflowMovePreviewRequest, task *models.Task,
	destination *wfmodels.WorkflowStep, preview *WorkflowMovePreview,
) (*WorkflowMovePreviewDefaults, error) {
	options := request.EntryOptions
	if options == nil || !options.HasSessionOverrides() {
		return previewDefaultsFrom(preview, preview, preview.Dispatch, destination), nil
	}
	profileOnly := previewDefaultsBase(options, options.AgentProfileID)
	settingsPass, err := s.previewMovePass(ctx, request, task, destination, profileOnly)
	if err != nil {
		return nil, err
	}
	profilePass := settingsPass
	if options.AgentProfileID != "" {
		if profilePass, err = s.previewMovePass(ctx, request, task, destination, previewDefaultsBase(options, "")); err != nil {
			return nil, err
		}
	}
	withoutAutoStart := *options
	withoutAutoStart.AutoStart = nil
	autoStartPass, err := s.previewMovePass(ctx, request, task, destination, &withoutAutoStart)
	if err != nil {
		return nil, err
	}
	return previewDefaultsFrom(profilePass, settingsPass, autoStartPass.Dispatch, destination), nil
}

func (s *Service) previewMovePass(
	ctx context.Context, request WorkflowMovePreviewRequest, task *models.Task,
	destination *wfmodels.WorkflowStep, options *workflowmove.EntryOptions,
) (*WorkflowMovePreview, error) {
	request.EntryOptions = options
	input, err := s.resolveWorkflowMovePreviewInput(ctx, request, task, previewMoveDestination(destination, options))
	if err != nil {
		return nil, err
	}
	return buildWorkflowMovePreview(input), nil
}

// previewDefaultsBase keeps the prompt, skip, and reset options, which are not
// step settings, the Start agent choice, which decides whether a sessionless
// entry starts at all, and at most the given profile override.
func previewDefaultsBase(options *workflowmove.EntryOptions, profileID string) *workflowmove.EntryOptions {
	base := &workflowmove.EntryOptions{
		ResetContext:   options.ResetContext,
		Instructions:   options.Instructions,
		SkipStepPrompt: options.SkipStepPrompt,
		AutoStart:      options.AutoStart,
		AgentProfileID: profileID,
	}
	if !workflowmove.HasOverrides(base) {
		return nil
	}
	return base
}

func previewDefaultsFrom(
	profilePass, settingsPass *WorkflowMovePreview, autoStartDispatch WorkflowMovePreviewDispatch,
	destination *wfmodels.WorkflowStep,
) *WorkflowMovePreviewDefaults {
	defaults := &WorkflowMovePreviewDefaults{
		Model:     settingsPass.Model.After,
		PlanMode:  settingsPass.PlanMode,
		AutoStart: previewAutoStartFromDispatch(autoStartDispatch),
	}
	if defaults.AutoStart.Enabled && !destination.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		defaults.AutoStart.Reason = WorkflowMovePreviewToggleReasonSessionSwitch
	}
	if profilePass.Recipient != nil {
		defaults.ProfileID = profilePass.Recipient.ProfileID
	}
	return defaults
}

func previewAutoStartFromDispatch(dispatch WorkflowMovePreviewDispatch) WorkflowMovePreviewToggle {
	switch dispatch {
	case WorkflowMovePreviewDispatchPrompt, WorkflowMovePreviewDispatchDeferred:
		return WorkflowMovePreviewToggle{Known: true, Enabled: true}
	case WorkflowMovePreviewDispatchNoPrompt, WorkflowMovePreviewDispatchNoSession:
		return WorkflowMovePreviewToggle{Known: true}
	default:
		return WorkflowMovePreviewToggle{}
	}
}

// previewPlanMode predicts whether the entry turns plan mode on. The entry
// turn and the chat follow only the overlaid destination's enable_plan_mode,
// so plan mode a reused session kept from an earlier step does not carry over.
func previewPlanMode(
	input workflowMovePreviewInput, recipient *models.TaskSession, outcome WorkflowMovePreviewOutcome,
) WorkflowMovePreviewToggle {
	if outcome == WorkflowMovePreviewOutcomeUnknown || outcome == WorkflowMovePreviewOutcomeNoSession ||
		input.TargetPassthrough || (recipient != nil && recipient.IsPassthrough) || input.Destination == nil {
		return WorkflowMovePreviewToggle{}
	}
	return WorkflowMovePreviewToggle{
		Known:   true,
		Enabled: input.Destination.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode),
	}
}
