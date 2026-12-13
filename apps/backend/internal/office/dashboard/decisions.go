package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/completionpolicy"
	officeenginedispatcher "github.com/kandev/kandev/internal/office/engine_dispatcher"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/shared"
	workflowengine "github.com/kandev/kandev/internal/workflow/engine"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
)

// Activity action labels for decision lifecycle. Pulled out as constants
// so the values stay consistent across record + supersede + tests.
const (
	activityActionDecisionRecorded   = "task_decision_recorded"
	activityActionDecisionsCleared   = "task_decisions_superseded"
	activityActorTypeAgent           = "agent"
	activityActorTypeUser            = "user"
	activityTaskTargetType           = "task"
	approvalCallerErrEmpty           = "caller type and id are required"
	approvalCommentRequiredOnRequest = "comment is required for request_changes"
	decisionStoreNotWiredErr         = "decision store not wired"
	ApprovalGateReasonWorkflowStep   = "workflow_step"
	ApprovalGateReasonApprovals      = "approvals"
)

// userParticipantSentinel is the participant_id used for decisions
// recorded by the singleton human user. workflow_step_decisions.participant_id
// is NOT NULL with no FK; the office decisions flow recorded by the
// human has no real participant row, so we project this stable sentinel.
const userParticipantSentinel = "user"

// humanApproverSentinel labels the implicit human approver created by the
// workspace task-completion approval policy. It is never persisted as an
// agent participant because the user has no agent profile.
const humanApproverSentinel = completionpolicy.HumanApproverSentinel

// taskRequiresHumanApproval reports whether the task snapshotted a workspace
// policy that requires a human approval before completion.
func taskRequiresHumanApproval(metadata map[string]interface{}) bool {
	if metadata == nil {
		return false
	}
	raw, ok := metadata["office.require_human_approval"]
	if !ok {
		return false
	}
	switch value := raw.(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(value, "true")
	default:
		return false
	}
}

// ApprovalsPendingError is returned by UpdateTaskStatus when a task is
// being transitioned to "done" but either it is not yet on a terminal
// workflow step, or it is and one or more approvers have no current
// approved decision recorded. The handler maps it to HTTP 409 and
// surfaces the redirected status in the response body.
type ApprovalsPendingError struct {
	// Pending is the list of approver agent IDs without a current
	// approved decision. Empty when the gate fired on the step-position
	// check instead.
	Pending []string
	// Reason identifies the gate that caused the redirect. It is stable API
	// data for clients that need to distinguish workflow position from votes.
	Reason string
}

// WorkflowStepChangedError reports that the task moved to another workflow
// step after the completion gate read it. The caller can retry against the
// new step without risking a stale completion write.
type WorkflowStepChangedError struct {
	TaskID string
}

func (e *WorkflowStepChangedError) Error() string {
	return fmt.Sprintf("task %s workflow step changed during status update", e.TaskID)
}

// InvalidTaskStatusError identifies a caller-provided status value that the
// task state machine does not recognize.
type InvalidTaskStatusError struct {
	Status string
}

func (e *InvalidTaskStatusError) Error() string {
	return fmt.Sprintf("unknown status: %s", e.Status)
}

// IsTaskStatusValidationError marks this error as safe to return as HTTP 400
// through the Office runtime boundary.
func (e *InvalidTaskStatusError) IsTaskStatusValidationError() {}

// Error implements the error interface. An empty Pending means the gate
// fired on the step-position check rather than on outstanding approvals.
func (e *ApprovalsPendingError) Error() string {
	if len(e.Pending) == 0 {
		return "task is not on a terminal workflow step; redirected to in_review"
	}
	return fmt.Sprintf(
		"approvals pending from %d approver(s): %s",
		len(e.Pending), strings.Join(e.Pending, ","),
	)
}

// ReasonCode returns the stable gate reason used in HTTP responses.
func (e *ApprovalsPendingError) ReasonCode() string {
	if e.Reason == "" {
		if len(e.Pending) == 0 {
			return ApprovalGateReasonWorkflowStep
		}
		return ApprovalGateReasonApprovals
	}
	return e.Reason
}

