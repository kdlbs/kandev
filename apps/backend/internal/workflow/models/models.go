package models

import (
	"maps"
	"slices"
	"strings"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// OnEnterActionType represents the type of action to execute when entering a step.
type OnEnterActionType string

const (
	OnEnterEnablePlanMode    OnEnterActionType = "enable_plan_mode"
	OnEnterAutoStartAgent    OnEnterActionType = "auto_start_agent"
	OnEnterResetAgentContext OnEnterActionType = "reset_agent_context"
	// OnEnterSetSessionMode declares the agent's session permission mode (e.g.
	// "default", "acceptEdits") for a step on entry. The target mode is carried
	// in the action Config under the "mode" key. See issue #1183.
	OnEnterSetSessionMode OnEnterActionType = "set_session_mode"

	// Phase 2 (ADR-0004) — generic actions are also permitted on on_enter
	// so review/approval steps can clear decisions and fan out runs to
	// participants when the task arrives at the step.
	OnEnterClearDecisions             OnEnterActionType = "clear_decisions"
	OnEnterQueueRunForEachParticipant OnEnterActionType = "queue_run_for_each_participant"
	OnEnterQueueRun                   OnEnterActionType = "queue_run"

	// OnEnterEnsureParticipantSeat guarantees a decision-required seat exists
	// for the declared role somewhere in the task's workflow before the
	// generic fan-out queues a run for it (REQ-OFFICE-REVIEW-SEATS-001). The
	// role is carried in the action Config under the "role" key. A missing,
	// empty, or unrecognized role is a runtime condition the callback
	// reports and skips, not a build-time compile failure — configuration is
	// operator-editable and survives template changes.
	OnEnterEnsureParticipantSeat OnEnterActionType = "ensure_participant_seat"

	// OnEnterRunCodeReview starts a native code-review pass over the task's
	// changed files when it enters the step, so a review can sit between an
	// implement step and a human gate. The optional "agent_profile_id" config
	// key selects which profile's agent and model does the reviewing, which is
	// how a different model can review than implemented. A failed review does
	// not block the transition.
	OnEnterRunCodeReview OnEnterActionType = "run_code_review"
)

// ReviewAgentProfileConfigKey is the on_enter action config key naming the
// agent profile that should perform a run_code_review pass.
const ReviewAgentProfileConfigKey = "agent_profile_id"

// OnTurnStartActionType represents the type of action to execute when a user sends a message.
type OnTurnStartActionType string

const (
	OnTurnStartMoveToNext     OnTurnStartActionType = "move_to_next"
	OnTurnStartMoveToPrevious OnTurnStartActionType = "move_to_previous"
	OnTurnStartMoveToStep     OnTurnStartActionType = "move_to_step"
)

// OnTurnStartAction represents an action to execute when a user sends a message.
type OnTurnStartAction struct {
	Type   OnTurnStartActionType  `json:"type" yaml:"type"`
	Config map[string]interface{} `json:"config,omitempty" yaml:"config,omitempty"`
}

// OnTurnCompleteActionType represents the type of action to execute when an agent turn completes.
type OnTurnCompleteActionType string

const (
	OnTurnCompleteMoveToNext      OnTurnCompleteActionType = "move_to_next"
	OnTurnCompleteMoveToPrevious  OnTurnCompleteActionType = "move_to_previous"
	OnTurnCompleteMoveToStep      OnTurnCompleteActionType = "move_to_step"
	OnTurnCompleteDisablePlanMode OnTurnCompleteActionType = "disable_plan_mode"
)

// OnEnterAction represents an action to execute when entering a step.
type OnEnterAction struct {
	Type   OnEnterActionType      `json:"type" yaml:"type"`
	Config map[string]interface{} `json:"config,omitempty" yaml:"config,omitempty"`
}

// OnTurnCompleteAction represents an action to execute when an agent turn completes.
type OnTurnCompleteAction struct {
	Type   OnTurnCompleteActionType `json:"type" yaml:"type"`
	Config map[string]interface{}   `json:"config,omitempty" yaml:"config,omitempty"`
}

// OnExitActionType represents the type of action to execute when leaving a step.
type OnExitActionType string

const (
	OnExitDisablePlanMode OnExitActionType = "disable_plan_mode"
)

// OnExitAction represents an action to execute when leaving a step.
type OnExitAction struct {
	Type   OnExitActionType       `json:"type" yaml:"type"`
	Config map[string]interface{} `json:"config,omitempty" yaml:"config,omitempty"`
}

// GenericActionType represents the type of a Phase 2 (ADR-0004) action that
// can appear under any of the new event-driven triggers (on_comment,
// on_blocker_resolved, on_children_completed, on_approval_resolved,
// on_heartbeat, on_budget_alert, on_agent_error, on_pr_merged,
// on_pr_closed). Actions are compiled into
// the engine's typed Action structs by engine.CompileStep.
type GenericActionType string

const (
	// GenericActionMoveToNext transitions to the next workflow step.
	GenericActionMoveToNext GenericActionType = "move_to_next"
	// GenericActionMoveToPrevious transitions to the previous workflow step.
	GenericActionMoveToPrevious GenericActionType = "move_to_previous"
	// GenericActionMoveToStep transitions to a configured workflow step.
	GenericActionMoveToStep GenericActionType = "move_to_step"
	// GenericActionAutoStartAgent starts the step's agent.
	GenericActionAutoStartAgent GenericActionType = "auto_start_agent"
	// GenericActionQueueRun queues a run on a target task/agent.
	GenericActionQueueRun GenericActionType = "queue_run"
	// GenericActionClearDecisions clears recorded decisions for the
	// (task, step) pair. Typically used by a Review step's on_enter to
	// start fresh after a rejection round.
	GenericActionClearDecisions GenericActionType = "clear_decisions"
	// GenericActionQueueRunForEachParticipant fans out queue_run over
	// every participant of the step matching a configured role.
	GenericActionQueueRunForEachParticipant GenericActionType = "queue_run_for_each_participant"
)

// GenericAction is the persisted shape of a Phase 2 action used in the
// new event-driven triggers. Config carries the action-specific parameters
// (target, task_id, reason, payload, role, …) interpreted by
// engine.CompileStep.
type GenericAction struct {
	Type   GenericActionType      `json:"type" yaml:"type"`
	Config map[string]interface{} `json:"config,omitempty" yaml:"config,omitempty"`
}

// StepEvents contains event-driven actions for a workflow step.
//
// The four kanban-era triggers (OnEnter, OnTurnStart, OnTurnComplete, OnExit)
// keep their typed action slices for backwards compatibility. The Phase 2
// (ADR-0004) triggers all use GenericAction so new action kinds can be added
// without further model changes — engine.CompileStep is the single point of
// translation into typed engine.Action structs.
type StepEvents struct {
	OnEnter        []OnEnterAction        `json:"on_enter,omitempty" yaml:"on_enter,omitempty"`
	OnTurnStart    []OnTurnStartAction    `json:"on_turn_start,omitempty" yaml:"on_turn_start,omitempty"`
	OnTurnComplete []OnTurnCompleteAction `json:"on_turn_complete,omitempty" yaml:"on_turn_complete,omitempty"`
	OnExit         []OnExitAction         `json:"on_exit,omitempty" yaml:"on_exit,omitempty"`

	// Phase 2 (ADR-0004) — new event-driven triggers. Empty slices keep
	// today's kanban behaviour; the engine simply finds no actions for the
	// trigger and exits.
	OnComment           []GenericAction `json:"on_comment,omitempty" yaml:"on_comment,omitempty"`
	OnBlockerResolved   []GenericAction `json:"on_blocker_resolved,omitempty" yaml:"on_blocker_resolved,omitempty"`
	OnChildrenCompleted []GenericAction `json:"on_children_completed,omitempty" yaml:"on_children_completed,omitempty"`
	OnApprovalResolved  []GenericAction `json:"on_approval_resolved,omitempty" yaml:"on_approval_resolved,omitempty"`
	OnHeartbeat         []GenericAction `json:"on_heartbeat,omitempty" yaml:"on_heartbeat,omitempty"`
	OnBudgetAlert       []GenericAction `json:"on_budget_alert,omitempty" yaml:"on_budget_alert,omitempty"`
	OnAgentError        []GenericAction `json:"on_agent_error,omitempty" yaml:"on_agent_error,omitempty"`
	// OnPRMerged runs when every pull request linked to the task is merged.
	// OnPRClosed runs when a linked pull request is closed without merging.
	// Both are raised by the PR poller, never by an agent turn.
	OnPRMerged []GenericAction `json:"on_pr_merged,omitempty" yaml:"on_pr_merged,omitempty"`
	OnPRClosed []GenericAction `json:"on_pr_closed,omitempty" yaml:"on_pr_closed,omitempty"`
}

// ReviewStatus represents the review state of a session
type ReviewStatus string

const (
	ReviewStatusPending          ReviewStatus = "pending"
	ReviewStatusChangesRequested ReviewStatus = "changes_requested"
	ReviewStatusApproved         ReviewStatus = "approved"
)

// WorkflowTemplate represents a pre-defined workflow type that workflows can adopt
type WorkflowTemplate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsSystem    bool   `json:"is_system"`
	// Hidden marks templates that produce hidden workflow instances
	// (excluded from management UI and pickers). Used by system-only flows.
	// Not persisted to DB; sourced from the embedded YAML at load time.
	Hidden    bool             `json:"hidden,omitempty"`
	Steps     []StepDefinition `json:"steps"` // JSON stored
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// StepDefinition represents a step in a workflow template (stored as JSON in WorkflowTemplate)
type StepDefinition struct {
	ID                          string                                       `json:"id"`
	Name                        string                                       `json:"name"`
	Position                    int                                          `json:"position"`
	Color                       string                                       `json:"color"`
	Prompt                      string                                       `json:"prompt,omitempty"`
	Events                      StepEvents                                   `json:"events"`
	AllowManualMove             bool                                         `json:"allow_manual_move"`
	IsStartStep                 bool                                         `json:"is_start_step"`
	ShowInCommandPanel          bool                                         `json:"show_in_command_panel"`
	AutoArchiveAfterHours       int                                          `json:"auto_archive_after_hours,omitempty"`
	AgentProfileID              string                                       `json:"agent_profile_id,omitempty" yaml:"agent_profile_id,omitempty"`
	ProfileSessionStartPolicy   taskmodels.WorkflowProfileSessionStartPolicy `json:"profile_session_start_policy,omitempty" yaml:"profile_session_start_policy,omitempty"`
	ProfileSessionEndPolicy     taskmodels.WorkflowProfileSessionEndPolicy   `json:"profile_session_end_policy,omitempty" yaml:"profile_session_end_policy,omitempty"`
	DisableUnclassifiedFallback bool                                         `json:"disable_unclassified_fallback,omitempty" yaml:"disable_unclassified_fallback,omitempty"`
	SessionTarget               *WorkflowSessionTarget                       `json:"session_target,omitempty" yaml:"session_target,omitempty"`
	WIPLimit                    int                                          `json:"wip_limit,omitempty" yaml:"wip_limit,omitempty"`
	PullFromStepID              string                                       `json:"pull_from_step_id,omitempty" yaml:"pull_from_step_id,omitempty"`
	// StageType mirrors WorkflowStep.StageType for templates so the office
	// default + coordination workflows can declare their step nature
	// ("work", "review", "approval", "custom", "hold") in YAML.
	StageType StageType `json:"stage_type,omitempty"`
	// AutoAdvanceRequiresSignal gates on_turn_complete transitions on an
	// explicit `step_complete_kandev` MCP signal from the agent (ADR 0015).
	AutoAdvanceRequiresSignal bool `json:"auto_advance_requires_signal,omitempty" yaml:"auto_advance_requires_signal,omitempty"`
	// CancelTriggersTurnComplete allows an explicit user cancellation to run
	// this step's ordinary on_turn_complete actions.
	CancelTriggersTurnComplete bool `json:"cancel_triggers_turn_complete,omitempty" yaml:"cancel_triggers_turn_complete,omitempty"`
	// CompleteTaskOnEnter marks the final step as completing its task on entry.
	CompleteTaskOnEnter bool `json:"complete_task_on_enter" yaml:"complete_task_on_enter"`
}

// WorkflowStep represents a step in a workflow
type WorkflowStep struct {
	ID                          string                                       `json:"id"`
	WorkflowID                  string                                       `json:"workflow_id"`
	Name                        string                                       `json:"name"`
	Position                    int                                          `json:"position"`
	Color                       string                                       `json:"color"`
	Prompt                      string                                       `json:"prompt,omitempty"`
	Events                      StepEvents                                   `json:"events"`
	AllowManualMove             bool                                         `json:"allow_manual_move"`
	IsStartStep                 bool                                         `json:"is_start_step"`
	ShowInCommandPanel          bool                                         `json:"show_in_command_panel"`
	AutoArchiveAfterHours       int                                          `json:"auto_archive_after_hours,omitempty"`
	AgentProfileID              string                                       `json:"agent_profile_id,omitempty"`
	ProfileSessionStartPolicy   taskmodels.WorkflowProfileSessionStartPolicy `json:"profile_session_start_policy,omitempty"`
	ProfileSessionEndPolicy     taskmodels.WorkflowProfileSessionEndPolicy   `json:"profile_session_end_policy,omitempty"`
	DisableUnclassifiedFallback bool                                         `json:"disable_unclassified_fallback"`
	SessionTarget               *WorkflowSessionTarget                       `json:"session_target,omitempty"`
	WIPLimit                    int                                          `json:"wip_limit,omitempty"`
	PullFromStepID              string                                       `json:"pull_from_step_id,omitempty"`
	// StageType is a Phase 2 (ADR-0004) statement of the step's nature
	// ("work", "review", "approval", "custom", "hold"). The execution engine
	// does not branch on it; the frontend reads it to choose presentation.
	// Stored as TEXT in workflow_steps.stage_type, defaulting to "custom" so
	// existing rows remain unchanged.
	StageType StageType `json:"stage_type,omitempty"`
	// AutoAdvanceRequiresSignal gates on_turn_complete transitions on an
	// explicit `step_complete_kandev` MCP signal from the agent (ADR 0015).
	// When true, bare turn-end does NOT trigger the step's transition
	// actions; instead the orchestrator waits for the agent (or a manual
	// UI fallback) to write the pending-signal bag on TaskSession.Metadata.
	AutoAdvanceRequiresSignal bool `json:"auto_advance_requires_signal"`
	// CancelTriggersTurnComplete allows an explicit user cancellation to run
	// this step's ordinary on_turn_complete actions.
	CancelTriggersTurnComplete bool `json:"cancel_triggers_turn_complete"`
	// CompleteTaskOnEnter marks the final step as completing its task on entry.
	CompleteTaskOnEnter bool `json:"complete_task_on_enter"`
	// OrderRevision is bumped by ReorderStepTasks (AC-TASKS-KANBAN-TASK-
	// REORDERING-001.25/.37) each time this step's task order changes. A
	// consumer that records the value it last saw can reject a WS event
	// carrying a revision no greater than that.
	OrderRevision int64     `json:"order_revision"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	// entryOverride is set only on a transient step copy built for one move
	// entry. It is unexported so it is never persisted, published, exported,
	// or returned by the API.
	entryOverride *StepEntryOverride
}

// EntryOverride returns the one-shot move overrides carried by a transient
// step copy, or nil for a durable step.
func (s *WorkflowStep) EntryOverride() *StepEntryOverride {
	if s == nil {
		return nil
	}
	return s.entryOverride
}

// SetEntryOverride attaches one-shot move overrides to a transient step copy.
func (s *WorkflowStep) SetEntryOverride(override *StepEntryOverride) {
	s.entryOverride = override
}

// StepEntryOverride carries one-shot move session overrides on a transient
// step copy. Profile reports that AgentProfileID came from the move rather
// than from the durable step, so it outranks the task's workflow agent
// replacement. Model and ConfigOptions are applied to the recipient session
// before the entry prompt.
type StepEntryOverride struct {
	Profile       bool
	Model         string
	ConfigOptions map[string]string
	// NoAutoStart forbids every agent start for this entry, including the
	// implicit launch that follows a profile switch.
	NoAutoStart bool
	// ForcedAutoStart reports that the move turned agent start on for this
	// entry.
	ForcedAutoStart bool
	// PlanModeOff turns plan mode off for this entry, including plan mode the
	// session carries from an earlier step or the chat.
	PlanModeOff bool
	// SetAsOriginal makes Model and ConfigOptions the original session's
	// recorded original configuration once they apply.
	SetAsOriginal bool
}

// TurnsOffPlanMode reports whether the entry explicitly turned plan mode off.
func (o *StepEntryOverride) TurnsOffPlanMode() bool {
	return o != nil && o.PlanModeOff
}

// SuppressesAutoStart reports whether the entry explicitly turned off agent start.
func (o *StepEntryOverride) SuppressesAutoStart() bool {
	return o != nil && o.NoAutoStart
}

// HasSessionConfig reports whether the override carries a model or agent
// option to apply to the recipient session.
func (o *StepEntryOverride) HasSessionConfig() bool {
	return o != nil && (o.Model != "" || len(o.ConfigOptions) > 0)
}

// HasOnEnterAction checks if the step has a specific on_enter action type.
func (s *WorkflowStep) HasOnEnterAction(actionType OnEnterActionType) bool {
	for _, action := range s.Events.OnEnter {
		if action.Type == actionType {
			return true
		}
	}
	return false
}

// SelectAutoStartStep returns the first step by position whose on_enter carries
// auto_start_agent, or nil when no step automates. It is the destination for a
// task that is starting an agent immediately: `is_start_step` says where tasks
// are parked, which is not necessarily a step configured to run anything.
func SelectAutoStartStep(steps []*WorkflowStep) *WorkflowStep {
	var best *WorkflowStep
	for _, step := range steps {
		if step == nil || !step.HasOnEnterAction(OnEnterAutoStartAgent) {
			continue
		}
		if best == nil || step.Position < best.Position {
			best = step
		}
	}
	return best
}

// SelectStartStep returns the step marked is_start_step, falling back to the
// first step by position. Nil only when there are no steps.
func SelectStartStep(steps []*WorkflowStep) *WorkflowStep {
	var firstByPosition *WorkflowStep
	for _, step := range steps {
		if step == nil {
			continue
		}
		if step.IsStartStep {
			return step
		}
		if firstByPosition == nil || step.Position < firstByPosition.Position {
			firstByPosition = step
		}
	}
	return firstByPosition
}

// HasOnTurnStartAction checks if the step has any on_turn_start actions.
func (s *WorkflowStep) HasOnTurnStartAction() bool {
	return len(s.Events.OnTurnStart) > 0
}

// HasOnTurnCompleteAction checks if the step has a specific on_turn_complete action type.
func (s *WorkflowStep) HasOnTurnCompleteAction(actionType OnTurnCompleteActionType) bool {
	for _, action := range s.Events.OnTurnComplete {
		if action.Type == actionType {
			return true
		}
	}
	return false
}

// AdvancesOnTurnComplete reports whether the step's on_turn_complete actions
// include a move the workflow engine runs: move_to_next, move_to_previous, or
// move_to_step with a non-empty step_id that differs from this step, not
// marked requires_approval. An unconditional self-target is selected by the
// engine and blocks later actions, but does not transition. A guarded
// self-target can fall through when its guard is not satisfied. The engine
// skips a move_to_step without a step_id and does not run a requires_approval
// move on turn completion; disable_plan_mode never moves the task. A move
// behind a wait_for_quorum guard counts, because the guard can be satisfied
// later.
func (s *WorkflowStep) AdvancesOnTurnComplete() bool {
	for _, action := range s.Events.OnTurnComplete {
		if requiresApproval, _ := action.Config["requires_approval"].(bool); requiresApproval {
			continue
		}
		switch action.Type {
		case OnTurnCompleteMoveToNext, OnTurnCompleteMoveToPrevious:
			return true
		case OnTurnCompleteMoveToStep:
			stepID, _ := action.Config["step_id"].(string)
			if stepID == "" {
				continue
			}
			if stepID != s.ID {
				return true
			}
			if !hasOnTurnCompleteQuorumGuard(action.Config) {
				return false
			}
		}
	}
	return false
}

func hasOnTurnCompleteQuorumGuard(config map[string]any) bool {
	guard, ok := config["wait_for_quorum"].(map[string]any)
	if !ok {
		condition, ok := config["if"].(map[string]any)
		if !ok {
			return false
		}
		guard, ok = condition["wait_for_quorum"].(map[string]any)
		if !ok {
			return false
		}
	}
	role, _ := guard["role"].(string)
	threshold, _ := guard["threshold"].(string)
	return role != "" && threshold != ""
}

// RemapStepID returns the mapped workflow-step ID when id references a template
// step alias; otherwise it returns id unchanged.
func RemapStepID(id string, idMap map[string]string) string {
	if id == "" {
		return ""
	}
	if mapped, ok := idMap[id]; ok {
		return mapped
	}
	return id
}

// StepTransitionTrigger represents how a session moved between steps
type StepTransitionTrigger string

const (
	StepTransitionTriggerManual       StepTransitionTrigger = "manual"
	StepTransitionTriggerAutoComplete StepTransitionTrigger = "auto_complete"
	StepTransitionTriggerApproval     StepTransitionTrigger = "approval"
	// StepTransitionTriggerTurnStart identifies an automatic transition caused
	// by the on_turn_start workflow event.
	StepTransitionTriggerTurnStart StepTransitionTrigger = "on_turn_start"
	// StepTransitionTriggerChildrenCompleted identifies an automatic transition
	// caused by the on_children_completed workflow event.
	StepTransitionTriggerChildrenCompleted StepTransitionTrigger = "on_children_completed"
	StepTransitionTriggerTaskUpdate        StepTransitionTrigger = "task_update"
	StepTransitionTriggerQueuePromotion    StepTransitionTrigger = "queue_promotion"
	// StepTransitionTriggerPluginMove identifies a transition caused by a
	// plugin's MoveTask RPC call.
	StepTransitionTriggerPluginMove StepTransitionTrigger = "plugin_move"
	// StepTransitionTriggerAgentError identifies an automatic transition
	// caused by the on_agent_error workflow event, distinguishing a recovery
	// move from a routine auto_complete one.
	StepTransitionTriggerAgentError StepTransitionTrigger = "on_agent_error"
	// StepTransitionTriggerPRMerged identifies an automatic transition caused
	// by the on_pr_merged workflow event. No agent turn is involved.
	StepTransitionTriggerPRMerged StepTransitionTrigger = "on_pr_merged"
	// StepTransitionTriggerPRClosed identifies an automatic transition caused
	// by the on_pr_closed workflow event. No agent turn is involved.
	StepTransitionTriggerPRClosed StepTransitionTrigger = "on_pr_closed"
)

// StepTransitionActor identifies the source of a move. Human identity is
// taken only from authenticated HTTP or WebSocket boundaries. Agent and
// system moves do not inherit the owner's user identity.
type StepTransitionActor string

const (
	StepTransitionActorHuman  StepTransitionActor = "human"
	StepTransitionActorAgent  StepTransitionActor = "agent"
	StepTransitionActorSystem StepTransitionActor = "system"
)

// SessionStepHistory represents an audit trail entry for session step transitions
type SessionStepHistory struct {
	ID         int64                  `json:"id"`
	SessionID  string                 `json:"session_id"`
	FromStepID *string                `json:"from_step_id,omitempty"`
	ToStepID   string                 `json:"to_step_id"`
	Trigger    StepTransitionTrigger  `json:"trigger"`
	ActorID    *string                `json:"actor_id,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt  time.Time              `json:"created_at"`
}

// StepEventReferences are the IDs a step's event actions name, and that
// something else dereferences later: a move_to_step action names the step to
// transition to, a queue_run action names the task to queue work on. Both are
// caller-supplied through the step-write API and both are read by the engine,
// which runs on the event bus with no request identity of its own — so the
// write is the only place they can be checked against a caller.
//
// Every trigger that RemapStepEvents rewrites must also be collected here.
type StepEventReferences struct {
	// StepIDs are move_to_step targets.
	StepIDs []string
	// TaskIDs are queue_run targets, excluding the "this" sentinel and the
	// empty default, which both mean "the task the trigger fired on".
	TaskIDs []string
}

// CollectStepEventReferences gathers every step and task ID named by a step's
// event actions.
func CollectStepEventReferences(events StepEvents) StepEventReferences {
	var refs StepEventReferences
	for _, a := range events.OnEnter {
		if a.Type == OnEnterQueueRun {
			refs.addTask(a.Config)
		}
	}
	for _, a := range events.OnTurnStart {
		if a.Type == OnTurnStartMoveToStep {
			refs.addStep(a.Config)
		}
	}
	for _, a := range events.OnTurnComplete {
		if a.Type == OnTurnCompleteMoveToStep {
			refs.addStep(a.Config)
		}
	}
	for _, actions := range events.genericActionLists() {
		for _, a := range *actions {
			switch a.Type {
			case GenericActionMoveToStep:
				refs.addStep(a.Config)
			case GenericActionQueueRun:
				refs.addTask(a.Config)
			}
		}
	}
	return refs
}

func (events *StepEvents) genericActionLists() []*[]GenericAction {
	return []*[]GenericAction{
		&events.OnComment, &events.OnBlockerResolved, &events.OnChildrenCompleted,
		&events.OnApprovalResolved, &events.OnHeartbeat, &events.OnBudgetAlert, &events.OnAgentError,
		&events.OnPRMerged, &events.OnPRClosed,
	}
}

// OmitStepEventTaskTargets copies events without queue actions targeting the given tasks.
func OmitStepEventTaskTargets(events StepEvents, omittedIDs map[string]struct{}) StepEvents {
	omit := func(config map[string]any) bool {
		_, found := omittedIDs[configID(config, "task_id")]
		return found
	}
	events.OnEnter = slices.DeleteFunc(slices.Clone(events.OnEnter), func(action OnEnterAction) bool {
		return action.Type == OnEnterQueueRun && omit(action.Config)
	})
	for _, actions := range events.genericActionLists() {
		*actions = slices.DeleteFunc(slices.Clone(*actions), func(action GenericAction) bool {
			return action.Type == GenericActionQueueRun && omit(action.Config)
		})
	}
	return events
}

func (r *StepEventReferences) addStep(config map[string]any) {
	if id := configID(config, "step_id"); id != "" {
		r.StepIDs = append(r.StepIDs, id)
	}
}

// addTask skips the sentinels the engine resolves to the current task
// (internal/workflow/engine.resolveTaskID), which name no task at all.
func (r *StepEventReferences) addTask(config map[string]any) {
	if id := configID(config, "task_id"); id != "" && id != QueueRunTaskIDThis {
		r.TaskIDs = append(r.TaskIDs, id)
	}
}

// QueueRunTaskIDThis mirrors engine.TaskIDThis. The constant is repeated
// rather than imported because the engine imports this package.
const QueueRunTaskIDThis = "this"

func configID(config map[string]any, key string) string {
	if config == nil {
		return ""
	}
	value, _ := config[key].(string)
	return strings.TrimSpace(value)
}

// RemapStepEvents returns a copy of events with all step_id references
// in move_to_step actions replaced using the provided ID mapping.
func RemapStepEvents(events StepEvents, idMap map[string]string) StepEvents {
	result := StepEvents{}
	result.OnEnter = append(result.OnEnter, events.OnEnter...)
	for _, a := range events.OnTurnStart {
		if a.Type == OnTurnStartMoveToStep {
			a.Config = remapActionStepID(a.Config, idMap)
		}
		result.OnTurnStart = append(result.OnTurnStart, a)
	}
	for _, a := range events.OnTurnComplete {
		if a.Type == OnTurnCompleteMoveToStep {
			a.Config = remapActionStepID(a.Config, idMap)
		}
		result.OnTurnComplete = append(result.OnTurnComplete, a)
	}
	result.OnExit = append(result.OnExit, events.OnExit...)
	result.OnComment = remapGenericStepEvents(events.OnComment, idMap)
	result.OnBlockerResolved = remapGenericStepEvents(events.OnBlockerResolved, idMap)
	result.OnChildrenCompleted = remapGenericStepEvents(events.OnChildrenCompleted, idMap)
	result.OnApprovalResolved = remapGenericStepEvents(events.OnApprovalResolved, idMap)
	result.OnHeartbeat = remapGenericStepEvents(events.OnHeartbeat, idMap)
	result.OnBudgetAlert = remapGenericStepEvents(events.OnBudgetAlert, idMap)
	result.OnAgentError = remapGenericStepEvents(events.OnAgentError, idMap)
	result.OnPRMerged = remapGenericStepEvents(events.OnPRMerged, idMap)
	result.OnPRClosed = remapGenericStepEvents(events.OnPRClosed, idMap)
	return result
}

func remapGenericStepEvents(actions []GenericAction, idMap map[string]string) []GenericAction {
	result := make([]GenericAction, 0, len(actions))
	for _, action := range actions {
		if action.Type == GenericActionMoveToStep {
			action.Config = remapActionStepID(action.Config, idMap)
		}
		result = append(result, action)
	}
	return result
}

func remapActionStepID(config map[string]any, idMap map[string]string) map[string]any {
	if config == nil {
		return nil
	}
	stepID, ok := config["step_id"].(string)
	if !ok {
		return config
	}
	newID, found := idMap[stepID]
	if !found {
		return config
	}
	cfg := make(map[string]any, len(config))
	maps.Copy(cfg, config)
	cfg["step_id"] = newID
	return cfg
}
