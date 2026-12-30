import { describe, expect, it } from "vitest";
import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import { workloadDurationSeconds, workloadElapsedSeconds, workloadStartedAt } from "./timing";

const STARTED_AT = "2026-12-01T11:00:00Z";
const FINISHED_AT = "2026-12-01T11:03:05Z";
const NOW = Date.parse("2026-12-01T11:02:14Z");

function workload(overrides: Partial<WorkloadRunObservation>): WorkloadRunObservation {
  return {
    work_id: "work-1",
    kind: "shell",
    title: "Build",
    state: "running",
    capabilities: {
      discovery: "",
      output: "",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function timing(overrides: Partial<WorkloadRunObservation>) {
  const job = workload(overrides);
  return {
    start: workloadStartedAt(job),
    elapsed: workloadElapsedSeconds(job, NOW),
    duration: workloadDurationSeconds(job),
  };
}

// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.2
// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.3
// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
describe("workload timing", () => {
  const start = Date.parse(STARTED_AT);

  it.each<[RunState, number | null, number | null]>([
    ["running", 134, null],
    ["waiting", 134, null],
    ["completed", null, 185],
    ["failed", null, 185],
    ["interrupted", null, 185],
    ["ended", null, null],
    ["unknown", null, null],
  ])("derives the values a %s job can establish", (state, elapsed, duration) => {
    expect(timing({ state, started_at: STARTED_AT, finished_at: FINISHED_AT })).toEqual({
      start,
      elapsed,
      duration,
    });
  });

  it.each([undefined, null, "0", "2026-02-30T00:00:00Z"])(
    "omits all timing for the start %s",
    (started_at) => {
      const none = { start: null, elapsed: null, duration: null };
      expect(timing({ started_at })).toEqual(none);
      expect(timing({ state: "completed", started_at, finished_at: FINISHED_AT })).toEqual(none);
    },
  );

  it("omits elapsed time until a future start is reached", () => {
    const future = "2026-12-01T11:02:15Z";
    expect(timing({ started_at: future })).toMatchObject({
      start: Date.parse(future),
      elapsed: null,
    });
    expect(workloadElapsedSeconds(workload({ started_at: future }), Date.parse(future))).toBe(0);
  });

  it.each([undefined, null, "yesterday", "2026-12-01T10:59:59.999999999Z"])(
    "omits the duration for the finish %s",
    (finished_at) => {
      expect(timing({ state: "completed", started_at: STARTED_AT, finished_at })).toEqual({
        start,
        elapsed: null,
        duration: null,
      });
    },
  );
});
