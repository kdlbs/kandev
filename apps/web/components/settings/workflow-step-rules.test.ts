import { describe, expect, it } from "vitest";
import type { WorkflowStep } from "@/lib/types/http";
import { workflowId } from "@/lib/types/ids";
import {
  completionPolicyConflict,
  transitionLabelKey,
  completionPolicyForPreset,
  setEventMove,
  type CompletionPreset,
} from "./workflow-step-rules";

const workflow = workflowId("workflow-1");

function makeStep(overrides: Partial<WorkflowStep> = {}): WorkflowStep {
  return {
    id: "step-1",
    workflow_id: workflow,
    name: "Working",
    position: 0,
    color: "bg-blue-500",
    events: {},
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

describe("completion condition presets", () => {
  it.each<[CompletionPreset, object]>([
    [
      "open",
      {
        version: 1,
        state: "open",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
    ],
    [
      "draft",
      {
        version: 1,
        state: "draft",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
    ],
    [
      "ready",
      {
        version: 1,
        state: "ready",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
    ],
    [
      "ready_with_ci",
      {
        version: 1,
        state: "ready",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
    ],
  ])("maps the %s choice to only its documented policy", (preset, expected) => {
    expect(completionPolicyForPreset(preset)).toEqual(expected);
  });
});

describe("completion policy eligibility", () => {
  const readyPolicy = completionPolicyForPreset("ready");
  const turnMove = { on_turn_complete: [{ type: "move_to_next" as const }] };

  it("allows a nonterminal turn-complete move when other events do not move", () => {
    expect(
      completionPolicyConflict(
        makeStep({
          events: {
            ...turnMove,
            on_pr_closed: [{ type: "queue_run", config: { reason: "cleanup" } }],
          },
          completion_conditions: readyPolicy,
        }),
        false,
      ),
    ).toBeNull();
  });

  it.each([
    ["terminal step", { events: turnMove }, true, "terminal_step"],
    ["without a turn-complete move", { events: {} }, false, "missing_turn_complete_move"],
    [
      "a turn-start move",
      { events: { ...turnMove, on_turn_start: [{ type: "move_to_next" as const }] } },
      false,
      "turn_start_move",
    ],
    [
      "a PR-merged move",
      { events: { ...turnMove, on_pr_merged: [{ type: "move_to_next" as const }] } },
      false,
      "pr_merged_move",
    ],
    [
      "a PR-closed move",
      { events: { ...turnMove, on_pr_closed: [{ type: "move_to_previous" as const }] } },
      false,
      "pr_closed_move",
    ],
    [
      "completion on entry",
      { events: turnMove, complete_task_on_enter: true },
      false,
      "complete_on_entry",
    ],
  ] as const)(
    "keeps a loaded policy visible for repair when %s",
    (_label, fields, isFinal, expected) => {
      expect(
        completionPolicyConflict(
          makeStep({ ...fields, completion_conditions: readyPolicy } as Partial<WorkflowStep>),
          isFinal,
        ),
      ).toBe(expected);
    },
  );
});

describe("event move updates", () => {
  it("replaces one event's move while preserving other actions, event options, and guard metadata", () => {
    const events = {
      on_turn_complete: [
        { type: "disable_plan_mode" as const },
        {
          type: "move_to_step" as const,
          config: {
            step_id: "old-target",
            requires_approval: true,
            if: { wait_for_quorum: { role: "reviewer", threshold: "all_approve" } },
          },
        },
      ],
      on_pr_merged: [{ type: "queue_run" as const, config: { reason: "release" } }],
    };

    expect(
      setEventMove(events, "on_turn_complete", { type: "move_to_step", step_id: "new-target" }),
    ).toEqual({
      on_turn_complete: [
        { type: "disable_plan_mode" },
        {
          type: "move_to_step",
          config: {
            step_id: "new-target",
            requires_approval: true,
            if: { wait_for_quorum: { role: "reviewer", threshold: "all_approve" } },
          },
        },
      ],
      on_pr_merged: [{ type: "queue_run", config: { reason: "release" } }],
    });
  });

  it("removes only the selected event's move and keeps an explicit policy reset separate", () => {
    const step = makeStep({
      events: {
        on_turn_complete: [{ type: "move_to_next" }, { type: "disable_plan_mode" }],
        on_pr_closed: [{ type: "move_to_previous" }],
      },
      completion_conditions: completionPolicyForPreset("ready_with_ci"),
    });

    const events = setEventMove(step.events ?? {}, "on_turn_complete", null);
    expect(events.on_turn_complete).toEqual([{ type: "disable_plan_mode" }]);
    expect(events.on_pr_closed).toEqual([{ type: "move_to_previous" }]);
    expect(step.completion_conditions?.required_ci).toBe(true);
  });
});

it("summarizes the actual event, signal and verification behind moves", () => {
  const next = [{ type: "move_to_next" as const }];
  const completion = { on_turn_complete: next };
  expect(transitionLabelKey(makeStep())).toBe("workflows:transitionManual");
  expect(transitionLabelKey(makeStep({ events: { on_turn_start: next } }))).toBe(
    "workflows:transitionStart",
  );
  expect(transitionLabelKey(makeStep({ events: { on_pr_closed: next, on_pr_merged: next } }))).toBe(
    "workflows:transitionPRFinished",
  );
  expect(
    transitionLabelKey(makeStep({ events: completion, auto_advance_requires_signal: true })),
  ).toBe("workflows:transitionSignal");
  expect(
    transitionLabelKey(
      makeStep({
        events: completion,
        completion_conditions: completionPolicyForPreset("ready_with_ci"),
      }),
    ),
  ).toBe("workflows:transitionCI");
});