// PendingApproverIDs exposes the pending identities to runtime transports
// without coupling them to the dashboard package.
func (e *ApprovalsPendingError) PendingApproverIDs() []string {
	return e.Pending
}

// PendingApproverDTO is the per-approver shape rendered in the 409 body
// when UpdateTaskStatus is gated by missing approvals. The frontend
// status-picker reads {agent_profile_id, name} to format the toast text
// "Cannot mark done: awaiting approval from <names>".
type PendingApproverDTO struct {
	AgentProfileID string `json:"agent_profile_id"`
	Name           string `json:"name,omitempty"`
}

// humanApprovalRecorded reports whether the singleton user holds an active
// approved decision for the task.
func humanApprovalRecorded(decisions []*workflowmodels.WorkflowStepDecision, stepID string) bool {
	for _, decision := range decisions {
		if decision != nil &&
			(stepID == "" || decision.StepID == stepID) &&
			decision.DeciderType == models.DeciderTypeUser &&
			decision.Decision == string(models.DecisionApproved) &&
			(decision.Role == "" || decision.Role == models.ParticipantRoleApprover) {
			return true
		}
	}
	return false
}

// resolvePendingApprovers turns a list of approver agent profile IDs into
// PendingApproverDTOs with display names looked up via the agents reader.
// Lookup failures fall back to the bare ID so the toast still has
// something to render.
func (s *DashboardService) resolvePendingApprovers(
	ctx context.Context, ids []string,
) []PendingApproverDTO {
	out := make([]PendingApproverDTO, len(ids))
	for i, id := range ids {
		out[i] = PendingApproverDTO{AgentProfileID: id, Name: id}
		if id == humanApproverSentinel {
			out[i].Name = "You"
			continue
		}
		if s.agents == nil || id == "" {
			continue
		}
		if agent, err := s.agents.GetAgentInstance(ctx, id); err == nil && agent != nil {
			if name := strings.TrimSpace(agent.Name); name != "" {
				out[i].Name = name
			}
		}
	}
	return out
}

// DecisionRecord is the dashboard-tier view of a recorded approval
// decision. ADR 0005 Wave E switched the storage from
// office_task_approval_decisions to workflow_step_decisions; this struct
// preserves the previous office-flavour shape so call sites and the
// HTTP DTO mapper stay stable.
type DecisionRecord struct {
	ID           string
	TaskID       string
	StepID       string
	DeciderType  string
	DeciderID    string
	Role         string
	Decision     string
	Comment      string
	CreatedAt    time.Time
	SupersededAt *time.Time
}

// fromWorkflowDecision projects a workflow_step_decisions row into the
// dashboard's office-flavour view.
func fromWorkflowDecision(d *workflowmodels.WorkflowStepDecision) *DecisionRecord {
	if d == nil {
		return nil
	}
	return &DecisionRecord{
		ID:           d.ID,
		TaskID:       d.TaskID,
		StepID:       d.StepID,
		DeciderType:  d.DeciderType,
		DeciderID:    d.DeciderID,
		Role:         d.Role,
		Decision:     d.Decision,
		Comment:      d.Comment,
		CreatedAt:    d.DecidedAt,
		SupersededAt: d.SupersededAt,
	}
}

// ApproveTask records an "approved" decision by the caller for the
// given task. The caller must appear as a reviewer or approver on the
// task; otherwise shared.ErrForbidden is returned. When the caller
// holds both roles, the decision is recorded under the approver role
// (it's the stricter signal).
//
// Side-effects: emits OfficeTaskDecisionRecorded, logs an activity
// entry, and (when an ApprovalReactivityQueuer is wired) queues a
// task_ready_to_close run for the assignee if all approvers have
// now approved AND the task is currently in_review.
func (s *DashboardService) ApproveTask(
	ctx context.Context, callerType, callerID, taskID, comment string,
) (*DecisionRecord, error) {
	return s.recordTaskDecision(ctx, decisionInput{
		callerType: callerType,
		callerID:   callerID,
		taskID:     taskID,
		comment:    comment,
		decision:   models.DecisionApproved,
	})
}

