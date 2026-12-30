import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerSubagentsHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "session.subagent.updated": (message) => {
      const payload = message.payload;
      if (!payload?.session_id || !payload.tool_call_id) return;
      const { session_id, ...run } = payload;
      store.getState().upsertSubagentRun(session_id, run);
    },
  };
}
