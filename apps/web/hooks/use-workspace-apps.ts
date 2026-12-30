"use client";

import { useAppStore } from "@/components/state-provider";
import { isKanbanOff, resolveWorkspaceApps } from "@/lib/navigation/workspace-apps";
export function useKanbanOff(workspaceId?: string | null) {
  return useAppStore((state) => {
    const id = workspaceId ?? state.workspaces?.activeId;
    const workspace = state.workspaces?.items?.find((item) => item.id === id);
    return isKanbanOff(workspace, state.features?.office);
  });
}

export function useKanbanSettingsVisible() {
  return useAppStore(
    (state) =>
      !state.workspaces?.items?.length ||
      state.workspaces.items.some((workspace) =>
        resolveWorkspaceApps(workspace, state.features?.office ?? false).some((app) => app.enabled),
      ),
  );
}
