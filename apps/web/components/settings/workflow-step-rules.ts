import type { WorkflowStep, WorkflowCompletionConditions } from "@/lib/types/http";
import type { StepEvents } from "@/lib/types/workflow-actions";

export type CompletionPreset = "open" | "draft" | "ready" | "ready_with_ci";
export type StepMoveType = "move_to_next" | "move_to_previous" | "move_to_step";
export type StepMove = { type: StepMoveType; step_id?: string };
export type MoveEventKey =
  | "on_turn_start"
  | "on_turn_complete"
  | "on_children_completed"
  | "on_approval_resolved"
  | "on_comment"
  | "on_blocker_resolved"
  | "on_heartbeat"
  | "on_budget_alert"
  | "on_agent_error"
  | "on_pr_merged"
  | "on_pr_closed";

export type CompletionPolicyConflict =
  | "terminal_step"
  | "complete_on_entry"
  | "missing_turn_complete_move"
  | "pr_merged_move"
  | "pr_closed_move"
  | "turn_start_move"
  | "children_completed_move"
  | "approval_resolved_move"
  | "comment_move"
  | "blocker_resolved_move"
  | "heartbeat_move"
  | "budget_alert_move"
  | "agent_error_move";

type MoveAction = {
  type: StepMoveType;
  config?: Record<string, unknown>;
};

const MOVE_TYPES = new Set<StepMoveType>(["move_to_next", "move_to_previous", "move_to_step"]);

export const MOVE_EVENT_KEYS: MoveEventKey[] = [
  "on_turn_start",
  "on_turn_complete",
  "on_children_completed",
  "on_approval_resolved",
  "on_comment",
  "on_blocker_resolved",
  "on_heartbeat",
  "on_budget_alert",
  "on_agent_error",
  "on_pr_merged",
  "on_pr_closed",
];

function isMoveAction(action: unknown): action is MoveAction {
  if (!action || typeof action !== "object") return false;
  return MOVE_TYPES.has((action as { type?: StepMoveType }).type as StepMoveType);
}

export function hasCompletionMove(step: WorkflowStep) {
  return step.events?.on_turn_complete?.some(isMoveAction) ?? false;
}

/** Mirrors WorkflowStep.AdvancesOnTurnComplete for early-stop policy validation. */
export function advancesOnTurnComplete(step: WorkflowStep) {
  for (const action of step.events?.on_turn_complete ?? []) {
    if (!isMoveAction(action) || action.config?.requires_approval === true) continue;
    if (action.type === "move_to_next" || action.type === "move_to_previous") return true;
    if (action.type !== "move_to_step") continue;
    const target = action.config?.step_id;
    if (typeof target !== "string" || target.length === 0) continue;
    if (target !== step.id) return true;
    if (!guardedMove(action.config)) return false;
  }
  return false;
}

export function canEnableEarlyStop(step: WorkflowStep) {
  return (
    step.auto_advance_requires_signal === true &&
    step.complete_task_on_enter !== true &&
    advancesOnTurnComplete(step)
  );
}

function guardedMove(config?: Record<string, unknown>) {
  const condition = config?.if as Record<string, unknown> | undefined;
  const topLevelGuard = asRecord(config?.wait_for_quorum);
  const guard = topLevelGuard ?? asRecord(condition?.wait_for_quorum);
  return Boolean(
    typeof guard?.role === "string" &&
    guard.role &&
    typeof guard.threshold === "string" &&
    guard.threshold,
  );
}

