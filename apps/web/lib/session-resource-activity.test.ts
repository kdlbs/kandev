import { describe, expect, it } from "vitest";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { IDLE_ACTIVITY, stepResourceActivity } from "./session-resource-activity";

const MIB = 1024 * 1024;

function frame(overrides: Partial<SessionResourceFrame> = {}): SessionResourceFrame {
  return {
    generation: 1,
    session_id: "s",
    observed_at: "2026-01-01T00:00:00Z",
    interval_seconds: 2,
    available: true,
    memory_limit_bytes: 8192 * MIB,
    totals: { cpu_cores: 0, memory_bytes: 1060 * MIB },
    workload: { memory_bytes: 0 },
    ...overrides,
  };
}

function run(frames: Array<[number, SessionResourceFrame]>) {
  return frames.reduce(
    (state, [receivedAt, value]) => stepResourceActivity(state, { frame: value, receivedAt }),
    IDLE_ACTIVITY,
  );
}

describe("stepResourceActivity", () => {
  const busy = frame({ totals: { cpu_cores: 0.4, memory_bytes: 1060 * MIB } });

  // @covers AC-PLATFORM-RESOURCES-003.2
  it("ignores idle agent and MCP memory but reveals CPU, disk and workload memory", () => {
    expect(run([[1, frame()]]).active).toBe(false);
    expect(run([[1, busy]]).active).toBe(true);
    const disk = frame({ totals: { cpu_cores: 0, write_bytes_per_second: 2 * MIB } });
    expect(run([[1, disk]]).active).toBe(true);
    expect(run([[1, frame({ workload: { memory_bytes: 500 * MIB } })]]).active).toBe(true);
    const unknownLimit = frame({
      memory_limit_bytes: null,
      workload: { memory_bytes: 900 * MIB },
    });
    expect(run([[1, unknownLimit]]).active).toBe(false);
  });

  it("hides only after ten continuous quiet seconds", () => {
    expect(
      run([
        [1_000, busy],
        [3_000, frame()],
        [12_000, frame()],
      ]).active,
    ).toBe(true);
    expect(
      run([
        [1_000, busy],
        [3_000, frame()],
        [13_000, frame()],
      ]).active,
    ).toBe(false);
    const between = frame({ totals: { cpu_cores: 0.07 } });
    expect(
      run([
        [1_000, busy],
        [3_000, frame()],
        [9_000, between],
        [14_000, frame()],
      ]).active,
    ).toBe(true);
  });

  it("drops activity when the reading is unavailable", () => {
    expect(
      run([
        [1, busy],
        [2, frame({ available: false })],
      ]).active,
    ).toBe(false);
  });
});
