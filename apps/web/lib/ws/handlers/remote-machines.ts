import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";

/** The change signal carries no content; readers refetch through the API. */
export function registerRemoteMachinesHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "remote_machines.changed": () => store.getState().bumpRemoteMachinesRevision(),
  };
}
