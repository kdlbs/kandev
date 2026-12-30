"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useAppStore } from "@/components/state-provider";
import { freshnessMs, IDLE_ACTIVITY, stepResourceActivity } from "@/lib/session-resource-activity";
import type { SessionResourceEntry } from "@/lib/types/session-resources";
import { useWebSocketClient } from "@/lib/ws/connection";

const LIVE_STATES = new Set(["STARTING", "RUNNING", "IDLE", "WAITING_FOR_INPUT"]);

function subscribeVisibility(listener: () => void) {
  document.addEventListener("visibilitychange", listener);
  return () => document.removeEventListener("visibilitychange", listener);
}

function useDocumentVisible() {
  return useSyncExternalStore(
    subscribeVisibility,
    () => document.visibilityState === "visible",
    () => false,
  );
}

/** Sampling is requested only for the session the viewer is looking at. */
function useResourceDemand(
  sessionId: string,
  enabled: boolean,
  inspecting: boolean,
  holding: boolean,
) {
  const demand = useWebSocketClient()?.resources;
  const clearSessionResources = useAppStore((state) => state.clearSessionResources);
  const turnId = useAppStore((state) => state.turns.activeBySession[sessionId]);
  // A workload can be replaced or change state without changing the count.
  const workloads = useAppStore((state) =>
    (state.backgroundWork.workloadsBySessionId[sessionId] ?? [])
      .map((work) => `${work.work_id}:${work.run_id}:${work.state}`)
      .join(),
  );

  useEffect(() => {
    if (!demand || !enabled) return;
    const release = demand.acquire({ sessionId });
    return () => {
      release();
      clearSessionResources(sessionId);
    };
  }, [demand, enabled, sessionId, clearSessionResources]);

  useEffect(() => {
    if (!demand || !enabled || !(holding || inspecting)) return;
    return demand.acquire({ sessionId, active: true });
  }, [demand, enabled, holding, inspecting, sessionId]);

  useEffect(() => {
    if (!demand || !enabled || !inspecting) return;
    return demand.acquire({ sessionId, detail: true, active: true });
  }, [demand, enabled, inspecting, sessionId]);

  // New work should not wait for the next quiet-rate sample.
  useEffect(() => {
    if (demand && enabled) demand.resend();
  }, [demand, enabled, turnId, workloads]);
}

function useFreshEntry(entry: SessionResourceEntry | undefined) {
  const [expired, setExpired] = useState<number | null>(null);
  useEffect(() => {
    if (!entry) return;
    const remaining = entry.receivedAt + freshnessMs(entry.frame) - Date.now();
    const timer = setTimeout(() => setExpired(entry.receivedAt), Math.max(0, remaining));
    return () => clearTimeout(timer);
  }, [entry]);
  return entry && entry.receivedAt !== expired ? entry : undefined;
}

export function useSessionResources({
  sessionId,
  detailActive,
  inspecting,
  holding,
}: {
  sessionId: string;
  detailActive: boolean;
  /** Details are open. */
  inspecting: boolean;
  /** Hover or focus keeps the control in place. */
  holding: boolean;
}) {
  const mode = useAppStore(
    (state) => state.userSettings.systemMetricsDisplay.sessionVisibility ?? "active",
  );
  const focused = useAppStore((state) => state.tasks.activeSessionId === sessionId);
  const live = useAppStore((state) =>
    LIVE_STATES.has(state.taskSessions.items[sessionId]?.state ?? ""),
  );
  const visible = useDocumentVisible();
  const enabled = mode !== "off" && detailActive && focused && live && visible;
  useResourceDemand(sessionId, enabled, inspecting, holding);

  const stored = useAppStore((state) => state.system.resources[sessionId]);
  const entry = useFreshEntry(enabled ? stored : undefined);
  const [activity, setActivity] = useState(IDLE_ACTIVITY);
  if ((entry?.receivedAt ?? 0) !== activity.seen) {
    setActivity(stepResourceActivity(activity, entry));
  }
  const shown = enabled && (mode === "always" || activity.active || inspecting || holding);
  return { shown, frame: entry?.frame };
}
