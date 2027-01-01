import type { WorkflowStep } from "@/lib/types/http";
import { MOVE_EVENT_KEYS, stepMoves, type MoveEventKey } from "./workflow-step-rules";

/** One arrow between two steps. Triggers that share a destination share the arrow. */
export type FlowMove = { from: number; to: number; labelKeys: string[] };

/** A move that does not lead to the next step, with the row it is drawn on. */
export type FlowLane = FlowMove & { lane: number };

const EVENT_LABEL_KEYS: Record<Exclude<MoveEventKey, "on_turn_complete">, string> = {
  on_turn_start: "workflows:flowMessageSent",
  on_children_completed: "workflows:flowChildrenFinish",
  on_approval_resolved: "workflows:flowApprovalResolved",
  on_comment: "workflows:flowCommentAdded",
  on_blocker_resolved: "workflows:flowBlockerResolved",
  on_heartbeat: "workflows:flowTimer",
  on_budget_alert: "workflows:flowBudgetAlert",
  on_agent_error: "workflows:flowAgentFails",
  on_pr_merged: "workflows:flowPRMerged",
  on_pr_closed: "workflows:flowPRClosed",
};

function completionLabelKey(step: WorkflowStep): string {
  const policy = step.completion_conditions;
  if (policy?.required_ci) return "workflows:flowChecksPass";
  if (policy?.human_approval) return "workflows:flowApproved";
  if (policy?.state === "draft") return "workflows:flowPRDraft";
  if (policy?.state === "ready") return "workflows:flowPRReady";
  if (policy) return "workflows:flowPROpen";
  return step.auto_advance_requires_signal
    ? "workflows:flowAgentSignals"
    : "workflows:flowTurnEnds";
}

/** Lists the moves a workflow makes, leaving out moves without a valid destination. */
export function flowMoves(steps: WorkflowStep[]): FlowMove[] {
  const moves = new Map<string, FlowMove>();
  steps.forEach((step, from) => {
    for (const event of MOVE_EVENT_KEYS) {
      const labelKey =
        event === "on_turn_complete" ? completionLabelKey(step) : EVENT_LABEL_KEYS[event];
      for (const move of stepMoves(step, event)) {
        const to = destinationIndex(move, from, steps);
        if (to < 0 || to >= steps.length || to === from) continue;
        const key = `${from}:${to}`;
        const existing = moves.get(key);
        if (!existing) moves.set(key, { from, to, labelKeys: [labelKey] });
        else if (!existing.labelKeys.includes(labelKey)) existing.labelKeys.push(labelKey);
      }
    }
  });
  return [...moves.values()];
}

function destinationIndex(
  move: ReturnType<typeof stepMoves>[number],
  from: number,
  steps: WorkflowStep[],
): number {
  if (move.type === "move_to_next") return from + 1;
  if (move.type === "move_to_previous") return from - 1;
  return steps.findIndex((step) => step.id === move.step_id);
}

export function isForwardMove(move: FlowMove): boolean {
  return move.to === move.from + 1;
}

function lanesCollide(left: FlowMove, right: FlowMove): boolean {
  return (
    Math.min(left.from, left.to) <= Math.max(right.from, right.to) &&
    Math.min(right.from, right.to) <= Math.max(left.from, left.to)
  );
}

/** Places short moves nearest the cards and gives moves that share a card separate rows. */
export function flowLanes(moves: FlowMove[]): FlowLane[] {
  const placed: FlowLane[] = [];
  const bySpan = moves
    .filter((move) => !isForwardMove(move))
    .sort((left, right) => Math.abs(left.to - left.from) - Math.abs(right.to - right.from));
  for (const move of bySpan) {
    let lane = 0;
    while (placed.some((other) => other.lane === lane && lanesCollide(other, move))) lane += 1;
    placed.push({ ...move, lane });
  }
  return placed;
}
