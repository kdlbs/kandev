import { SHORTCUTS, type KeyboardShortcut } from "./constants";

export type ConfigurableShortcutId =
  | "SEARCH"
  | "PALETTE_TASK_ACTIONS"
  | "FILE_SEARCH"
  | "CONTENT_SEARCH"
  | "QUICK_CHAT"
  | "QUICK_TERMINAL"
  | "BOTTOM_TERMINAL"
  | "TOGGLE_SIDEBAR"
  | "COMMAND_PANEL"
  | "NEW_TASK"
  | "FOCUS_INPUT"
  | "FOCUS_PASSTHROUGH_INPUT"
  | "SEND_NOW"
  | "TOGGLE_PLAN_MODE"
  | "TASK_SWITCHER"
  | "TASK_SWITCHER_REVERSE"
  | "REVERSE_SEARCH"
  | "OPEN_TASK_PR"
  | "WORKSPACE_PICKER"
  | "TASK_MANAGER";

export type StoredShortcutOverrides = Record<
  string,
  { key: string; modifiers?: Record<string, boolean> }
>;

/**
 * Sentinel "no shortcut" value. `matchesShortcut` never matches a real key
 * event against an empty key, so using this as a default makes a shortcut
 * unbound until the user records one.
 */
export const UNBOUND_SHORTCUT: KeyboardShortcut = { key: "" as KeyboardShortcut["key"] };

export function isUnboundShortcut(shortcut: KeyboardShortcut | undefined | null): boolean {
  return !shortcut || (shortcut.key as string) === "";
}

export const CONFIGURABLE_SHORTCUTS: Record<
  ConfigurableShortcutId,
  { labelKey: string; default: KeyboardShortcut }
> = {
  SEARCH: { labelKey: "settings:shortcutCommandPanel", default: SHORTCUTS.SEARCH },
  PALETTE_TASK_ACTIONS: {
    labelKey: "settings:shortcutPaletteTaskActions",
    default: SHORTCUTS.SEARCH,
  },
  FILE_SEARCH: { labelKey: "settings:shortcutFileSearch", default: SHORTCUTS.FILE_SEARCH },
  CONTENT_SEARCH: {
    labelKey: "settings:shortcutTaskContentSearch",
    default: SHORTCUTS.CONTENT_SEARCH,
  },
  QUICK_CHAT: { labelKey: "settings:shortcutQuickChat", default: SHORTCUTS.QUICK_CHAT },
  QUICK_TERMINAL: { labelKey: "settings:shortcutQuickTerminal", default: UNBOUND_SHORTCUT },
  BOTTOM_TERMINAL: {
    labelKey: "settings:shortcutBottomTerminal",
    default: SHORTCUTS.BOTTOM_TERMINAL,
  },
  TOGGLE_SIDEBAR: { labelKey: "settings:shortcutToggleSidebar", default: UNBOUND_SHORTCUT },
  COMMAND_PANEL: { labelKey: "settings:shortcutCommandPanelAlt", default: SHORTCUTS.COMMAND_PANEL },
  NEW_TASK: { labelKey: "settings:shortcutNewTask", default: SHORTCUTS.NEW_TASK },
  FOCUS_INPUT: { labelKey: "settings:shortcutFocusChatInput", default: SHORTCUTS.FOCUS_INPUT },
  FOCUS_PASSTHROUGH_INPUT: {
    labelKey: "settings:shortcutFocusCliChatInput",
    default: SHORTCUTS.FOCUS_PASSTHROUGH_INPUT,
  },
  SEND_NOW: { labelKey: "settings:shortcutSendNow", default: SHORTCUTS.SEND_NOW },
  TOGGLE_PLAN_MODE: {
    labelKey: "settings:shortcutTogglePlanMode",
    default: SHORTCUTS.TOGGLE_PLAN_MODE,
  },
  TASK_SWITCHER: {
    labelKey: "settings:shortcutRecentTaskSwitcher",
    default: SHORTCUTS.TASK_SWITCHER,
  },
  TASK_SWITCHER_REVERSE: {
    labelKey: "settings:shortcutRecentTaskSwitcherBackward",
    default: SHORTCUTS.TASK_SWITCHER_REVERSE,
  },
  REVERSE_SEARCH: {
    labelKey: "settings:shortcutReverseChatSearch",
    default: SHORTCUTS.REVERSE_SEARCH,
  },
  OPEN_TASK_PR: {
    labelKey: "settings:shortcutOpenTaskPullRequest",
    default: SHORTCUTS.OPEN_TASK_PR,
  },
  WORKSPACE_PICKER: {
    labelKey: "settings:shortcutOpenWorkspacePicker",
    default: SHORTCUTS.WORKSPACE_PICKER,
  },
  TASK_MANAGER: {
    labelKey: "settings:shortcutTaskManager",
    default: SHORTCUTS.TASK_MANAGER,
  },
};

export function validActionShortcut(shortcut: KeyboardShortcut) {
  const mods = shortcut.modifiers;
  if (!mods || !(mods.ctrlOrCmd || mods.cmd || mods.ctrl || mods.alt)) return false;
  return (
    typeof shortcut.key === "string" &&
    shortcut.key.length > 0 &&
    !/^(?:Enter|Escape|Tab|Backspace|Delete|Home|End|PageUp|PageDown|Arrow.+)$/i.test(shortcut.key)
  );
}

export function validSendNowShortcut(shortcut: KeyboardShortcut) {
  if (typeof shortcut.key !== "string" || shortcut.key.length === 0) return false;
  const mods = shortcut.modifiers;
  const hasCommandModifier = Boolean(mods && (mods.ctrlOrCmd || mods.cmd || mods.ctrl));
  // Alt can produce printable text on some layouts, so it only protects named keys.
  const hasSafeAltShortcut = Boolean(mods?.alt && Array.from(shortcut.key).length !== 1);
  return hasCommandModifier || hasSafeAltShortcut;
}

export function getShortcut(
  id: ConfigurableShortcutId,
  overrides?: StoredShortcutOverrides,
): KeyboardShortcut {
  const override = overrides?.[id];
  if (
    (id === "PALETTE_TASK_ACTIONS" || id === "QUICK_TERMINAL") &&
    override &&
    !validActionShortcut(override as KeyboardShortcut)
  )
    return UNBOUND_SHORTCUT;
  if (id === "SEND_NOW" && override && !validSendNowShortcut(override as KeyboardShortcut)) {
    return UNBOUND_SHORTCUT;
  }
  if (override) return override as KeyboardShortcut;
  return CONFIGURABLE_SHORTCUTS[id].default;
}

export function resolveAllShortcuts(
  overrides?: StoredShortcutOverrides,
): Record<ConfigurableShortcutId, KeyboardShortcut> {
  const ids = Object.keys(CONFIGURABLE_SHORTCUTS) as ConfigurableShortcutId[];
  const result = {} as Record<ConfigurableShortcutId, KeyboardShortcut>;
  for (const id of ids) {
    result[id] = getShortcut(id, overrides);
  }
  return result;
}
