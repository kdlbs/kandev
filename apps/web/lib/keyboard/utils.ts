/**
 * Keyboard shortcut utility functions
 */

import type { KeyboardShortcut, Platform } from "./constants";

export function getKeydownElement(event: KeyboardEvent): HTMLElement | null {
  const target = (event.composedPath?.()[0] ?? event.target) as Node | null;
  if (target?.nodeType === 1) return target as HTMLElement;
  const ownerDocument = target?.nodeType === 9 ? (target as Document) : document;
  return ownerDocument.activeElement as HTMLElement | null;
}

/**
 * Returns true if the keydown event's target is a text input, textarea, or
 * contenteditable element. Shared by every global keydown dispatcher
 * (`useAppShortcuts`, `usePluginShortcuts`) so typing in a field never
 * triggers a bound shortcut.
 */
export function isEditableKeydownTarget(event: KeyboardEvent): boolean {
  return isEditableElement(getKeydownElement(event));
}

export function isEditableElement(element: HTMLElement | null): boolean {
  const tag = element?.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || element?.isContentEditable === true;
}

export function isCompositionEvent(event: KeyboardEvent | React.KeyboardEvent): boolean {
  const nativeEvent = "nativeEvent" in event ? event.nativeEvent : event;
  return nativeEvent.isComposing || nativeEvent.keyCode === 229;
}

/**
 * Detect the current platform
 */
export function detectPlatform(): Platform {
  if (typeof navigator === "undefined") {
    return "unknown";
  }

  const platform = navigator.platform.toLowerCase();
  const userAgent = navigator.userAgent.toLowerCase();

  if (platform.includes("mac") || userAgent.includes("mac")) {
    return "mac";
  }

  if (platform.includes("win") || userAgent.includes("win")) {
    return "windows";
  }

  if (platform.includes("linux") || userAgent.includes("linux")) {
    return "linux";
  }

  return "unknown";
}

/**
 * Check if the current platform is Mac
 */
export function isMac(): boolean {
  return detectPlatform() === "mac";
}

/** Collect modifier display names based on platform. */
function collectModifierNames(
  modifiers: KeyboardShortcut["modifiers"],
  currentPlatform: Platform,
): string[] {
  if (!modifiers) return [];
  const parts: string[] = [];

  if (modifiers.ctrlOrCmd) {
    parts.push(currentPlatform === "mac" ? "⌘" : "Ctrl");
  } else {
    if (modifiers.ctrl) parts.push(currentPlatform === "mac" ? "⌃" : "Ctrl");
    if (modifiers.cmd && currentPlatform === "mac") parts.push("⌘");
  }
  if (modifiers.alt) parts.push(currentPlatform === "mac" ? "⌥" : "Alt");
  if (modifiers.shift) parts.push(currentPlatform === "mac" ? "⇧" : "Shift");
  return parts;
}

/**
 * Format a keyboard shortcut for display based on platform
 * @param shortcut - The keyboard shortcut definition
 * @param platform - Optional platform override (defaults to current platform)
 * @returns Formatted string like "⌘+Enter" or "Ctrl+Enter"
 */
export function formatShortcut(shortcut: KeyboardShortcut, platform?: Platform): string {
  const currentPlatform = platform ?? detectPlatform();
  const parts = collectModifierNames(shortcut.modifiers, currentPlatform);
  parts.push(formatKey(shortcut.key));
  return parts.join("+");
}

/**
 * Format a key for display
 */
function formatKey(key: string): string {
  // Special keys
  const specialKeys: Record<string, string> = {
    Enter: "Enter",
    Escape: "Esc",
    " ": "Space",
    Tab: "Tab",
    Backspace: "Backspace",
    Delete: "Del",
    ArrowUp: "↑",
    ArrowDown: "↓",
    ArrowLeft: "←",
    ArrowRight: "→",
  };

  if (key in specialKeys) {
    return specialKeys[key];
  }

  // Uppercase single letters
  if (key.length === 1) {
    return key.toUpperCase();
  }

  return key;
}

/** Check if a modifier flag matches the event state. */
function modifierMatches(expected: boolean | undefined, actual: boolean): boolean {
  return !!expected === actual;
}

/**
 * Check if a keyboard event matches a shortcut definition
 * @param event - The keyboard event
 * @param shortcut - The shortcut definition to match against
 * @returns true if the event matches the shortcut
 */
export function matchesShortcut(
  event: KeyboardEvent | React.KeyboardEvent,
  shortcut: KeyboardShortcut,
): boolean {
  // Case-insensitive comparison for letter keys
  const eventKey = event.key.toLowerCase();
  const shortcutKey = shortcut.key.toLowerCase();
  if (eventKey !== shortcutKey) return false;

  if (!shortcut.modifiers) {
    return !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey;
  }

  const { ctrl, cmd, alt, shift, ctrlOrCmd } = shortcut.modifiers;

  if (ctrlOrCmd) {
    if (!event.metaKey && !event.ctrlKey) return false;
    return modifierMatches(alt, event.altKey) && modifierMatches(shift, event.shiftKey);
  }

  return (
    modifierMatches(ctrl, event.ctrlKey) &&
    modifierMatches(cmd, event.metaKey) &&
    modifierMatches(alt, event.altKey) &&
    modifierMatches(shift, event.shiftKey)
  );
}

/**
 * Convert a keyboard shortcut definition to a CodeMirror keybinding string.
 */
export function shortcutToCodeMirrorKeybinding(shortcut: KeyboardShortcut): string {
  const parts: string[] = [];

  if (shortcut.modifiers) {
    if (shortcut.modifiers.ctrlOrCmd) {
      parts.push("Mod");
    } else {
      if (shortcut.modifiers.ctrl) parts.push("Ctrl");
      if (shortcut.modifiers.cmd) parts.push("Mod");
    }
    if (shortcut.modifiers.alt) parts.push("Alt");
    if (shortcut.modifiers.shift) parts.push("Shift");
  }

  parts.push(shortcut.key);
  return parts.join("-");
}