// RequestTaskChanges records a "changes_requested" decision by the
// caller for the given task. A non-empty comment is required (the
// agent receiving the changes run needs the context). The caller
// must appear in the task's reviewers or approvers list; otherwise
// shared.ErrForbidden is returned.
//
// Side-effects: emits OfficeTaskDecisionRecorded, logs an activity
// entry, and (when wired) queues task_changes_requested for the
// assignee.
func (s *DashboardService) RequestTaskChanges(
	ctx context.Context, callerType, callerID, taskID, comment string,
) (*DecisionRecord, error) {
	if strings.TrimSpace(comment) == "" {
		return nil, fmt.Errorf("%s", approvalCommentRequiredOnRequest)
	}
	return s.recordTaskDecision(ctx, decisionInput{
		callerType: callerType,
		callerID:   callerID,
		taskID:     taskID,
		comment:    comment,
		decision:   models.DecisionChangesRequested,
	})
}

// ListTaskDecisions returns the active (non-superseded) decisions for
// the task in created_at ascending order.
func (s *DashboardService) ListTaskDecisions(
	ctx context.Context, taskID string,
) ([]DecisionRecord, error) {
	if s.decisions == nil {
		return nil, fmt.Errorf("%s", decisionStoreNotWiredErr)
	}
	rows, err := s.decisions.ListActiveTaskDecisions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	out := make([]DecisionRecord, 0, len(rows))
	for _, r := range rows {
		if rec := fromWorkflowDecision(r); rec != nil {
			out = append(out, *rec)
		}
	}
	return out, nil
}

// decisionInput is the bundle of fields recordTaskDecision needs.
type decisionInput struct {
	callerType string
	callerID   string
	taskID     string
	comment    string
	decision   string
}

// decisionRecordingDispatcher is the AC-57a additive capability this
// function needs from s.engineDispatcher. Named locally and reached via a
// type assertion rather than widening shared.WorkflowEngineDispatcher,
// mirroring the handledWorkflowEngineDispatcher precedent
// (service_tasks.go) — see AC-57d's implementation note.
type decisionRecordingDispatcher interface {
	RecordDecision(
		ctx context.Context, in officeenginedispatcher.RecordDecisionInput,
	) (officeenginedispatcher.RecordDecisionResult, error)
}

// recordTaskDecision performs the shared body of ApproveTask /
// RequestTaskChanges: validates inputs, resolves the caller's role,
// persists the decision and re-evaluates the guarded transition through
// the engine's AC-57a entry point, fires events + activity, and queues
// reactivity runs via the configured queuer.
//
// AC-57b confines this repoint to the resolve/persist/re-evaluate core:
// resolveDeciderRole and resolveParticipantID are unchanged, and every
// downstream side-effect (publishDecisionRecorded, logDecisionActivity,
// runReactivityForDecision, the returned DecisionRecord shape) is
// preserved. AC-57c: when the engine entry point isn't wired, this SHALL
// reject the call rather than falling back to a second, office-side
// implementation of the write.
func (s *DashboardService) recordTaskDecision(
	ctx context.Context, in decisionInput,
) (*DecisionRecord, error) {
	if in.callerType == "" || in.callerID == "" {
		return nil, fmt.Errorf("%s", approvalCallerErrEmpty)
	}
	if s.decisions == nil {
		return nil, fmt.Errorf("%s", decisionStoreNotWiredErr)
	}
	dispatcher, ok := s.engineDispatcher.(decisionRecordingDispatcher)
	if !ok {
		return nil, fmt.Errorf("%s", decisionStoreNotWiredErr)
	}
	stepID, err := s.repo.GetTaskWorkflowStepID(ctx, in.taskID)
	if err != nil {
		return nil, fmt.Errorf("resolve task workflow_step_id: %w", err)
	}
	if stepID == "" {
		return nil, fmt.Errorf("task %s has no workflow step bound", in.taskID)
	}
	role, participantID, err := s.resolveTaskDecisionSeat(ctx, stepID, in)
	if err != nil {
		return nil, err
	}

	result, err := dispatcher.RecordDecision(ctx, officeenginedispatcher.RecordDecisionInput{
		TaskID:        in.taskID,
		StepID:        stepID,
		ParticipantID: participantID,
		Decision:      in.decision,
		DeciderType:   in.callerType,
		DeciderID:     in.callerID,
		Role:          role,
		Comment:       in.comment,
	})
	if err != nil {
		return nil, fmt.Errorf("record decision: %w", err)
	}

	// AC-57b-i: the engine stamped decision_id/decided_at once at write
	// time; they are echoed back here, never re-derived. result.StepID is
	// the AC-37 validated step, which is stepID unless the task moved
	// between validation and write.
	row := &workflowmodels.WorkflowStepDecision{
		ID:            result.DecisionID,
		TaskID:        in.taskID,
		StepID:        result.StepID,
		ParticipantID: participantID,
		Decision:      in.decision,
		DecidedAt:     result.DecidedAt,
		DeciderType:   in.callerType,
		DeciderID:     in.callerID,
		Role:          role,
		Comment:       in.comment,
	}

	rec := fromWorkflowDecision(row)
	s.publishDecisionRecorded(ctx, rec)
	s.logDecisionActivity(ctx, rec)
	s.runReactivityForDecision(ctx, rec)
	return rec, nil
}

