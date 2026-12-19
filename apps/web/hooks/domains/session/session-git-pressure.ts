import { useEffect, useReducer } from "react";
import { useAppStore } from "@/components/state-provider";
import type { SystemMetricsSnapshot } from "@/lib/types/system";

export const SESSION_GIT_PRESSURE_DELAY_MS = 30_000;

const MIN_SAMPLE_AGE_MS = 15_000;
const MAX_SAMPLE_AGE_MS = 10 * 60_000;

export type SessionMemoryPressureNotice = {
  state: "active" | "stale";
  observedAt: Date;
};

export function useSessionGitReadDelay(sessionId: string | null): number {
  return useSessionMemoryPressureNotice(sessionId)?.state === "active"
    ? SESSION_GIT_PRESSURE_DELAY_MS
    : 0;
}

export function useSessionMemoryPressureNotice(sessionId: string | null) {
  const connected = useAppStore((state) => state.connection.status === "connected");
  const metrics = useAppStore((state) => state.system.metrics);
  const executionId = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.agent_execution_id : undefined,
  );
  const [, refresh] = useReducer((revision: number) => revision + 1, 0);
  const notice = getSessionMemoryPressureNotice(
    metrics,
    sessionId,
    connected,
    Date.now(),
    executionId,
  );
  const expiresAt =
    notice?.state === "active" && metrics
      ? Math.min(Date.parse(metrics.timestamp), notice.observedAt.getTime()) +
        maxSampleAge(metrics) +
        1
      : null;
  useEffect(() => {
    if (expiresAt === null) return;
    const timer = setTimeout(refresh, Math.max(0, expiresAt - Date.now()));
    return () => clearTimeout(timer);
  }, [expiresAt]);
  return notice;
}

function maxSampleAge(snapshot: SystemMetricsSnapshot) {
  return Math.max(
    MIN_SAMPLE_AGE_MS,
    Math.min(MAX_SAMPLE_AGE_MS, snapshot.interval_seconds * 3_000),
  );
}

export function getSessionMemoryPressureNotice(
  snapshot: SystemMetricsSnapshot | null,
  sessionId: string | null,
  connected: boolean,
  now: number,
  executionId?: string | null,
): SessionMemoryPressureNotice | null {
  if (!snapshot || !sessionId) return null;
  const source = snapshot.sources.find(
    (candidate) =>
      candidate.session_id === sessionId && (!executionId || candidate.id === executionId),
  );
  const pressure = source?.memory_pressure;
  const observedAt = pressure ? Date.parse(pressure.observed_at) : Number.NaN;
  if (!pressure?.assessment_available || !pressure.sustained || !Number.isFinite(observedAt)) {
    return null;
  }
  const sampleAge = maxSampleAge(snapshot);
  const fresh =
    isRecent(snapshot.timestamp, now, sampleAge) && isRecent(pressure.observed_at, now, sampleAge);
  return {
    state: connected && fresh ? "active" : "stale",
    observedAt: new Date(observedAt),
  };
}

function isRecent(timestamp: string, now: number, maxAgeMs: number): boolean {
  const observedAt = Date.parse(timestamp);
  if (!Number.isFinite(observedAt)) return false;
  const age = now - observedAt;
  return age >= -maxAgeMs && age <= maxAgeMs;
}
