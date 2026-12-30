"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useAppStore } from "@/components/state-provider";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useQuickChatResync } from "@/hooks/use-quick-chat-resync";
import { getWebSocketClient } from "@/lib/ws/connection";
import { restoreQuickChatLauncherFocus } from "./quick-chat-focus";
import { QuickChatModal } from "./quick-chat-modal";
import { QuickChatHomeTargetContext, type QuickChatHomeTarget } from "./quick-chat-home-target";

// SSR-safe client mount detection without useEffect setState
const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function useIsMounted() {
  return useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);
}

type WorkspaceSelection = {
  sessions: { sessionId: string; workspaceId: string }[];
  terminalTabs: { tabId: string; workspaceId: string }[];
  isOpen: boolean;
  activeKind: "conversation" | "terminal";
  activeSessionId: string | null;
  activeTerminalTabId: string | null;
  activeWorkspace: string | null;
};

export function getWorkspaceId({
  sessions,
  terminalTabs,
  isOpen,
  activeKind,
  activeSessionId,
  activeTerminalTabId,
  activeWorkspace,
}: WorkspaceSelection): string | null {
  if (activeKind === "terminal") {
    const activeTerminal = terminalTabs.find((tab) => tab.tabId === activeTerminalTabId);
    if (activeTerminal) return activeTerminal.workspaceId;
  }
  if (!isOpen) return null;
  return (
    sessions.find((session) => session.sessionId === activeSessionId)?.workspaceId ??
    terminalTabs.find((tab) => tab.tabId === activeTerminalTabId)?.workspaceId ??
    activeWorkspace
  );
}

function resolveRetainedTerminalWorkspace(
  tabs: WorkspaceSelection["terminalTabs"],
  lastWorkspaceId: string | null,
  activeWorkspace: string | null,
) {
  return (
    tabs.find((tab) => tab.workspaceId === lastWorkspaceId)?.workspaceId ??
    tabs.find((tab) => tab.workspaceId === activeWorkspace)?.workspaceId ??
    tabs[0]?.workspaceId ??
    null
  );
}

/**
 * Global provider for Quick Chat functionality.
 * Renders the modal that can be opened from anywhere in the app.
 * Preloads agent profiles so they're available when quick chat is opened.
 */
export function QuickChatProvider({ children }: { children: React.ReactNode }) {
  const quickChatSessions = useAppStore((s) => s.quickChat.sessions);
  const isOpen = useAppStore((s) => s.quickChat.isOpen);
  const quickTerminalTabs = useAppStore((s) => s.quickChat.terminalTabs);
  const activeKind = useAppStore((s) => s.quickChat.activeKind);
  const activeSessionId = useAppStore((s) => s.quickChat.activeSessionId);
  const activeTerminalTabId = useAppStore((s) => s.quickChat.activeTerminalTabId);
  const activeWorkspace = useAppStore((s) => s.workspaces.activeId);
  const mounted = useIsMounted();
  const [homeTarget, setHomeTarget] = useState<QuickChatHomeTarget | null>(null);
  const wasOpen = useRef(false);
  const lastWorkspaceId = useRef<string | null>(null);

  // Preload agent profiles so they're available when quick chat is opened
  useSettingsData(true);
  // Quick chats are shared across devices: re-read the server's list whenever
  // the socket connects so tabs opened or closed elsewhere show up here too.
  useQuickChatResync(activeWorkspace);
  const connectionStatus = useAppStore((s) => s.connection.status);

  // Keep persisted Quick Chat sessions subscribed while their modal is closed.
  // The sidebar activity indicator must receive the completion event that arms
  // the unseen marker after the conversation view unmounts.
  useEffect(() => {
    if (connectionStatus !== "connected") return;
    const client = getWebSocketClient();
    if (!client) return;
    const unsubscribes = quickChatSessions.map((session) =>
      client.subscribeSession(session.sessionId),
    );
    return () => {
      unsubscribes.forEach((unsubscribe) => unsubscribe());
    };
  }, [connectionStatus, quickChatSessions]);

  const selectedWorkspaceId = getWorkspaceId({
    sessions: quickChatSessions,
    terminalTabs: quickTerminalTabs,
    isOpen,
    activeKind,
    activeSessionId,
    activeTerminalTabId,
    activeWorkspace,
  });
  if (selectedWorkspaceId) lastWorkspaceId.current = selectedWorkspaceId;
  // Keep the lifecycle owner mounted while any terminal can still be recovered.
  const retainedTerminalWorkspaceId = resolveRetainedTerminalWorkspace(
    quickTerminalTabs,
    lastWorkspaceId.current,
    activeWorkspace,
  );
  const activeHome = homeTarget?.workspaceId === activeWorkspace ? homeTarget : null;
  const workspaceId = isOpen
    ? selectedWorkspaceId
    : (activeHome?.workspaceId ?? selectedWorkspaceId ?? retainedTerminalWorkspaceId);

  useEffect(() => {
    if (wasOpen.current && !isOpen) restoreQuickChatLauncherFocus();
    wasOpen.current = isOpen;
  }, [isOpen]);

  return (
    <QuickChatHomeTargetContext.Provider value={setHomeTarget}>
      {children}
      {mounted && workspaceId && (
        <QuickChatModal workspaceId={workspaceId} homeTarget={activeHome?.element} />
      )}
    </QuickChatHomeTargetContext.Provider>
  );
}