func (s *DashboardService) resolveTaskDecisionSeat(
	ctx context.Context, stepID string, in decisionInput,
) (role, participantID string, err error) {
	if in.callerType == models.DeciderTypeAgent {
		return s.resolveAgentDecisionSeat(ctx, stepID, in.taskID, in.callerID)
	}
	role, err = s.resolveDeciderRole(ctx, in.callerType, in.callerID, in.taskID)
	if err != nil {
		return "", "", err
	}
	participantID = s.resolveParticipantID(ctx, stepID, in.taskID, role, in.callerType, in.callerID)
	return role, participantID, nil
}

func (s *DashboardService) resolveAgentDecisionSeat(
	ctx context.Context, stepID, taskID, agentID string,
) (role, participantID string, err error) {
	roleDispatcher, ok := s.engineDispatcher.(roleResolvingDispatcher)
	if !ok {
		return "", "", fmt.Errorf("%s", decisionStoreNotWiredErr)
	}
	role, participantID, err = roleDispatcher.ResolveParticipantRole(ctx, taskID, stepID, agentID)
	if errors.Is(err, workflowengine.ErrParticipantNotFound) {
		return "", "", shared.ErrForbidden
	}
	if err != nil {
		return "", "", fmt.Errorf("resolve participant role: %w", err)
	}
	return role, participantID, nil
}

// resolveParticipantID looks up the workflow_step_participants row for
// (step, task, role, agent) and returns its id. Singleton-user callers
// project to a stable sentinel because the user has no participant row.
// A miss for an agent caller falls back to a stable caller sentinel. The
// decision repository still revalidates an existing agent seat inside its
// write transaction, so a seat claimed after this lookup cannot accept a
// stale decision.
func (s *DashboardService) resolveParticipantID(
	ctx context.Context, stepID, taskID, role, callerType, callerID string,
) string {
	if callerType == models.DeciderTypeUser {
		return userParticipantSentinel
	}
	pid, err := s.decisions.FindParticipantID(ctx, stepID, taskID, role, callerID)
	if err != nil || pid == "" {
		// Fall back to a stable sentinel keyed on the caller so the
		// supersede semantics (which key on (decider_id, role)) still hold.
		return callerID
	}
	return pid
}

