import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import type { Repository } from "@/lib/types/http";

/**
 * Merges `repository.updated` events into loaded repository lists so binding
 * changes made elsewhere reach open views. The event omits list-only fields,
 * so it updates a loaded repository and never inserts a partial one.
 */
export function registerRepositoriesHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "repository.updated": (message) => {
      const { id, workspace_id: owningWorkspaceId } = message.payload;
      if (!id || !owningWorkspaceId) return;
      const state = store.getState();
      const loaded = state.repositories.itemsByWorkspaceId[owningWorkspaceId] ?? [];
      const existing = loaded.find((candidate) => candidate.id === id);
      if (!existing) return;
      state.upsertRepository(owningWorkspaceId, {
        ...existing,
        ...(message.payload as Partial<Repository>),
      });
    },
  };
}
