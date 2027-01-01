import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { SYSTEM_AGENT_RUNTIME_STATUS_CHANGED } from "@/lib/types/backend";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import { handleBrowserLogCapture } from "@/lib/logger/capture";
import { emitSystemDatabaseMaintenanceUpdated } from "@/lib/system-database-maintenance";

import { getMetricsHistory, machineHistoryKey } from "@/lib/system-metric-history";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { strictTimestampMs } from "@/lib/utils/strict-timestamp";

function recordSessionResources(store: StoreApi<AppState>, frame: SessionResourceFrame) {
  const state = store.getState();
  // A frame may still be in flight after its session was released.
  if (!state.auth.authenticated || !getWebSocketClient()?.resources?.has(frame.session_id)) return;
  state.setSessionResourceFrame(frame, Date.now());
  const time = strictTimestampMs(frame.observed_at);
  if (!frame.available || !frame.execution_id || time === null) return;
  getMetricsHistory(store).appendSession(frame.session_id, frame.execution_id, {
    time,
    interval: frame.interval_seconds * 1000,
    cpu: frame.totals.cpu_cores ?? undefined,
    memory: frame.totals.memory_bytes ?? undefined,
    read: frame.totals.read_bytes_per_second ?? undefined,
    write: frame.totals.write_bytes_per_second ?? undefined,
  });
}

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
      const state = store.getState();
      if (!state.auth.authenticated) return;
      state.setSystemMetricsSnapshot(message.payload);
      const accepted = store.getState().system.metrics;
      if (accepted && accepted !== state.system.metrics) {
        const { activeSessionId, activeTaskId } = state.tasks;
        const session = activeSessionId ? state.taskSessions.items[activeSessionId] : undefined;
        const scope =
          activeTaskId &&
          activeSessionId &&
          session?.task_id === activeTaskId &&
          session.agent_execution_id
            ? machineHistoryKey(activeTaskId, activeSessionId, session.agent_execution_id)
            : undefined;
        getMetricsHistory(store).recordMachine(accepted, scope);
      }
    },
    "system.resources.updated": (message) => {
      recordSessionResources(store, message.payload);
    },
    "system.metrics.history": (message) => {
      if (!store.getState().auth.authenticated) return;
      getMetricsHistory(store).seedHost(message.payload);
    },
    "system.resources.history": (message) => {
      if (!store.getState().auth.authenticated) return;
      const resources = getWebSocketClient()?.resources;
      for (const history of message.payload.histories ?? []) {
        if (!history.session_id || !history.execution_id) continue;
        if (!resources?.has(history.session_id)) continue;
        getMetricsHistory(store).seedSession(history.session_id, history.execution_id, history);
      }
    },
    "system.resources.released": (message) => {
      for (const sessionId of message.payload.session_ids) {
        getMetricsHistory(store).forgetSession(sessionId);
      }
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