// resolveDeciderRole returns the role under which the caller's
// decision is recorded. The caller must appear in the task's
// participants for any role; otherwise ErrForbidden. When the caller
// holds both roles, approver wins (it's the stricter signal that
// gates completion).
//
// Note: the human user has no agent_profile_id, so if callerType is
// user the only way they participate is via a sentinel decider_id
// configured upstream. For v1 this is intentionally simple — agents
// are matched by ID; the singleton user is matched by callerType.
func (s *DashboardService) resolveDeciderRole(
	ctx context.Context, callerType, callerID, taskID string,
) (string, error) {
	parts, err := s.repo.ListAllTaskParticipants(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("list participants: %w", err)
	}
	hasReviewer, hasApprover := false, false
	for _, p := range parts {
		if callerType == models.DeciderTypeAgent && p.AgentProfileID == callerID {
			if p.Role == models.ParticipantRoleApprover {
				hasApprover = true
			}
			if p.Role == models.ParticipantRoleReviewer {
				hasReviewer = true
			}
		}
	}
	// User caller — for v1 the singleton user is treated as an
	// implicit approver on every task. This matches the inbox
	// "human user sees every review request" rule from the spec.
	if callerType == models.DeciderTypeUser {
		hasApprover = true
	}
	if !hasReviewer && !hasApprover {
		return "", shared.ErrForbidden
	}
	if hasApprover {
		return models.ParticipantRoleApprover, nil
	}
	return models.ParticipantRoleReviewer, nil
}

