package handlers

import (
	"context"

	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	wf "github.com/kandev/kandev/internal/workflow/models"
)

// CompletionGuidance uses the same invocation checks as the completion handler.
// The handler still revalidates the live workflow at signal time.
func (h *Handlers) CompletionGuidance(ctx context.Context, taskID, sessionID, turnID string) string {
	p, include := h.completionPolicy(ctx, taskID, sessionID, turnID)
	if !include {
		return ""
	}
	return sysprompt.CompletionContext(p)
}

func (h *Handlers) completionPolicy(ctx context.Context, taskID, sessionID, turnID string) (sysprompt.CompletionPolicy, bool) {
	var p sysprompt.CompletionPolicy
	if h.workflowSvc == nil {
		return p, true
	}
	session, err := h.sessionRepo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return p, true
	}
	if session.IsPassthrough || session.Metadata["config_mode"] == true {
		return p, false
	}
	task, err := h.taskSvc.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return p, true
	}
	if task.WorkflowStepID == "" {
		return p, false
	}
	step, err := h.workflowSvc.GetStep(ctx, task.WorkflowStepID)
	if err != nil || step == nil || step.WorkflowID != task.WorkflowID {
		return p, true
	}
	p.Step = step.Name
	p.Events = step.MoveTriggers()
	p.Conditions = completionRequirements(step.CompletionConditions)
	h.applyCompletionMode(ctx, task, sessionID, turnID, step, &p)
	return p, true
}

func (h *Handlers) applyCompletionMode(ctx context.Context, task *models.Task, sessionID, turnID string, step *wf.WorkflowStep, p *sysprompt.CompletionPolicy) {
	target, multiple, err := step.CompletionTarget(ctx, h.workflowSvc)
	if err != nil {
		return
	}
	if target != nil {
		h.applyCompletionTargetMode(ctx, task, sessionID, turnID, step, target, multiple, p)
		return
	}
	if step.AutoAdvanceRequiresSignal && step.HasOnTurnCompleteAction(wf.OnTurnCompleteDisablePlanMode) {
		p.Mode = "signal"
		p.Note = "This signal runs turn-completion cleanup; no automatic move is configured for it."
		p.Restriction = h.completionRestriction(ctx, task, sessionID, turnID)
		return
	}
	if len(p.Events) > 0 {
		p.Mode = "event"
		return
	}
	next, err := h.workflowSvc.GetNextStepByPosition(ctx, step.WorkflowID, step.Position)
	if err != nil {
		return
	}
	p.Mode = "manual"
	if wf.IsFinalStep(step, next) {
		p.Mode = "final"
	}
}

func (h *Handlers) applyCompletionTargetMode(ctx context.Context, task *models.Task, sessionID, turnID string, step, target *wf.WorkflowStep, multiple bool, p *sysprompt.CompletionPolicy) {
	if !multiple {
		p.Destination = target.Name
	}
	p.Mode = "automatic"
	if step.AutoAdvanceRequiresSignal {
		p.Mode = "signal"
		p.Restriction = h.completionRestriction(ctx, task, sessionID, turnID)
	}
}

func (h *Handlers) completionRestriction(ctx context.Context, t *models.Task, session, turn string) string {
	const unavailable = "Step ownership is unverified."
	const other = "Another session owns this step."
	if route, ok := models.LoadWorkflowSessionRoute(t.Metadata); ok && route.DestinationStepID == t.WorkflowStepID && route.Phase == "committed" && route.DestinationID != "" && route.DestinationID != session {
		return other
	}
	launch, err := h.stepCompletionLaunchStep(ctx, session, t.WorkflowStepID, turn)
	if err != nil || launch.StepID != t.WorkflowStepID {
		return unavailable
	}
	switch h.stepCompletionOwnerMessage(ctx, t, session, launch) {
	case "":
		return ""
	case stepCompletionOwnerRequiredMessage:
		return other
	default:
		return unavailable
	}
}

func completionRequirements(c *wf.CompletionConditions) []string {
	if c == nil {
		return nil
	}
	requirements := []string{"PR " + string(c.State)}
	if c.RequiredCI {
		requirements = append(requirements, "passing required CI")
	}
	if c.ResolvedThreads {
		requirements = append(requirements, "resolved threads")
	}
	if c.HumanApproval {
		requirements = append(requirements, "human approval")
	}
	return requirements
}
