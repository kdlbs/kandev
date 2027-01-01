import { expect, it } from "vitest";
import type { WorkflowStep } from "@/lib/types/http";
import { flowLanes, flowMoves } from "./workflow-step-flow";
import { completionPolicyForPreset } from "./workflow-step-rules";

const next = [{ type: "move_to_next" as const }];
const to = (step_id: string) => [{ type: "move_to_step" as const, config: { step_id } }];

function workflow(...steps: Partial<WorkflowStep>[]): WorkflowStep[] {
  return steps.map((step, position) => ({ id: String(position), position, ...step })) as never;
}

it("labels each arrow with what triggers it", () => {
  const moves = flowMoves(
    workflow(
      { events: { on_turn_start: next } },
      { events: { on_turn_complete: next }, auto_advance_requires_signal: true },
      {
        events: { on_turn_complete: next },
        completion_conditions: completionPolicyForPreset("ready_with_ci"),
      },
      { events: { on_pr_closed: next, on_pr_merged: next } },
      {},
    ),
  );
  expect(moves.map((move) => move.labelKeys)).toEqual([
    ["workflows:flowMessageSent"],
    ["workflows:flowAgentSignals"],
    ["workflows:flowChecksPass"],
    ["workflows:flowPRMerged", "workflows:flowPRClosed"],
  ]);
});

it("leaves out moves that cannot reach another step", () => {
  const steps = workflow(
    { events: { on_turn_start: [{ type: "move_to_previous" }], on_pr_merged: to("gone") } },
    { events: { on_turn_start: to("1"), on_turn_complete: next } },
  );
  expect(flowMoves(steps)).toEqual([]);
});

it("draws moves on separate rows when they touch the same step", () => {
  const lanes = flowLanes(
    flowMoves(
      workflow(
        {},
        { events: { on_pr_closed: to("4") } },
        { events: { on_turn_start: to("1") } },
        { events: { on_turn_complete: next, on_turn_start: to("2") } },
        {},
        { events: { on_turn_start: to("4") } },
      ),
    ),
  );
  expect(lanes.map(({ from, to: target, lane }) => [from, target, lane])).toEqual([
    [2, 1, 0],
    [3, 2, 1],
    [5, 4, 0],
    [1, 4, 2],
  ]);
});
