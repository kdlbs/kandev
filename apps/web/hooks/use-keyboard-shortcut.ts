/**
 * React hook for handling keyboard shortcuts
 */

import { useShortcutTargets } from "@/lib/keyboard/shortcut-targets";
import { useEffect, useCallback, useRef } from "react";
import type { KeyboardShortcut } from "@/lib/keyboard/constants";
import { isCompositionEvent, matchesShortcut } from "@/lib/keyboard/utils";

export type KeyboardShortcutOptions = {
  /** Whether the shortcut is enabled (default: true) */
  enabled?: boolean;
  /** Whether to prevent default behavior (default: true) */
  preventDefault?: boolean;
  /** Whether to stop event propagation (default: false) */
  stopPropagation?: boolean;
  /** Whether to listen during capture phase (default: false) */
  capture?: boolean;
  /** Event target. Defaults to the host window and registered canvas documents. */
  target?: Document | HTMLElement | Window | null;
};

/**
 * Hook for handling global keyboard shortcuts
 *
 * @example
 * ```tsx
 * useKeyboardShortcut(SHORTCUTS.SUBMIT, handleSubmit);
 * ```
 */
export function useKeyboardShortcut(
  shortcut: KeyboardShortcut,
  callback: (event: KeyboardEvent) => void,
  options: KeyboardShortcutOptions = {},
) {
  const {
    enabled = true,
    preventDefault = true,
    stopPropagation = false,
    capture = false,
    target,
  } = options;

  const targets = useShortcutTargets();

  // Use ref to avoid recreating the handler on every render
  const callbackRef = useRef(callback);
  callbackRef.current = callback;

  const handleKeyDown = useCallback(
    (event: KeyboardEvent) => {
      if (!enabled || isCompositionEvent(event)) return;
      // Precedence: a capture-phase core dispatcher (`useAppShortcuts`) or a
      // plugin keybinding (`usePluginShortcuts`) may have already handled and
      // prevented this event before this bubble-phase, per-component listener
      // runs. Bail out so the same combo fires exactly one action instead of
      // both. See `useAppShortcuts`/`usePluginShortcuts` for the full
      // core-vs-plugin precedence chain.
      if (event.defaultPrevented) return;

      if (matchesShortcut(event, shortcut)) {
        // A recorder also listens on window during capture and must own the chord.
        if (capture && document.querySelector('[data-shortcut-recording="true"]')) return;
        if (preventDefault) {
          event.preventDefault();
        }
        if (stopPropagation) {
          event.stopPropagation();
        }
        callbackRef.current(event);
      }
    },
    [enabled, preventDefault, stopPropagation, shortcut, capture],
  );

  useEffect(() => {
    if (!enabled || target === null) return;
    if (target === undefined) return targets.listen("keydown", handleKeyDown, capture);

    target.addEventListener("keydown", handleKeyDown as EventListener, { capture });

    return () => {
      target.removeEventListener("keydown", handleKeyDown as EventListener, { capture });
    };
  }, [enabled, target, handleKeyDown, capture, targets]);
}

/**
 * Hook for handling keyboard shortcuts on a specific element (e.g., textarea)
 * Returns a handler to attach to onKeyDown
 *
 * @example
 * ```tsx
 * const handleKeyDown = useKeyboardShortcutHandler(SHORTCUTS.SUBMIT, handleSubmit);
 *
 * return <textarea onKeyDown={handleKeyDown} />;
 * ```
 */
export function useKeyboardShortcutHandler(
  shortcut: KeyboardShortcut,
  callback: (event: React.KeyboardEvent) => void,
  options: Omit<KeyboardShortcutOptions, "target"> = {},
) {
  const { enabled = true, preventDefault = true, stopPropagation = false } = options;

  // Use ref to avoid recreating the handler on every render
  const callbackRef = useRef(callback);

  // Update ref in useEffect to avoid updating during render
  useEffect(() => {
    callbackRef.current = callback;
  }, [callback]);

  return useCallback(
    (event: React.KeyboardEvent) => {
      if (!enabled || isCompositionEvent(event)) return;

      if (matchesShortcut(event, shortcut)) {
        if (preventDefault) {
          event.preventDefault();
        }
        if (stopPropagation) {
          event.stopPropagation();
        }
        callbackRef.current(event);
      }
    },
    [enabled, preventDefault, stopPropagation, shortcut],
  );
}
