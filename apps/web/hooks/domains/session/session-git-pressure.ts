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
  const connected = useAppStore((state) => state.connection.status === "connected");
  const metrics = useAppStore((state) => state.system.metrics);
  return getSessionMemoryPressureNotice(metrics, sessionId, connected, Date.now())?.state ===
    "active"
    ? SESSION_GIT_PRESSURE_DELAY_MS
    : 0;
}

export function getSessionMemoryPressureNotice(
  snapshot: SystemMetricsSnapshot | null,
  sessionId: string | null,
  connected: boolean,
  now: number,
): SessionMemoryPressureNotice | null {
  if (!snapshot || !sessionId) return null;
  const source = snapshot.sources.find((candidate) => candidate.session_id === sessionId);
  const pressure = source?.memory_pressure;
  const observedAt = pressure ? Date.parse(pressure.observed_at) : Number.NaN;
  if (!pressure?.assessment_available || !pressure.sustained || !Number.isFinite(observedAt)) {
    return null;
  }
  const sampleAge = Math.max(
    MIN_SAMPLE_AGE_MS,
    Math.min(MAX_SAMPLE_AGE_MS, snapshot.interval_seconds * 3_000),
  );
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
