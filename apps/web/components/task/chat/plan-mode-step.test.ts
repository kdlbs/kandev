import { describe, expect, it } from "vitest";
import { stepPlanModeApplies } from "./plan-mode-step";

const planStep = { id: "step-plan", events: { on_enter: [{ type: "enable_plan_mode" }] } };
const buildStep = { id: "step-build", events: { on_enter: [{ type: "auto_start_agent" }] } };

describe("stepPlanModeApplies", () => {
  it("applies when the step enables plan mode", () => {
    expect(stepPlanModeApplies(planStep, undefined)).toBe(true);
  });

  it("applies when a move turned plan mode on for this step", () => {
    expect(stepPlanModeApplies(buildStep, { plan_mode_step_id: "step-build" })).toBe(true);
  });

  it("does not apply when plan mode was turned on for another step", () => {
    expect(stepPlanModeApplies(buildStep, { plan_mode_step_id: "step-plan" })).toBe(false);
    expect(stepPlanModeApplies(buildStep, { plan_mode_step_id: "" })).toBe(false);
    expect(stepPlanModeApplies(undefined, { plan_mode_step_id: "step-build" })).toBe(false);
  });
});
