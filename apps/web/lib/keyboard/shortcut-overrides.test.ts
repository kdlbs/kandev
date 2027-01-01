import { describe, it, expect } from "vitest";
import { SHORTCUTS } from "./constants";
import {
  CONFIGURABLE_SHORTCUTS,
  UNBOUND_SHORTCUT,
  getShortcut,
  isUnboundShortcut,
  resolveAllShortcuts,
  type ConfigurableShortcutId,
} from "./shortcut-overrides";

describe("CONFIGURABLE_SHORTCUTS", () => {
  it("contains all expected shortcut IDs", () => {
    const ids = Object.keys(CONFIGURABLE_SHORTCUTS);
    expect(ids).toContain("SEARCH");
    expect(ids).toContain("FILE_SEARCH");
    expect(ids).toContain("CONTENT_SEARCH");
    expect(ids).toContain("QUICK_CHAT");
    expect(ids).toContain("BOTTOM_TERMINAL");
    expect(ids).toContain("TOGGLE_SIDEBAR");
    expect(ids).toContain("COMMAND_PANEL");
    expect(ids).toContain("NEW_TASK");
    expect(ids).toContain("FOCUS_INPUT");
    expect(ids).toContain("FOCUS_PASSTHROUGH_INPUT");
    expect(ids).toContain("TOGGLE_PLAN_MODE");
    expect(ids).toContain("TASK_SWITCHER");
    expect(ids).toContain("TASK_SWITCHER_REVERSE");
    expect(ids).toContain("REVERSE_SEARCH");
    expect(ids).toContain("OPEN_TASK_PR");
    expect(ids).toContain("WORKSPACE_PICKER");
    expect(ids).toContain("PALETTE_TASK_ACTIONS");
    expect(ids).toContain("QUICK_TERMINAL");
    expect(ids).toContain("TASK_MANAGER");
    expect(ids).toContain("SEND_NOW");
    expect(ids).toHaveLength(20);
  });

  it("each entry has a catalog key and default matching SHORTCUTS", () => {
    for (const entry of Object.values(CONFIGURABLE_SHORTCUTS)) {
      expect(entry.labelKey).toMatch(/^settings:shortcut/);
    }
    expect(CONFIGURABLE_SHORTCUTS.CONTENT_SEARCH.default).toBe(SHORTCUTS.CONTENT_SEARCH);
    expect(CONFIGURABLE_SHORTCUTS.BOTTOM_TERMINAL.default).toBe(SHORTCUTS.BOTTOM_TERMINAL);
    expect(CONFIGURABLE_SHORTCUTS.TOGGLE_SIDEBAR.default).toBe(UNBOUND_SHORTCUT);
    expect(CONFIGURABLE_SHORTCUTS.COMMAND_PANEL.default).toBe(SHORTCUTS.COMMAND_PANEL);
    expect(CONFIGURABLE_SHORTCUTS.NEW_TASK.default).toBe(SHORTCUTS.NEW_TASK);
    expect(CONFIGURABLE_SHORTCUTS.FOCUS_INPUT.default).toBe(SHORTCUTS.FOCUS_INPUT);
    expect(CONFIGURABLE_SHORTCUTS.FOCUS_PASSTHROUGH_INPUT.default).toBe(
      SHORTCUTS.FOCUS_PASSTHROUGH_INPUT,
    );
    expect(CONFIGURABLE_SHORTCUTS.TOGGLE_PLAN_MODE.default).toBe(SHORTCUTS.TOGGLE_PLAN_MODE);
    expect(CONFIGURABLE_SHORTCUTS.TASK_SWITCHER.default).toBe(SHORTCUTS.TASK_SWITCHER);
    expect(CONFIGURABLE_SHORTCUTS.TASK_SWITCHER_REVERSE.default).toBe(
      SHORTCUTS.TASK_SWITCHER_REVERSE,
    );
    expect(CONFIGURABLE_SHORTCUTS.REVERSE_SEARCH.default).toBe(SHORTCUTS.REVERSE_SEARCH);
    expect(CONFIGURABLE_SHORTCUTS.OPEN_TASK_PR.default).toBe(SHORTCUTS.OPEN_TASK_PR);
    expect(CONFIGURABLE_SHORTCUTS.WORKSPACE_PICKER.default).toBe(SHORTCUTS.WORKSPACE_PICKER);
    expect(CONFIGURABLE_SHORTCUTS.TASK_MANAGER.default).toBe(SHORTCUTS.TASK_MANAGER);
    expect(CONFIGURABLE_SHORTCUTS.SEND_NOW.default).toBe(SHORTCUTS.SEND_NOW);
    expect(SHORTCUTS.TASK_MANAGER).toEqual({
      key: "Escape",
      modifiers: { ctrlOrCmd: true, shift: true },
    });
  });
});

describe("getShortcut", () => {
  it("returns default when no overrides provided", () => {
    expect(getShortcut("BOTTOM_TERMINAL")).toBe(SHORTCUTS.BOTTOM_TERMINAL);
    expect(getShortcut("QUICK_TERMINAL")).toBe(UNBOUND_SHORTCUT);
    expect(getShortcut("TOGGLE_SIDEBAR")).toBe(UNBOUND_SHORTCUT);
  });

  it("returns default when override does not contain the ID", () => {
    expect(getShortcut("BOTTOM_TERMINAL", {})).toBe(SHORTCUTS.BOTTOM_TERMINAL);
  });

  it("returns override when present", () => {
    const override = { key: "t", modifiers: { ctrlOrCmd: true, shift: true } };
    const result = getShortcut("BOTTOM_TERMINAL", { BOTTOM_TERMINAL: override });
    expect(result).toEqual(override);
  });

  it("does not affect other shortcuts when one is overridden", () => {
    const overrides = { BOTTOM_TERMINAL: { key: "x", modifiers: { ctrlOrCmd: true } } };
    expect(getShortcut("TOGGLE_SIDEBAR", overrides)).toBe(UNBOUND_SHORTCUT);
  });
});

