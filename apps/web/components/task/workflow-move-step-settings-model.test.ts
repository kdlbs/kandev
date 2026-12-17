import { describe, expect, it } from "vitest";
import {
  EMPTY_STEP_SETTINGS,
  stepSettingsChangedFields,
  stepSettingsModelPatch,
  stepSettingsOverrideCount,
  stepSettingsPayload,
  stepSettingsRebased,
  stepSettingsToggleValue,
  stepSettingsTogglesAtDefault,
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

  it("clears On/Off choices that a later default change made equal to the default", () => {
    const on = { known: true, enabled: true };
    const off = { known: true, enabled: false };
    const draft = { ...EMPTY_STEP_SETTINGS, planMode: false, autoStart: true };
    expect(stepSettingsTogglesAtDefault(draft, { plan_mode: on, auto_start: on })).toEqual({
      autoStart: undefined,
    });
    expect(stepSettingsTogglesAtDefault(draft, { plan_mode: off, auto_start: off })).toEqual({
      planMode: undefined,
    });
    expect(stepSettingsTogglesAtDefault(draft, { plan_mode: on, auto_start: off })).toBeNull();
    expect(
      stepSettingsTogglesAtDefault(draft, {
        plan_mode: { known: false, enabled: false },
        auto_start: { known: false, enabled: true },
      }),
    ).toBeNull();
    expect(stepSettingsTogglesAtDefault(draft, undefined)).toBeNull();
    expect(stepSettingsOverrideCount(draft)).toBe(2);
  });
});

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
describe("changed step settings", () => {
  it("lists each changed control once, with the model and its options as one", () => {
    const draft = {
      ...EMPTY_STEP_SETTINGS,
      agentProfileId: "profile-qa",
      model: "sonnet",
      configOptions: { effort: "low" },
      autoStart: false,
    };
    expect(stepSettingsChangedFields(draft)).toEqual(["profile", "model", "autoStart"]);
    expect(stepSettingsOverrideCount(draft)).toBe(3);
    expect(
      stepSettingsChangedFields({ ...EMPTY_STEP_SETTINGS, sessionMode: "plan", planMode: true }),
    ).toEqual(["mode", "planMode"]);
    expect(stepSettingsChangedFields(EMPTY_STEP_SETTINGS)).toEqual([]);
  });
});

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4, 006.7, 006.9
describe("step settings after the defaults change", () => {
  const profileA = { known: true, id: "fast", mode: "mode1", config_options: { effort: "low" } };
  const profileB = { known: true, id: "smart", mode: "mode2", config_options: { effort: "high" } };
  const defaultsFor = (model: typeof profileA) => ({
    model,
    plan_mode: { known: true, enabled: false },
    auto_start: { known: true, enabled: true },
  });
  const editedOnA = {
    ...EMPTY_STEP_SETTINGS,
    agentProfileId: "profile-b",
    model: "fast",
    configOptions: { effort: "high" },
    sessionMode: "mode2",
    modelBaseline: profileA,
  };

  it("drops choices the new recipient already uses and rebases the model", () => {
    const patch = stepSettingsRebased(editedOnA, defaultsFor(profileB));
    const next = { ...editedOnA, ...patch };
    expect(next).toMatchObject({
      model: "",
      configOptions: {},
      sessionMode: "",
      modelBaseline: profileB,
    });
    expect(stepSettingsOverrideCount(next)).toBe(1);
    expect(stepSettingsPayload(next)).toEqual({ agent_profile_id: "profile-b" });
  });

  it("keeps explicit differences from the new defaults", () => {
    const edited = { ...editedOnA, configOptions: { effort: "max" }, sessionMode: "mode3" };
    const next = { ...edited, ...stepSettingsRebased(edited, defaultsFor(profileB)) };
    expect(stepSettingsPayload(next)).toEqual({
      agent_profile_id: "profile-b",
      config_options: { effort: "max" },
      session_mode: "mode3",
    });
  });

  it("does not turn an untouched value of the old defaults into a change", () => {
    const untouched = { ...editedOnA, configOptions: { effort: "low" }, sessionMode: "" };
    const next = { ...untouched, ...stepSettingsRebased(untouched, defaultsFor(profileB)) };
    expect(stepSettingsPayload(next)).toEqual({ agent_profile_id: "profile-b" });
  });

  it("settles once the draft matches the current defaults", () => {
    const next = { ...editedOnA, ...stepSettingsRebased(editedOnA, defaultsFor(profileB)) };
    expect(stepSettingsRebased(next, defaultsFor(profileB))).toBeNull();
    expect(stepSettingsRebased(editedOnA, undefined)).toBeNull();
  });
});
