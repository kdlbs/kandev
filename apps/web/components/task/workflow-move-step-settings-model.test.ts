import { describe, expect, it } from "vitest";
import {
  EMPTY_STEP_SETTINGS,
  stepSettingsModelPatch,
  stepSettingsOverrideCount,
  stepSettingsPayload,
  stepSettingsToggleValue,
} from "./workflow-move-step-settings-model";

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4, 006.7
describe("step settings defaults", () => {
  it("clears an On/Off choice that equals the known default", () => {
    expect(stepSettingsToggleValue(true, { known: true, enabled: true })).toBeUndefined();
    expect(stepSettingsToggleValue(false, { known: true, enabled: true })).toBe(false);
    expect(stepSettingsToggleValue(true, { known: false, enabled: false })).toBe(true);
  });

  it("keeps only model and option values that differ from the default", () => {
    const fallback = { known: true, id: "opus", config_options: { effort: "high" } };
    expect(
      stepSettingsModelPatch({ model: "opus", config_options: { effort: "high" } }, fallback),
    ).toEqual({ model: "", configOptions: {} });
    expect(
      stepSettingsModelPatch({ model: "sonnet", config_options: { effort: "low" } }, fallback),
    ).toEqual({ model: "sonnet", configOptions: { effort: "low" } });
  });

  it("sends only the picker's values that differ from the baseline", () => {
    const modelBaseline = { known: true, id: "opus", config_options: { effort: "high" } };
    expect(
      stepSettingsPayload({
        ...EMPTY_STEP_SETTINGS,
        model: "opus",
        configOptions: { effort: "high" },
        modelBaseline,
      }),
    ).toEqual({});
    expect(
      stepSettingsPayload({
        ...EMPTY_STEP_SETTINGS,
        model: "opus",
        configOptions: { effort: "low" },
        modelBaseline,
      }),
    ).toEqual({ config_options: { effort: "low" } });
  });

  it("does not count Make this the original model as an override", () => {
    expect(
      stepSettingsOverrideCount({ ...EMPTY_STEP_SETTINGS, model: "sonnet", setAsOriginal: true }),
    ).toBe(1);
  });
});
