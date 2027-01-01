import { isOlderWorkspaceVersion } from "@/lib/workspaces/workspace-version";
import type { StoreApi } from "zustand";
import { readJourneyWorkspaces } from "@/hooks/journey-metadata-resources";
import { mapWorkspaceItem } from "@/lib/routing/route-bootstrap";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import type { AppState } from "@/lib/state/store";

export function createWorkspaceAccessRefresh(store: StoreApi<AppState>) {
  let request: AbortController | undefined;
  return {
    refresh() {
      // Without workspace apps, main does not reload the workspace list here.
      if (!store.getState().features.workbench) return;
      request?.abort();
      const controller = new AbortController();
      request = controller;
      const scope = stateReadScopeIdentity(store.getState());
      void readJourneyWorkspaces(store, { signal: controller.signal, refresh: true })
        .then((response) => {
          const state = store.getState();
          if (controller.signal.aborted || stateReadScopeIdentity(state) !== scope) return;
          const byId = new Map(state.workspaces.items.map((item) => [item.id, item]));
          const items = response.workspaces.map((record) => {
            const item = mapWorkspaceItem(record);
            const current = byId.get(item.id);
            return current && isOlderWorkspaceVersion(item.updated_at, current.updated_at)
              ? {
                  ...item,
                  updated_at: current.updated_at,
                  app_preferences: current.app_preferences,
                }
              : item;
          });
          const activeId = state.workspaces.activeId;
          if (activeId && !items.some((workspace) => workspace.id === activeId)) {
            state.setActiveWorkspace(null);
          }
          state.setWorkspaces(items);
        })
        .catch(() => undefined);
    },
    dispose() {
      request?.abort();
    },
  };
}
