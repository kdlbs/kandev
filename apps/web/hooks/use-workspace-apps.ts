"use client";

import { useAppStore } from "@/components/state-provider";
import { hasEnabledKanban, isKanbanOff } from "@/lib/navigation/workspace-apps";
export function useKanbanOff(workspaceId?: string | null) {
  return useAppStore((state) => {
    const id = workspaceId ?? state.workspaces?.activeId;
    const workspace = state.workspaces?.items?.find((item) => item.id === id);
    return isKanbanOff(workspace, state.features?.office);
  });
}

/** Kanban settings hide only once workspaces can switch Kanban off. */
export function useKanbanSettingsVisible() {
  return useAppStore(
    (state) =>
      !state.features?.workbench ||
      hasEnabledKanban(state.workspaces?.items ?? [], state.features?.office ?? false),
  );
}
