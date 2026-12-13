import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { mergeCopilotManagedPluginsWarningAt } from "@/lib/copilot-managed-plugins-warning";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerCopilotManagedPluginsWarningHandlers(
  store: StoreApi<AppState>,
): WsHandlers {
  return {
    "session.copilot_managed_plugins_warning": (message) => {
      const payload = message.payload;
      if (!payload.session_id || !payload.copilot_managed_plugins_warning_at) return;
      const existing = store.getState().taskSessions.items[payload.session_id];
      if (!existing) return;
      const warningAt = mergeCopilotManagedPluginsWarningAt(
        existing.copilot_managed_plugins_warning_at,
        payload.copilot_managed_plugins_warning_at,
      );
      if (warningAt === existing.copilot_managed_plugins_warning_at) return;
      store
        .getState()
        .setTaskSession({ ...existing, copilot_managed_plugins_warning_at: warningAt });
    },
  };
}
