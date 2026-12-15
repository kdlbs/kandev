import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { SessionEnvironmentResetPayload } from "@/lib/types/session-events";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerSessionEnvironmentResetHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "session.environment.reset": (message) => {
      const payload = message.payload as SessionEnvironmentResetPayload | undefined;
      if (!payload?.environment_id) return;
      const state = store.getState();
      for (const sessionId of payload.session_ids ?? []) {
        state.markSessionEnvironmentReset(sessionId, payload.environment_id);
      }
    },
  };
}
