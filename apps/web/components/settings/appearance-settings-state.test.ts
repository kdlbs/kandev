import { describe, expect, it } from "vitest";
import { defaultState } from "@/lib/state/default-state";
import {
  appearanceRevision,
  buildAppearanceUserSettingsPatch,
  createAppearanceSavedState,
  rebaseAppearanceDraft,
} from "./appearance-settings-state";

// Existing contributor contract, extended to the new enum value without new save logic.
// @covers AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-003.2
describe("Threads appearance draft", () => {
  const saved = createAppearanceSavedState("dark", "flat", true, defaultState.userSettings);
  it("only patches the explicit choice when selected", () => {
    const draft = { ...saved, startupPage: "threads" as const };
    expect(buildAppearanceUserSettingsPatch(draft, saved)).toEqual({ startup_page: "threads" });
    expect(appearanceRevision(draft)).not.toBe(appearanceRevision(saved));
    expect(saved.startupPage).toBe("task_overview");
  });
  it("preserves saved Threads through unrelated changes and an unchanged save", () => {
    const threads = { ...saved, startupPage: "threads" as const };
    expect(buildAppearanceUserSettingsPatch(threads, threads)).toEqual({});
    expect(
      buildAppearanceUserSettingsPatch({ ...threads, appStatusBarEnabled: true }, threads),
    ).toEqual({ app_status_bar_enabled: true });
  });
  it("rebases clean fields while retaining a pending Threads choice", () => {
    const next = { ...saved, appStatusBarEnabled: true };
    expect(rebaseAppearanceDraft({ ...saved, startupPage: "threads" }, saved, next)).toEqual({
      ...next,
      startupPage: "threads",
    });
    expect(rebaseAppearanceDraft(saved, saved, { ...next, startupPage: "threads" })).toEqual({
      ...next,
      startupPage: "threads",
    });
  });
});

// @covers AC-UI-SIDEBAR-HOVER-002.1, AC-UI-SIDEBAR-HOVER-002.2, AC-UI-SIDEBAR-HOVER-002.3
it("saves hover false and zero independently and rebases clean fields", () => {
  const saved = createAppearanceSavedState("dark", "flat", true, defaultState.userSettings);
  expect(saved).toMatchObject({ sidebarHoverEnabled: true, sidebarHoverDelayMs: "500" });
  const draft = { ...saved, sidebarHoverEnabled: false, sidebarHoverDelayMs: "0" };
  expect(buildAppearanceUserSettingsPatch(draft, saved)).toEqual({
    sidebar_hover_enabled: false,
    sidebar_hover_delay_ms: 0,
  });
  expect(appearanceRevision(draft)).not.toBe(appearanceRevision(saved));
  const remote = { ...saved, sidebarHoverDelayMs: "1200", appStatusBarEnabled: true };
  expect(rebaseAppearanceDraft(draft, saved, remote)).toEqual({
    ...draft,
    appStatusBarEnabled: true,
  });
  expect(rebaseAppearanceDraft(saved, saved, remote)).toEqual(remote);
});

it.each(["", "-1", "5001", "0.5", "abc"])("rejects invalid delay draft %s", (value) => {
  const saved = createAppearanceSavedState("dark", "flat", true, defaultState.userSettings);
  expect(() =>
    buildAppearanceUserSettingsPatch({ ...saved, sidebarHoverDelayMs: value }, saved),
  ).toThrow();
});

// @covers AC-UI-CHAT-MOTION-002.2
it("tracks local chat motion edits through revision and save rebasing", () => {
  const saved = {
    ...createAppearanceSavedState("dark", "flat", true, defaultState.userSettings),
    chatAnimationsEnabled: true,
  };
  const draft = { ...saved, chatAnimationsEnabled: false };
  expect(appearanceRevision(draft)).not.toBe(appearanceRevision(saved));
  expect(buildAppearanceUserSettingsPatch(draft, saved)).toEqual({});
  expect(rebaseAppearanceDraft(draft, saved, saved)).toEqual(draft);
});

it("saves metric labels as text and keeps an edit across a reload of equal values", () => {
  const saved = createAppearanceSavedState("dark", "flat", true, defaultState.userSettings);
  const reloaded = { ...saved, labels: { ...saved.labels } };
  expect(buildAppearanceUserSettingsPatch(reloaded, saved)).toEqual({});
  const labels = { cpu: "CPU", memory: "", disk: "D" };
  const draft = { ...saved, labels };
  expect(buildAppearanceUserSettingsPatch(draft, saved)).toEqual({
    system_metrics_display: { labels },
  });
  expect(rebaseAppearanceDraft(draft, saved, reloaded).labels).toBe(labels);
  expect(rebaseAppearanceDraft(saved, saved, draft).labels).toBe(labels);
});

// @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.6
it("migrates legacy Compact and saves indicator, rings and details trigger", () => {
  const legacyUser = {
    ...defaultState.userSettings,
    systemMetricsDisplay: { showInTopbar: true, simplified: true },
  };
  const legacy = createAppearanceSavedState("dark", "flat", true, legacyUser);
  expect(legacy).toMatchObject({
    indicator: "icons",
    rings: false,
    values: true,
    sessionDetailsTrigger: "click",
  });
  const draft = {
    ...legacy,
    indicator: "none" as const,
    rings: true,
    sessionDetailsTrigger: "hover" as const,
    collectAllSessions: false,
  };
  expect(buildAppearanceUserSettingsPatch(draft, legacy)).toEqual({
    system_metrics_display: {
      indicator: "none",
      rings: true,
      session_details_trigger: "hover",
      collect_all_sessions: false,
    },
  });
  const next = { ...legacy, appStatusBarEnabled: true };
  expect(rebaseAppearanceDraft(draft, legacy, next)).toEqual({
    ...draft,
    appStatusBarEnabled: true,
  });
  expect(appearanceRevision(draft)).not.toBe(appearanceRevision(legacy));
});

// @covers AC-PLATFORM-RESOURCES-003.5
it("saves the values preference independently and rebases it", () => {
  const saved = createAppearanceSavedState("dark", "flat", true, defaultState.userSettings);
  expect(saved.values).toBe(true);
  const draft = { ...saved, indicator: "none" as const, rings: true, values: false };
  expect(buildAppearanceUserSettingsPatch(draft, saved)).toEqual({
    system_metrics_display: { indicator: "none", values: false },
  });
  expect(appearanceRevision(draft)).not.toBe(appearanceRevision(saved));
  const remote = { ...saved, appStatusBarEnabled: true };
  expect(rebaseAppearanceDraft(draft, saved, remote)).toEqual({
    ...draft,
    appStatusBarEnabled: true,
  });
});
