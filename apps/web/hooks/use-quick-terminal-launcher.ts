"use client";

import { useCallback } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import {
  captureQuickChatLauncherFocus,
  requestQuickChatClose,
  supersedeQuickChatStarts,
  type QuickChatLauncherFocusOptions,
} from "@/components/quick-chat/quick-chat-focus";
import { listQuickTerminalTabs, toQuickTerminalTab } from "@/lib/api/domains/quick-terminal-api";

/** Opens or re-selects a workspace's terminal in the shared Quick Chat surface. */
export function useQuickTerminalLauncher(
  workspaceId?: string | null,
  options: Pick<QuickChatLauncherFocusOptions, "returnFocusRef"> & {
    toggleWhenActive?: boolean;
  } = {},
) {
  const { returnFocusRef, toggleWhenActive = false } = options;
  const store = useAppStoreApi();

  return useCallback(async () => {
    if (!workspaceId) return;
    const { quickChat, closeQuickChat, hydrate, reuseOrCreateQuickTerminal } = store.getState();
    const { terminalTabs, isOpen, activeKind, activeTerminalTabId } = quickChat;
    if (
      toggleWhenActive &&
      isOpen &&
      activeKind === "terminal" &&
      terminalTabs.some(
        (tab) => tab.workspaceId === workspaceId && tab.tabId === activeTerminalTabId,
      )
    ) {
      if (!requestQuickChatClose()) closeQuickChat();
      return;
    }
    if (isOpen && toggleWhenActive) {
      supersedeQuickChatStarts();
    } else {
      captureQuickChatLauncherFocus({ returnFocusRef, silent: !toggleWhenActive });
    }

    if (!terminalTabs.some((tab) => tab.workspaceId === workspaceId)) {
      try {
        const response = await listQuickTerminalTabs(workspaceId);
        if (store.getState().workspaces.activeId !== workspaceId) return;
        if (response.tabs.length > 0) {
          hydrate({
            quickChat: { terminalTabs: response.tabs.map(toQuickTerminalTab) },
          });
        }
      } catch {
        // Best-effort. If the shared-state refresh fails, fall back to the
        // existing local reuse-or-create behavior.
      }
    }

    if (store.getState().workspaces.activeId === workspaceId)
      reuseOrCreateQuickTerminal(workspaceId);
  }, [store, returnFocusRef, toggleWhenActive, workspaceId]);
}
