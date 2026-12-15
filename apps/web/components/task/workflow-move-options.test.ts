import { describe, expect, it } from "vitest";
import { workflowMoveOptionsPayload } from "./workflow-move-options";
import { EMPTY_STEP_SETTINGS } from "./workflow-move-step-settings-model";

describe("workflowMoveOptionsPayload", () => {
  it("trims values and omits empty overrides", () => {
    expect(
      workflowMoveOptionsPayload({
        resetContext: true,
        instructions: "  create the PR ready for review  ",
        skipStepPrompt: true,
      }),
    ).toEqual({
      reset_context: true,
      instructions: "create the PR ready for review",
      skip_step_prompt: true,
    });
  });

  it("returns undefined for a destination-only move", () => {
    expect(
      workflowMoveOptionsPayload({
        resetContext: false,
        instructions: "",
        skipStepPrompt: false,
      }),
    ).toBeUndefined();
  });
});

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
describe("workflowMoveOptionsPayload step settings", () => {
  const base = { resetContext: false, instructions: "", skipStepPrompt: false };

  it("omits every step default", () => {
    expect(
      workflowMoveOptionsPayload({ ...base, stepSettings: EMPTY_STEP_SETTINGS }),
    ).toBeUndefined();
  });

  it("sends selected overrides including explicit off", () => {
    expect(
      workflowMoveOptionsPayload({
        ...base,
        stepSettings: {
          agentProfileId: "profile-qa",
          model: "gpt-luna",
          configOptions: { effort: "low" },
          sessionMode: "",
          planMode: false,
          autoStart: true,
          setAsOriginal: true,
        },
      }),
    ).toEqual({
      agent_profile_id: "profile-qa",
      model: "gpt-luna",
      config_options: { effort: "low" },
      plan_mode: false,
      auto_start: true,
      set_as_original: true,
    });
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.3
  it("drops Make this the original model without a model change", () => {
    expect(
      workflowMoveOptionsPayload({
        ...base,
        stepSettings: { ...EMPTY_STEP_SETTINGS, setAsOriginal: true },
      }),
    ).toBeUndefined();
  });
});
