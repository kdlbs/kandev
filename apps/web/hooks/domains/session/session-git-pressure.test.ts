import { describe, expect, it } from "vitest";
import type { SystemMetricsSnapshot } from "@/lib/types/system";
import { getSessionMemoryPressureNotice } from "./session-git-pressure";

const NOW = Date.parse("2026-12-17T12:00:00.000Z");
const SESSION_ID = "session-1";
const OBSERVED_AT = new Date(NOW).toISOString();

function snapshot(
  overrides: {
    timestamp?: string;
    sessionId?: string;
    assessmentAvailable?: boolean;
    sustained?: boolean;
    observedAt?: string;
  } = {},
): SystemMetricsSnapshot {
  return {
    timestamp: overrides.timestamp ?? OBSERVED_AT,
    interval_seconds: 30,
    sources: [
      {
        id: "sprite-1",
        label: "Sprite",
        kind: "execution",
        session_id: overrides.sessionId ?? SESSION_ID,
        task_id: "task-1",
        metrics: [],
        memory_pressure: {
          observed_at: overrides.observedAt ?? OBSERVED_AT,
          assessment_available: overrides.assessmentAvailable ?? true,
          sustained: overrides.sustained ?? true,
        },
      },
    ],
  };
}

describe("per-session memory pressure notice", () => {
  it("marks a fresh sustained reading active for its owning session", () => {
    expect(getSessionMemoryPressureNotice(snapshot(), SESSION_ID, true, NOW)).toEqual({
      state: "active",
      observedAt: new Date(OBSERVED_AT),
    });
  });

  it("ignores an earlier execution in the same session", () => {
    expect(
      getSessionMemoryPressureNotice(snapshot(), SESSION_ID, true, NOW, "replacement"),
    ).toBeNull();
    expect(
      getSessionMemoryPressureNotice(snapshot(), SESSION_ID, true, NOW, "sprite-1")?.state,
    ).toBe("active");
  });

  it("keeps sustained old readings visible as stale", () => {
    const old = new Date(NOW - 11 * 60_000).toISOString();
    expect(
      getSessionMemoryPressureNotice(
        snapshot({ timestamp: old, observedAt: old }),
        SESSION_ID,
        true,
        NOW,
      ),
    ).toEqual({ state: "stale", observedAt: new Date(old) });
  });

  it("hides recovered, unavailable, and sibling-session readings", () => {
    expect(
      getSessionMemoryPressureNotice(snapshot({ sustained: false }), SESSION_ID, true, NOW),
    ).toBeNull();
    expect(
      getSessionMemoryPressureNotice(
        snapshot({ assessmentAvailable: false }),
        SESSION_ID,
        true,
        NOW,
      ),
    ).toBeNull();
    expect(
      getSessionMemoryPressureNotice(snapshot({ sessionId: "sibling" }), SESSION_ID, true, NOW),
    ).toBeNull();
  });

  it("labels a retained reading stale while the connection is unavailable", () => {
    expect(getSessionMemoryPressureNotice(snapshot(), SESSION_ID, false, NOW)).toEqual({
      state: "stale",
      observedAt: new Date(OBSERVED_AT),
    });
  });
});
