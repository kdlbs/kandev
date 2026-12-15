import { describe, expect, it } from "vitest";
import { normalizeWorkflowMoveEntryOptions } from "./kanban-api";

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1, 001.2
describe("normalizeWorkflowMoveEntryOptions session overrides", () => {
  it("keeps explicit false tri-states and trims session fields", () => {
    expect(
      normalizeWorkflowMoveEntryOptions({
        agent_profile_id: " profile-qa ",
        model: " gpt-luna ",
        config_options: { " effort ": " low ", blank: " ", mode: "plan" },
        session_mode: " plan ",
        plan_mode: false,
        auto_start: false,
      }),
    ).toEqual({
      agent_profile_id: "profile-qa",
      model: "gpt-luna",
      config_options: { effort: "low" },
      session_mode: "plan",
      plan_mode: false,
      auto_start: false,
    });
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.3
  it("keeps set_as_original only with a model or option", () => {
    expect(normalizeWorkflowMoveEntryOptions({ model: "gpt-luna", set_as_original: true })).toEqual(
      {
        model: "gpt-luna",
        set_as_original: true,
      },
    );
    expect(normalizeWorkflowMoveEntryOptions({ set_as_original: true })).toBeUndefined();
  });

  it("drops blank session fields", () => {
    expect(
      normalizeWorkflowMoveEntryOptions({ agent_profile_id: " ", model: "", config_options: {} }),
    ).toBeUndefined();
  });
});