// publishDecisionRecorded emits OfficeTaskDecisionRecorded so frontend
// subscribers can refresh the task DTO timeline.
func (s *DashboardService) publishDecisionRecorded(ctx context.Context, d *DecisionRecord) {
	if s.eb == nil || d == nil {
		return
	}
	wsID, _ := s.repo.GetTaskWorkspaceID(ctx, d.TaskID)
	data := map[string]string{
		"task_id":      d.TaskID,
		"workspace_id": wsID,
		"decision_id":  d.ID,
		"role":         d.Role,
		"decider_type": d.DeciderType,
		"decider_id":   d.DeciderID,
		"decision":     d.Decision,
		"created_at":   d.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	event := bus.NewEvent(events.OfficeTaskDecisionRecorded, "office-dashboard", data)
	if err := s.eb.Publish(ctx, events.OfficeTaskDecisionRecorded, event); err != nil {
		s.logger.Error("publish task decision recorded failed",
			zap.String("task_id", d.TaskID), zap.Error(err))
	}
}

// logDecisionActivity records an audit log entry for a decision.
// Best-effort.
func (s *DashboardService) logDecisionActivity(ctx context.Context, d *DecisionRecord) {
	if s.activity == nil || d == nil {
		return
	}
	wsID, _ := s.repo.GetTaskWorkspaceID(ctx, d.TaskID)
	details, _ := json.Marshal(map[string]string{
		"task_id":      d.TaskID,
		"decider_type": d.DeciderType,
		"decider_id":   d.DeciderID,
		"role":         d.Role,
		"decision":     d.Decision,
	})
	actorType := activityActorTypeAgent
	actorID := d.DeciderID
	if d.DeciderType == models.DeciderTypeUser {
		actorType = activityActorTypeUser
		actorID = ""
	}
	s.activity.LogActivity(ctx, wsID, actorType, actorID,
		activityActionDecisionRecorded, activityTaskTargetType, d.TaskID, string(details))
}

// runReactivityForDecision queues the appropriate run after a
// decision lands. For changes_requested and rejected (synonyms), the
// assignee is woken with the comment passed through. For approved,
// when all approvers now have current approved decisions AND the task
// is in_review, the assignee is woken with task_ready_to_close.
//
// Best-effort — failures are logged, never propagated.
func (s *DashboardService) runReactivityForDecision(ctx context.Context, d *DecisionRecord) {
	if s.approvalQueuer == nil || d == nil {
		return
	}
	exec, err := s.repo.GetTaskExecutionFields(ctx, d.TaskID)
	if err != nil || exec == nil {
		return
	}
	if exec.AssigneeAgentProfileID == "" {
		return
	}

	runs := s.buildDecisionRuns(ctx, d, exec)
	if len(runs) == 0 {
		return
	}
	if err := s.approvalQueuer.QueueApprovalRuns(ctx, runs); err != nil {
		s.logger.Warn("queue approval runs failed",
			zap.String("task_id", d.TaskID), zap.Error(err))
	}
}

// buildDecisionRuns constructs the run list for a single
// decision. Returns nil when no run is appropriate.
func (s *DashboardService) buildDecisionRuns(
	ctx context.Context, d *DecisionRecord, exec *sqlite.TaskExecutionFields,
) []ApprovalRun {
	switch d.Decision {
	case models.DecisionChangesRequested, models.DecisionRejected:
		return []ApprovalRun{{
			AgentID:         exec.AssigneeAgentProfileID,
			Reason:          runTaskChangesRequested,
			TaskID:          d.TaskID,
			WorkspaceID:     exec.WorkspaceID,
			ActorID:         d.DeciderID,
			ActorType:       d.DeciderType,
			DecisionComment: d.Comment,
			IdempotencyKey:  decisionRunIdempotencyKey(d),
		}}
	case models.DecisionApproved:
		if !s.allApproversApproved(ctx, d.TaskID) {
			return nil
		}
		if !isReviewState(exec.State) {
			return nil
		}
		return []ApprovalRun{{
			AgentID:        exec.AssigneeAgentProfileID,
			Reason:         runTaskReadyToClose,
			TaskID:         d.TaskID,
			WorkspaceID:    exec.WorkspaceID,
			ActorID:        d.DeciderID,
			ActorType:      d.DeciderType,
			IdempotencyKey: decisionRunIdempotencyKey(d),
		}}
	}
	return nil
}

// decisionRunIdempotencyKey scopes an approval-flow wake to the durable
// decision that produced it. A task may enter review more than once, so the
// scheduler's default (reason, task, agent) key would suppress later rounds.
func decisionRunIdempotencyKey(d *DecisionRecord) string {
	if d == nil || d.ID == "" {
		return ""
	}
	return "decision:" + d.ID
}

// isReviewState returns true when a stored task state represents the
// in_review status. Accepts both the canonical DB value "REVIEW" and
// the lowercase form "in_review" (legacy fixtures and some test
// inserts use the latter directly).
func isReviewState(s string) bool {
	switch s {
	case stateInReview, statusInReviewLowercase, "review":
		return true
	}
	return false
}

// allApproversApproved returns true when every approver participant
// for the task has a current (non-superseded) approved decision. An
// empty approver list returns true (no gate to clear).
func (s *DashboardService) allApproversApproved(ctx context.Context, taskID string) bool {
	approvers, err := s.repo.ListTaskParticipants(ctx, taskID, models.ParticipantRoleApprover)
	if err != nil {
		return false
	}
	metadata, metaErr := s.repo.GetTaskMetadata(ctx, taskID)
	if metaErr != nil {
		return false
	}
	requiresHuman := taskRequiresHumanApproval(metadata)
	if len(approvers) == 0 && !requiresHuman {
		return true
	}
	if s.decisions == nil {
		return false
	}
	decisions, err := s.decisions.ListActiveTaskDecisions(ctx, taskID)
	if err != nil {
		return false
	}
	stepID, err := s.repo.GetTaskWorkflowStepID(ctx, taskID)
	if err != nil {
		return false
	}
	approvedBy := make(map[string]struct{}, len(decisions))
	for _, dec := range decisions {
		if dec.StepID == stepID && dec.Decision == models.DecisionApproved {
			approvedBy[dec.DeciderID] = struct{}{}
		}
	}
	if requiresHuman && !humanApprovalRecorded(decisions, stepID) {
		return false
	}
	for _, ap := range approvers {
		if _, ok := approvedBy[ap.AgentProfileID]; !ok {
			return false
		}
	}
	return true
}

// PendingApproversForCompletion returns the approvers, with display names,
// whose missing approval blocks the task from completing on stepID (empty
// means its current step). Consulted by the task service before a human move
// completes an Office task, so the destination step's template approvers
// count.
func (s *DashboardService) PendingApproversForCompletion(
	ctx context.Context, taskID, stepID string,
) ([]PendingApproverDTO, error) {
	pending, err := s.pendingApproversAtStep(ctx, taskID, stepID)
	if err != nil || len(pending) == 0 {
		return nil, err
	}
	return s.resolvePendingApprovers(ctx, pending), nil
}

// pendingApprovers returns the agent IDs of approvers without a
// current approved decision. An empty result means the gate is clear.
func (s *DashboardService) pendingApprovers(ctx context.Context, taskID string) ([]string, error) {
	return s.pendingApproversAtStep(ctx, taskID, "")
}

// pendingApproversAtStep is pendingApprovers with the task's seats read as if
// it stood at stepID; an empty stepID reads the current step.
func (s *DashboardService) pendingApproversAtStep(ctx context.Context, taskID, stepID string) ([]string, error) {
	approvers, err := s.repo.ListTaskParticipantsAtStep(ctx, taskID, stepID, models.ParticipantRoleApprover)
	if err != nil {
		return nil, err
	}
	metadata, metaErr := s.repo.GetTaskMetadata(ctx, taskID)
	if metaErr != nil {
		return nil, fmt.Errorf("read task approval policy: %w", metaErr)
	}
	requiresHuman := taskRequiresHumanApproval(metadata)
	if len(approvers) == 0 && !requiresHuman {
		return nil, nil
	}
	if s.decisions == nil {
		return nil, fmt.Errorf("%s", decisionStoreNotWiredErr)
	}
	if stepID == "" {
		stepID, err = s.repo.GetTaskWorkflowStepID(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("read task workflow step: %w", err)
		}
	}
	decisions, err := s.decisions.ListActiveTaskDecisions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	pending := completionpolicy.PendingApproverIDsAtStep(approvers, decisions, stepID)
	if requiresHuman && !humanApprovalRecorded(decisions, stepID) {
		pending = append(pending, humanApproverSentinel)
	}
	return pending, nil
}

// supersedeAndLog clears all active decisions for a task and emits an
// activity entry. Used by the rework / reopen paths in
// UpdateTaskStatus.
func (s *DashboardService) supersedeAndLog(ctx context.Context, taskID string) {
	if s.decisions == nil {
		return
	}
	if err := s.decisions.SupersedeTaskDecisions(ctx, taskID); err != nil {
		s.logger.Warn("supersede decisions failed",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if s.activity == nil {
		return
	}
	wsID, _ := s.repo.GetTaskWorkspaceID(ctx, taskID)
	details, _ := json.Marshal(map[string]string{"task_id": taskID})
	s.activity.LogActivity(ctx, wsID, activityActorTypeUser, "",
		activityActionDecisionsCleared, activityTaskTargetType, taskID, string(details))
}

// Run reason constants that mirror the scheduler package values.
// Duplicated here so the dashboard package doesn't import scheduler;
// the adapter passes these strings straight through to QueueRun.
const (
	runTaskReviewRequested  = "task_review_requested"
	runTaskChangesRequested = "task_changes_requested"
	runTaskReadyToClose     = "task_ready_to_close"
)

// resolveDeciderName returns a friendly display name for a decision's
// decider. For agents it goes through AgentReader; for users it
// returns "User" as a stable label. Empty string when no name can be
// resolved (the DTO renderer falls back to the raw ID).
func (s *DashboardService) resolveDeciderName(
	ctx context.Context, d *DecisionRecord,
) string {
	if d == nil {
		return ""
	}
	if d.DeciderType == models.DeciderTypeUser {
		return "User"
	}
	if s.agents == nil || d.DeciderID == "" {
		return ""
	}
	agent, err := s.agents.GetAgentInstance(ctx, d.DeciderID)
	if err != nil || agent == nil {
		return ""
	}
	return agent.Name
}

// PendingApproverIDs compares the canonical slate with active approvals.
func PendingApproverIDs(approvers []sqlite.Participant, decisions []*workflowmodels.WorkflowStepDecision) []string {
	return completionpolicy.PendingApproverIDs(approvers, decisions)
}

// ResolvePendingApproverNames resolves only display data after admission rollback.
func (s *DashboardService) ResolvePendingApproverNames(ctx context.Context, ids []string) []PendingApproverDTO {
	return s.resolvePendingApprovers(ctx, ids)
}
