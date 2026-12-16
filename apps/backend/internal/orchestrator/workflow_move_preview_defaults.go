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
// not overridden, given the profile already chosen.
type WorkflowMovePreviewDefaults struct {
	ProfileID string                        `json:"profile_id,omitempty"`
	Model     WorkflowMovePreviewModelValue `json:"model"`
	PlanMode  WorkflowMovePreviewToggle     `json:"plan_mode"`
	AutoStart WorkflowMovePreviewToggle     `json:"auto_start"`
}

// previewMoveDefaults projects the entry without the session overrides that
// the step-settings controls own. The profile default comes from a pass with
// no session override; every other default keeps the chosen profile.
func (s *Service) previewMoveDefaults(
	ctx context.Context, request WorkflowMovePreviewRequest, task *models.Task,
	destination *wfmodels.WorkflowStep, preview *WorkflowMovePreview,
) (*WorkflowMovePreviewDefaults, error) {
	options := request.EntryOptions
	if options == nil || !options.HasSessionOverrides() {
		return previewDefaultsFrom(preview, preview, destination), nil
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
	return previewDefaultsFrom(profilePass, settingsPass, destination), nil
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
// step settings, and at most the given profile override.
func previewDefaultsBase(options *workflowmove.EntryOptions, profileID string) *workflowmove.EntryOptions {
	base := &workflowmove.EntryOptions{
		ResetContext:   options.ResetContext,
		Instructions:   options.Instructions,
		SkipStepPrompt: options.SkipStepPrompt,
		AgentProfileID: profileID,
	}
	if !workflowmove.HasOverrides(base) {
		return nil
	}
	return base
}

func previewDefaultsFrom(
	profilePass, settingsPass *WorkflowMovePreview, destination *wfmodels.WorkflowStep,
) *WorkflowMovePreviewDefaults {
	defaults := &WorkflowMovePreviewDefaults{
		Model:     settingsPass.Model.After,
		PlanMode:  settingsPass.PlanMode,
		AutoStart: previewAutoStartFromDispatch(settingsPass.Dispatch),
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

// previewPlanMode predicts the recipient's plan mode after entry. Plan mode
// persists on a reused session until a step or the move turns it off; a new
// session starts without it.
func previewPlanMode(
	input workflowMovePreviewInput, recipient *models.TaskSession, outcome WorkflowMovePreviewOutcome,
) WorkflowMovePreviewToggle {
	if outcome == WorkflowMovePreviewOutcomeUnknown || outcome == WorkflowMovePreviewOutcomeNoSession ||
		input.TargetPassthrough || (recipient != nil && recipient.IsPassthrough) || input.Destination == nil {
		return WorkflowMovePreviewToggle{}
	}
	switch {
	case input.Destination.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode):
		return WorkflowMovePreviewToggle{Known: true, Enabled: true}
	case input.Destination.EntryOverride().TurnsOffPlanMode(), recipient == nil:
		return WorkflowMovePreviewToggle{Known: true}
	case sourceExitDisablesPlanMode(input.Source) && recipient == input.SourceSession:
		return WorkflowMovePreviewToggle{Known: true}
	}
	enabled, _ := recipient.Metadata["plan_mode"].(bool)
	return WorkflowMovePreviewToggle{Known: true, Enabled: enabled}
}

func sourceExitDisablesPlanMode(source *wfmodels.WorkflowStep) bool {
	if source == nil {
		return false
	}
	for _, action := range source.Events.OnExit {
		if action.Type == wfmodels.OnExitDisablePlanMode {
			return true
		}
	}
	return false
}
