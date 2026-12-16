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

  it("drops blank session fields", () => {
    expect(
      normalizeWorkflowMoveEntryOptions({ agent_profile_id: " ", model: "", config_options: {} }),
    ).toBeUndefined();
  });
});
