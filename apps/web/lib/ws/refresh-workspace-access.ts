import type { StoreApi } from "zustand";
import { readJourneyWorkspaces } from "@/hooks/journey-metadata-resources";
import { mapWorkspaceItem } from "@/lib/routing/route-bootstrap";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import type { AppState } from "@/lib/state/store";

export function createWorkspaceAccessRefresh(store: StoreApi<AppState>) {
  let request: AbortController | undefined;
  return {
    refresh() {
      request?.abort();
      const controller = new AbortController();
      request = controller;
      const scope = stateReadScopeIdentity(store.getState());
      void readJourneyWorkspaces(store, { signal: controller.signal, refresh: true })
        .then((response) => {
          const state = store.getState();
          if (controller.signal.aborted || stateReadScopeIdentity(state) !== scope) return;
          const items = response.workspaces.map(mapWorkspaceItem);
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