describe("isUnboundShortcut", () => {
  it("returns true for the sentinel and null/undefined", () => {
    expect(isUnboundShortcut(UNBOUND_SHORTCUT)).toBe(true);
    expect(isUnboundShortcut(null)).toBe(true);
    expect(isUnboundShortcut(undefined)).toBe(true);
  });

  it("returns false for a real shortcut", () => {
    expect(isUnboundShortcut(SHORTCUTS.BOTTOM_TERMINAL)).toBe(false);
  });
});

describe("resolveAllShortcuts", () => {
  it("returns all defaults when no overrides provided", () => {
    const result = resolveAllShortcuts();
    const ids = Object.keys(CONFIGURABLE_SHORTCUTS) as ConfigurableShortcutId[];
    for (const id of ids) {
      expect(result[id]).toBe(CONFIGURABLE_SHORTCUTS[id].default);
    }
  });

  it("applies overrides while keeping other defaults", () => {
    const override = { key: "m", modifiers: { alt: true } };
    const result = resolveAllShortcuts({ TOGGLE_SIDEBAR: override });
    expect(result.TOGGLE_SIDEBAR).toEqual(override);
    expect(result.BOTTOM_TERMINAL).toBe(SHORTCUTS.BOTTOM_TERMINAL);
    expect(result.SEARCH).toBe(SHORTCUTS.SEARCH);
    expect(result.TASK_SWITCHER).toBe(SHORTCUTS.TASK_SWITCHER);
  });
});

// @covers AC-PLATFORM-RESOURCES-004.2
it("resolves a remapped or cleared Task Manager shortcut", () => {
  expect(getShortcut("TASK_MANAGER")).toEqual({
    key: "Escape",
    modifiers: { ctrlOrCmd: true, shift: true },
  });
  const remap = { key: "m", modifiers: { alt: true } };
  expect(getShortcut("TASK_MANAGER", { TASK_MANAGER: remap })).toEqual(remap);
  expect(isUnboundShortcut(getShortcut("TASK_MANAGER", { TASK_MANAGER: { key: "" } }))).toBe(true);
});

// @covers AC-TASKS-PALETTE-ACTIONS-002.2
it("accepts independent modified action keys and rejects unsafe restored values", () => {
  const resolve = (key: string, modifiers?: Record<string, boolean>) =>
    getShortcut("PALETTE_TASK_ACTIONS", { PALETTE_TASK_ACTIONS: { key, modifiers } });
  expect(getShortcut("PALETTE_TASK_ACTIONS", { SEARCH: { key: "r" } })).toBe(SHORTCUTS.SEARCH);
  expect(resolve("f", { alt: true })).toEqual({ key: "f", modifiers: { alt: true } });
  expect(isUnboundShortcut(resolve(""))).toBe(true);
  expect(isUnboundShortcut(resolve(JSON.parse("42"), { ctrl: true }))).toBe(true);
  for (const key of ["a", "Enter", "Escape", "Tab", "ArrowDown", "Backspace"]) {
    expect(isUnboundShortcut(resolve(key, { shift: true }))).toBe(true);
  }
  expect(isUnboundShortcut(resolve("Enter", { ctrlOrCmd: true }))).toBe(true);
});

// @covers AC-UI-QUICK-TERMINAL-004.1
it("keeps Quick Terminal unbound for unsafe restored shortcuts", () => {
  const resolve = (key: string, modifiers?: Record<string, boolean>) =>
    getShortcut("QUICK_TERMINAL", { QUICK_TERMINAL: { key, modifiers } });

  expect(resolve("y", { ctrlOrCmd: true, shift: true })).toEqual({
    key: "y",
    modifiers: { ctrlOrCmd: true, shift: true },
  });
  expect(isUnboundShortcut(resolve("t"))).toBe(true);
  expect(isUnboundShortcut(resolve("Tab"))).toBe(true);
  expect(isUnboundShortcut(resolve("Tab", { ctrlOrCmd: true }))).toBe(true);
});

it("keeps Send now unbound when a restored shortcut could fire while typing", () => {
  expect(isUnboundShortcut(getShortcut("SEND_NOW", { SEND_NOW: { key: "s" } }))).toBe(true);
  expect(
    isUnboundShortcut(
      getShortcut("SEND_NOW", { SEND_NOW: { key: "s", modifiers: { shift: true } } }),
    ),
  ).toBe(true);
  expect(
    isUnboundShortcut(
      getShortcut("SEND_NOW", { SEND_NOW: { key: "s", modifiers: { alt: true } } }),
    ),
  ).toBe(true);
  expect(getShortcut("SEND_NOW", { SEND_NOW: { key: "Enter", modifiers: { alt: true } } })).toEqual(
    { key: "Enter", modifiers: { alt: true } },
  );
  expect(
    getShortcut("SEND_NOW", { SEND_NOW: { key: "s", modifiers: { ctrlOrCmd: true } } }),
  ).toEqual({ key: "s", modifiers: { ctrlOrCmd: true } });
});
