import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerAgentSubscriptionHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "agent_subscription.changed": (message) => {
      store.getState().markAgentSubscriptionChanged(message.payload);
    },
  };
}
