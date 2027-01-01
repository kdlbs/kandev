"use client";

import { useEffect, useRef } from "react";
import type { DockviewApi } from "dockview-react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useSubagents } from "@/hooks/domains/session/use-subagents";
import { t } from "@/lib/i18n";
import {
  clearAgentsPanelAutoSession,
  getAgentsPanelAutoSession,
  markAgentsPanelClosedByUser,
  setAgentsPanelAutoSession,
  wasAgentsPanelClosedByUser,
} from "@/lib/agents-panel-storage";
import { focusOrAddPanel } from "@/lib/state/dockview-layout-builders";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { RIGHT_TOP_GROUP } from "@/lib/state/layout-manager";

export const AGENTS_PANEL_ID = "subagents";

export type AgentsPanelAction = "add" | "claim" | "remove" | "none";

export type ResolveAgentsPanelActionInput = {
  settingsLoaded: boolean;
  rosterLoaded: boolean;
  hasActiveSession: boolean;
  agentsRunning: boolean;
  hasAgents: boolean;
  panelExists: boolean;
  autoSessionId: string | null;
  activeSessionId: string | null;
  closedByUser: boolean;
  isRestoringLayout: boolean;
  isMaximized: boolean;
  rightGroupExists: boolean;
};

export function resolveAgentsPanelAction(input: ResolveAgentsPanelActionInput): AgentsPanelAction {
  const {
    settingsLoaded,
    rosterLoaded,
    hasActiveSession,
    agentsRunning,
    hasAgents,
    panelExists,
    autoSessionId,
    activeSessionId,
    closedByUser,
    isRestoringLayout,
    isMaximized,
    rightGroupExists,
  } = input;
  if (!settingsLoaded || !rosterLoaded) return "none";
  if (isRestoringLayout || isMaximized) return "none";
  if (panelExists) {
    if (!autoSessionId || !activeSessionId) return "none";
    if (autoSessionId === activeSessionId) return "none";
    if (closedByUser || !hasAgents) return "remove";
    return "claim";
  }
  if (!hasActiveSession || !agentsRunning || closedByUser || !rightGroupExists) return "none";
  return "add";
}

export type SyncAgentsPanelOptions = {
  sessionId: string | null;
  settingsLoaded: boolean;
  rosterLoaded: boolean;
  agentsRunning: boolean;
  hasAgents: boolean;
  isRestoringLayout: boolean;
  isMaximized: boolean;
  onProgrammaticRemovalChange?: (active: boolean) => void;
};

export function syncAgentsPanel(api: DockviewApi, options: SyncAgentsPanelOptions): boolean {
  const panel = api.getPanel(AGENTS_PANEL_ID);
  const autoSessionId = getAgentsPanelAutoSession();
  const activeSessionId = options.sessionId;
  const action = resolveAgentsPanelAction({
    settingsLoaded: options.settingsLoaded,
    rosterLoaded: options.rosterLoaded,
    hasActiveSession: Boolean(activeSessionId),
    agentsRunning: options.agentsRunning,
    hasAgents: options.hasAgents,
    panelExists: Boolean(panel),
    autoSessionId,
    activeSessionId,
    closedByUser: activeSessionId ? wasAgentsPanelClosedByUser(activeSessionId) : false,
    isRestoringLayout: options.isRestoringLayout,
    isMaximized: options.isMaximized,
    rightGroupExists: api.groups.some((group) => group.id === RIGHT_TOP_GROUP),
  });

  if (action === "claim") {
    if (activeSessionId) setAgentsPanelAutoSession(activeSessionId);
    return true;
  }

  if (action === "remove") {
    options.onProgrammaticRemovalChange?.(true);
    try {
      panel?.api.close();
    } finally {
      options.onProgrammaticRemovalChange?.(false);
      clearAgentsPanelAutoSession();
    }
    return true;
  }

  if (action === "add" && activeSessionId) {
    focusOrAddPanel(
      api,
      {
        id: AGENTS_PANEL_ID,
        component: "subagents",
        title: t("common:agents"),
        params: { sessionId: activeSessionId },
        position: { referenceGroup: RIGHT_TOP_GROUP },
      },
      true,
    );
    setAgentsPanelAutoSession(activeSessionId);
    return true;
  }

  return false;
}

/** Keep the workbench's single Agents tab in sync with the active session. */
export function useSyncAgentsPanel() {
  const appStore = useAppStoreApi();
  const settingsLoaded = useAppStore((state) => state.userSettings.loaded);
  const taskId = useAppStore((state) => state.tasks.activeTaskId);
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const sessionId = useAppStore((state) => state.tasks.activeSessionId);
  const api = useDockviewStore((state) => state.api);
  const isRestoringLayout = useDockviewStore((state) => state.isRestoringLayout);
  const isMaximized = useDockviewStore((state) => state.preMaximizeLayout !== null);
  const roster = useSubagents(sessionId);
  const rosterLoaded = !roster.isInitialLoading;
  const agentsRunning = roster.counts.running > 0;
  const hasAgents = agentsRunning || roster.agents.length > 0;
  const programmaticRemovalRef = useRef(false);

  useEffect(() => {
    if (!api) return;
    const disposable = api.onDidRemovePanel((panel) => {
      if (panel.id !== AGENTS_PANEL_ID) return;
      if (programmaticRemovalRef.current) return;
      if (useDockviewStore.getState().isRestoringLayout) return;
      const activeSessionId = appStore.getState().tasks.activeSessionId;
      if (activeSessionId) markAgentsPanelClosedByUser(activeSessionId);
      clearAgentsPanelAutoSession();
    });
    return () => disposable.dispose();
  }, [api, appStore]);

  useEffect(() => {
    if (!taskId || !workspaceId || !api) return;
    let innerFrame: number | null = null;
    const outerFrame = requestAnimationFrame(() => {
      innerFrame = requestAnimationFrame(() => {
        const live = appStore.getState();
        if (
          live.tasks.activeTaskId !== taskId ||
          live.tasks.activeSessionId !== sessionId ||
          live.workspaces.activeId !== workspaceId
        ) {
          return;
        }
        const dockview = useDockviewStore.getState();
        if (!dockview.api) return;
        syncAgentsPanel(dockview.api, {
          sessionId,
          settingsLoaded: live.userSettings.loaded,
          rosterLoaded,
          agentsRunning,
          hasAgents,
          isRestoringLayout: dockview.isRestoringLayout,
          isMaximized: dockview.preMaximizeLayout !== null,
          onProgrammaticRemovalChange: (active) => {
            programmaticRemovalRef.current = active;
          },
        });
      });
    });
    return () => {
      cancelAnimationFrame(outerFrame);
      if (innerFrame !== null) cancelAnimationFrame(innerFrame);
    };
  }, [
    agentsRunning,
    api,
    appStore,
    hasAgents,
    isMaximized,
    isRestoringLayout,
    rosterLoaded,
    sessionId,
    settingsLoaded,
    taskId,
    workspaceId,
  ]);
}
