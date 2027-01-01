import { describe, expect, it } from "vitest";
import { workflowId as toWorkflowId } from "@/lib/types/ids";
import { stepUpdatePayload } from "./workflow-step-equality";

describe("workflow step update payload", () => {
  it("preserves true and false workflow fallback veto values", () => {
    const enabled = Object.assign(
      {
        id: "step-1",
        workflow_id: toWorkflowId("wf-1"),
        name: "Review",
        position: 1,
        color: "blue",
        created_at: "",
        updated_at: "",
      },
      { disable_unclassified_fallback: true },
    );
    const disabled = Object.assign({}, enabled, { disable_unclassified_fallback: false });

    expect(stepUpdatePayload(enabled)).toMatchObject({ disable_unclassified_fallback: true });
    expect(stepUpdatePayload(disabled)).toMatchObject({ disable_unclassified_fallback: false });
  });

  it("includes completion conditions in the saved step payload", () => {
    const policy = {
      version: 1,
      state: "ready" as const,
      required_ci: true,
      resolved_threads: false,
      human_approval: true,
    };
    const step = Object.assign(
      {
        id: "step-1",
        workflow_id: toWorkflowId("wf-1"),
        name: "Review",
        position: 1,
        color: "blue",
        created_at: "",
        updated_at: "",
      },
      { completion_conditions: policy },
    );

    expect(stepUpdatePayload(step)).toMatchObject({ completion_conditions: policy });
  });

  it("includes early stop policy in the saved step payload", () => {
    const policy = { max_continues: 3, then: "initial_agent" as const };
    const step = Object.assign(
      {
        id: "step-1",
        workflow_id: toWorkflowId("wf-1"),
        name: "Review",
        position: 1,
        color: "blue",
        auto_advance_requires_signal: true,
        events: { on_turn_complete: [{ type: "move_to_next" as const }] },
        created_at: "",
        updated_at: "",
      },
      { early_stop: policy },
    );

    expect(stepUpdatePayload(step)).toMatchObject({ early_stop: policy });
  });

  it.each([
    ["turn-end step", { auto_advance_requires_signal: false }],
    ["complete-on-entry step", { complete_task_on_enter: true }],
    [
      "approval-only move",
      {
        events: {
          on_turn_complete: [
            { type: "move_to_next" as const, config: { requires_approval: true } },
          ],
        },
      },
    ],
  ])("clears early stop from the saved payload for an ineligible %s", (_name, overrides) => {
    const step = Object.assign(
      {
        id: "step-1",
        workflow_id: toWorkflowId("wf-1"),
        name: "Review",
        position: 1,
        color: "blue",
        auto_advance_requires_signal: true,
        events: { on_turn_complete: [{ type: "move_to_next" as const }] },
        early_stop: { max_continues: 3, then: "user" as const },
        created_at: "",
        updated_at: "",
      },
      overrides,
    );

    expect(stepUpdatePayload(step)).toMatchObject({ early_stop: null });
  });
});
