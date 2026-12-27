import { describe, expect, it } from "vitest";
import { setEventMove } from "./workflow-step-rules";
import type { WorkflowStep } from "@/lib/types/http";
import { workflowId as toWorkflowId } from "@/lib/types/ids";
import {
  getEventTransitionTargetStepId,
  getEventTransitionType,
} from "./workflow-pipeline-editor-helpers";
const STEP_ID = "accept-step";
const DONE_STEP_ID = "done-step";
const MOVE_TO_STEP = "move_to_step";

function step(overrides: Partial<WorkflowStep> = {}): WorkflowStep {
  return {
    id: STEP_ID,
    workflow_id: toWorkflowId("workflow-1"),
    name: "Acceptance",
    position: 1,
    color: "bg-yellow-500",
    events: {},
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

describe("event transition helpers", () => {
  it("reads the PR merged transition and its target step", () => {
    const current = step({
      events: { on_pr_merged: [{ type: MOVE_TO_STEP, config: { step_id: DONE_STEP_ID } }] },
    });

    expect(getEventTransitionType(current, "on_pr_merged")).toBe(MOVE_TO_STEP);
    expect(getEventTransitionTargetStepId(current, "on_pr_merged")).toBe(DONE_STEP_ID);
    expect(getEventTransitionType(current, "on_pr_closed")).toBe("none");
    expect(getEventTransitionTargetStepId(current, "on_pr_closed")).toBe("");
  });
});

it("changes a PR destination without removing sibling events or unrelated actions", () => {
  const events = {
    on_children_completed: [{ type: "move_to_next" as const }],
    on_pr_merged: [{ type: "auto_start_agent" as const }],
  };
  const moved = setEventMove(events, "on_pr_merged", {
    type: "move_to_step",
    step_id: DONE_STEP_ID,
  });
  expect(moved.on_pr_merged).toEqual([
    ...events.on_pr_merged,
    { type: MOVE_TO_STEP, config: { step_id: DONE_STEP_ID } },
  ]);
  expect(setEventMove(moved, "on_pr_merged", null)).toEqual(events);
});
