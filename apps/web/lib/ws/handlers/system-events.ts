import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { SYSTEM_AGENT_RUNTIME_STATUS_CHANGED } from "@/lib/types/backend";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import { handleBrowserLogCapture } from "@/lib/logger/capture";
import { emitSystemDatabaseMaintenanceUpdated } from "@/lib/system-database-maintenance";

export function registerSystemEventsHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "system.job.update": (message) => {
      // The WS payload is the full SystemJob row published by the backend
      // jobs tracker (see internal/system/jobs). Upsert by id so the
      // jobs map mirrors the latest queued/running/succeeded/failed state.
      store.getState().upsertSystemJob(message.payload);
    },
    "system.storage.analysis.updated": () => {
      store.getState().bumpSystemStorageAnalysisRevision();
    },
    "system.database.maintenance.updated": () => {
      emitSystemDatabaseMaintenanceUpdated();
    },
    "system.metrics.updated": (message) => {
      store.getState().setSystemMetricsSnapshot(message.payload);
    },
    [SYSTEM_AGENT_RUNTIME_STATUS_CHANGED]: (message) => {
      store.getState().setAgentRuntime(message.payload);
    },
    "system.logs.capture_requested": (message) => {
      const auth = store.getState().auth;
      const identityScope = auth.authenticated
        ? (auth.user?.id ?? (auth.mode === "disabled" ? "default-user" : null))
        : null;
      void handleBrowserLogCapture(message.payload, identityScope).catch(() => {
        // Capture errors must not recurse through the intercepted console.
      });
    },
  };
}