export function signalMoveEligible(step: WorkflowStep, steps: WorkflowStep[]) {
  for (const action of step.events?.on_turn_complete ?? []) {
    if (!isEligibleCompletionMove(action)) continue;
    if (action.type === "move_to_step" && !hasExplicitMoveTarget(action.config)) continue;
    if (completionMoveTargetExists(action, step, steps)) return true;
    if (!guardedMove(action.config)) return false;
  }
  return false;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function hasExplicitMoveTarget(config?: Record<string, unknown>) {
  return typeof config?.step_id === "string" && config.step_id.length > 0;
}

function isEligibleCompletionMove(action: unknown): action is MoveAction {
  return isMoveAction(action) && action.config?.requires_approval !== true;
}

function completionMoveTargetExists(action: MoveAction, step: WorkflowStep, steps: WorkflowStep[]) {
  switch (action.type) {
    case "move_to_next":
      return steps.some((candidate) => candidate.position > step.position);
    case "move_to_previous":
      return steps.some((candidate) => candidate.position < step.position);
    case "move_to_step": {
      const target = action.config?.step_id;
      return Boolean(
        target && target !== step.id && steps.some((candidate) => candidate.id === target),
      );
    }
  }
}

/** Lists the moves an event makes, in the order the workflow evaluates them. */
export function stepMoves(step: WorkflowStep, eventKey: MoveEventKey): StepMove[] {
  return ((step.events?.[eventKey] ?? []) as unknown[]).filter(isMoveAction).map((action) => {
    const target = action.config?.step_id;
    return typeof target === "string"
      ? { type: action.type, step_id: target }
      : { type: action.type };
  });
}

/** Hands a move and its guard options from one event to another. */
export function changeMoveEvent(
  events: StepEvents,
  from: MoveEventKey,
  to: MoveEventKey,
): StepEvents {
  const actions = (events[from] ?? []) as unknown[];
  const move = actions.find(isMoveAction);
  if (!move) return events;
  return {
    ...events,
    [from]: actions.filter((action) => action !== move),
    [to]: [...((events[to] ?? []) as unknown[]), move],
  } as StepEvents;
}

export function completionPolicyForPreset(preset: CompletionPreset): WorkflowCompletionConditions {
  return {
    version: 1,
    state: preset === "open" || preset === "draft" ? preset : "ready",
    required_ci: preset === "ready_with_ci",
    resolved_threads: false,
    human_approval: false,
  };
}

/** Returns the reason a persisted policy cannot run on the effective step. */
export function completionPolicyConflict(
  step: Pick<WorkflowStep, "events" | "complete_task_on_enter" | "completion_conditions">,
  isFinalStep: boolean,
): CompletionPolicyConflict | null {
  if (!step.completion_conditions) return null;
  if (isFinalStep) return "terminal_step";
  if (step.complete_task_on_enter) return "complete_on_entry";

  const events = step.events ?? {};
  const turnCompleteMoves = (events.on_turn_complete ?? []).filter(isMoveAction);
  if (turnCompleteMoves.length === 0) return "missing_turn_complete_move";
  if ((events.on_pr_merged ?? []).some(isMoveAction)) return "pr_merged_move";
  if ((events.on_pr_closed ?? []).some(isMoveAction)) return "pr_closed_move";

  const conflictByEvent: Partial<Record<MoveEventKey, CompletionPolicyConflict>> = {
    on_turn_start: "turn_start_move",
    on_children_completed: "children_completed_move",
    on_approval_resolved: "approval_resolved_move",
    on_comment: "comment_move",
    on_blocker_resolved: "blocker_resolved_move",
    on_heartbeat: "heartbeat_move",
    on_budget_alert: "budget_alert_move",
    on_agent_error: "agent_error_move",
  };
  const conflictingEvent = MOVE_EVENT_KEYS.find(
    (eventKey) => eventKey !== "on_turn_complete" && (events[eventKey] ?? []).some(isMoveAction),
  );
  return conflictingEvent ? (conflictByEvent[conflictingEvent] ?? null) : null;
}

/** Updates only this event's move action, retaining its position and guard options. */
export function setEventMove(
  events: StepEvents,
  eventKey: MoveEventKey,
  move: StepMove | null,
): StepEvents {
  const actions = (events[eventKey] ?? []) as unknown[];
  const moveIndex = actions.findIndex(isMoveAction);
  if (!move) {
    return {
      ...events,
      [eventKey]: actions.filter((_, index) => index !== moveIndex),
    } as StepEvents;
  }

  const previous = moveIndex >= 0 ? (actions[moveIndex] as MoveAction) : undefined;
  const { step_id: _stepId, ...preservedConfig } = previous?.config ?? {};
  const config = {
    ...preservedConfig,
    ...(move.type === "move_to_step" && move.step_id ? { step_id: move.step_id } : {}),
  };
  const replacement: MoveAction = {
    type: move.type,
    ...(Object.keys(config).length > 0 ? { config } : {}),
  };
  const nextActions = actions.slice();
  if (moveIndex >= 0) nextActions[moveIndex] = replacement;
  else nextActions.push(replacement);
  return { ...events, [eventKey]: nextActions } as StepEvents;
}
