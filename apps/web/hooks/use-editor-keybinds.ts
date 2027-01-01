"use client";

import { useShortcutTargets } from "@/lib/keyboard/shortcut-targets";
import { useEffect, useRef } from "react";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useAppStoreApi } from "@/components/state-provider";
import { markSessionPanelUserActivationIntent } from "@/components/task/session-tab-activation-intent";
import { createUserShell } from "@/lib/api/domains/user-shell-api";
import { matchesShortcut } from "@/lib/keyboard/utils";
import { getShortcut, type StoredShortcutOverrides } from "@/lib/keyboard/shortcut-overrides";
import type { DockviewApi } from "dockview-react";
import { t } from "@/lib/i18n";
import {
  captureUserShellPublicationOwner,
  isActiveUserShellPublicationOwner,
  makeUserShellScope,
} from "@/lib/state/user-shell-scope";

function handleTabNavigation(e: KeyboardEvent, api: DockviewApi) {
  const activePanel = api.activePanel;
  if (!activePanel) return;

  const panels = activePanel.group.panels;
  if (panels.length <= 1) return;

  const currentIndex = panels.findIndex((p) => p.id === activePanel.id);
  if (currentIndex === -1) return;

  e.preventDefault();
  e.stopPropagation();

  const direction = e.code === "BracketLeft" ? -1 : 1;
  const nextIndex = (currentIndex + direction + panels.length) % panels.length;
  const nextPanel = panels[nextIndex];
  markSessionPanelUserActivationIntent(nextPanel.id);
  nextPanel.api.setActive();
}

function handleTerminalToggle(
  e: KeyboardEvent,
  api: DockviewApi,
  appStore: ReturnType<typeof useAppStoreApi>,
  previousPanelIdRef: React.MutableRefObject<string | null>,
) {
  e.preventDefault();
  e.stopPropagation();

  const activePanel = api.activePanel;
  const isTerminalFocused = activePanel?.id.startsWith("terminal-") ?? false;

  if (isTerminalFocused) {
    const prevId = previousPanelIdRef.current;
    const target = prevId ? api.getPanel(prevId) : api.getPanel("chat");
    if (target) target.api.setActive();
    previousPanelIdRef.current = null;
    return;
  }

  if (activePanel) {
    previousPanelIdRef.current = activePanel.id;
  }

  const terminalPanel = api.panels.find((p) => p.id.startsWith("terminal-"));
  if (terminalPanel) {
    terminalPanel.api.setActive();
    return;
  }

  const state = appStore.getState();
  const activeSessionId = state.tasks.activeSessionId;
  const environmentId = activeSessionId
    ? (state.environmentIdBySessionId[activeSessionId] ?? null)
    : null;
  if (!environmentId) return;
  const taskID = state.tasks?.activeTaskId ?? null;
  const scope = makeUserShellScope(environmentId, taskID);
  if (!scope) return;
  const owner = captureUserShellPublicationOwner(appStore.getState(), scope);

  createUserShell(environmentId, { taskId: taskID ?? undefined })
    .then((result) => {
      const title = result.displayName ?? result.label ?? t("common:terminal");
      appStore.getState().addUserShell(scope, {
        ...result,
        kind: result.kind,
        state: result.state ?? "open",
        label: title,
        closable: result.closable ?? true,
        running: result.ptyStatus === "running",
      });
      if (!isActiveUserShellPublicationOwner(appStore.getState(), owner)) return;
      useDockviewStore
        .getState()
        .addTerminalPanel(result.terminalId, undefined, environmentId, taskID ?? undefined, title);
    })
    .catch((err) => {
      console.warn("Failed to create terminal shell:", err);
    });
}

function handleBottomTerminal(
  e: KeyboardEvent,
  appStore: ReturnType<typeof useAppStoreApi>,
  previousFocusRef: React.MutableRefObject<Element | null>,
  overrides: StoredShortcutOverrides | undefined,
): boolean {
  // Toggle bottom terminal panel (default: Cmd/Ctrl+J).
  // Note: no isEditableTarget guard here. The default binding is not a standard text
  // editing shortcut, and we must preventDefault even when an xterm textarea
  // is focused — otherwise the un-prevented event causes escape-sequence
  // artifacts (e.g. trailing "R" from cursor-position reports during resize).
  if (matchesShortcut(e, getShortcut("BOTTOM_TERMINAL", overrides))) {
    e.preventDefault();
    e.stopPropagation();

    const isOpen = appStore.getState().bottomTerminal.isOpen;

    if (!isOpen) {
      // Opening: save the currently focused element to restore later
      const target = e.target as Node | null;
      previousFocusRef.current = (target?.ownerDocument ?? document).activeElement;
    }

    appStore.getState().toggleBottomTerminal();

    if (isOpen) {
      // Closing: restore focus to the previously focused element
      const prev = previousFocusRef.current as HTMLElement | null;
      if (prev?.isConnected && prev.ownerDocument.defaultView && typeof prev.focus === "function") {
        prev.focus({ preventScroll: true });
      } else {
        // Fallback: focus the chat panel
        const api = useDockviewStore.getState().api;
        const chatPanel = api?.getPanel("chat");
        if (chatPanel) chatPanel.api.setActive();
      }
      previousFocusRef.current = null;
    }

    return true;
  }

  return false;
}

/**
 * Global editor keybinds for dockview:
 * - Cmd/Ctrl+Shift+[ / ] — navigate prev/next tab in active group
 * - Ctrl+` — toggle terminal focus
 * - Cmd/Ctrl+J — toggle bottom terminal panel
 *
 * Note: `TOGGLE_SIDEBAR` (Cmd/Ctrl+B) is handled app-wide by `useAppShortcuts`
 * (mounted near the root), not here, so it works on every route.
 */
export function useEditorKeybinds() {
  const shortcutTargets = useShortcutTargets();
  const previousPanelIdRef = useRef<string | null>(null);
  const previousFocusRef = useRef<Element | null>(null);
  const appStore = useAppStoreApi();

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      // Another capture-phase core dispatcher (`useAppShortcuts`) or a
      // plugin keybinding (`usePluginShortcuts`) may have already handled
      // and prevented this event — bail out so a combo shared with tab
      // navigation, terminal toggle, or BOTTOM_TERMINAL fires only once.
      if (e.defaultPrevented) return;

      const api = useDockviewStore.getState().api;
      if (!api) return;

      const overrides = appStore.getState().userSettings.keyboardShortcuts;

      const isTabNav =
        (e.metaKey || e.ctrlKey) &&
        e.shiftKey &&
        (e.code === "BracketLeft" || e.code === "BracketRight");

      if (isTabNav) {
        handleTabNavigation(e, api);
        return;
      }

      const isTerminalToggle = e.ctrlKey && !e.metaKey && !e.shiftKey && e.code === "Backquote";

      if (isTerminalToggle) {
        handleTerminalToggle(e, api, appStore, previousPanelIdRef);
        return;
      }

      handleBottomTerminal(e, appStore, previousFocusRef, overrides);
    };

    // Use capture phase so we receive events before xterm.js
    return shortcutTargets.listen("keydown", handler, true);
  }, [appStore, shortcutTargets]);
}
