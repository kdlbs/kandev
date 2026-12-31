import { describe, expect, it } from "vitest";
import type { SystemMetricsSnapshot } from "@/lib/types/system";
import { MetricsHistory, sessionHistoryKey } from "./system-metric-history";

// @covers AC-PLATFORM-RESOURCES-002.1
describe("MetricsHistory", () => {
  it("bounds storage, discards replays and evicts the least recently updated source", () => {
    const history = new MetricsHistory();
    for (let second = 1; second <= 1_800; second++) {
      for (let source = 0; source <= 10; source++) {
        history.append(source === 0 ? null : String(source), {
          time: second * 1000,
          interval: 1_000,
          cpu: second,
          memory: 0,
        });
      }
    }
    expect(history.allocatedBytes).toBe(237_600);
    history.append("10", { time: 1_800_000, interval: 1_000, cpu: -1, memory: 0 });
    expect(history.series("10", "cpu", 1_800_000, 900_000, 1000).at(-1)?.value).toBe(1800);
    history.append("replacement", { time: 1_801_000, interval: 1000, cpu: 0, memory: 0 });
    expect(history.series("1", "cpu", 1_801_000, 900_000, 30)).toEqual([]);
    history.clear();
    expect(history.allocatedBytes).toBe(0);
  });

  it("bounds and discards selected detail buffers", () => {
    const history = new MetricsHistory();
    for (let second = 1; second <= 200; second++) {
      history.appendDetail("process-a", { time: second * 1000, interval: 1000, cpu: second });
      history.appendDetail("process-b", { time: second * 1000, interval: 1000, cpu: second });
    }
    expect(history.allocatedBytes).toBe(2880);
    expect(history.detailSeries("process-a", "cpu", 200_000, 900_000, 1000)).toHaveLength(60);
    history.appendDetail("process-c", { time: 201_000, interval: 1000, cpu: 1 });
    expect(history.allocatedBytes).toBe(2880);
    expect(history.detailSeries("process-a", "cpu", 201_000, 900_000, 1000)).toEqual([]);
    history.clearDetails();
    expect(history.allocatedBytes).toBe(0);
  });

  it("preserves peaks, zeroes and gaps when reading a chart", () => {
    const history = new MetricsHistory();
    [1, 10, 0, undefined, 2, 1].forEach((value, i) => {
      history.append("run", { time: (i + 1) * 1000, interval: 1000, cpu: value });
    });
    history.disconnect();
    history.append("run", { time: 7000, interval: 1000, cpu: 3 });
    const points = history.series("run", "cpu", 7000, 7000, 1);
    expect(points.some((point) => point.value === 10)).toBe(true);
    expect(points.some((point) => point.value === 0)).toBe(true);
    expect(points.filter((point) => point.value === null)).toHaveLength(2);
    expect(history.series("run", "cpu", 100_000, 60_000, 100)).toEqual([]);
  });

  it("falls back to the snapshot time when a host sample time is zero or missing", () => {
    const time = Date.UTC(2026, 11, 30, 12, 0, 0);
    for (const observedAt of ["0001-01-01T00:00:00Z", undefined]) {
      const history = new MetricsHistory();
      const snapshot: SystemMetricsSnapshot = {
        timestamp: "2026-12-30T12:00:00Z",
        interval_seconds: 5,
        sources: [
          {
            id: "kandev-backend",
            label: "Kandev backend",
            kind: "backend",
            observed_at: observedAt,
            metrics: [
              { id: "cpu_percent", label: "CPU", unit: "%", value: 12, available: true },
              { id: "memory_percent", label: "Memory", unit: "%", value: 34, available: true },
            ],
          },
        ],
      };
      history.recordMachine(snapshot);
      expect(history.series(null, "cpu", time, 60_000, 100)).toEqual([{ time, value: 12 }]);
      expect(history.series(null, "memory", time, 60_000, 100)).toEqual([{ time, value: 34 }]);
    }
  });

  it("keeps the line when a quiet session speeds up, and breaks it on a late sample", () => {
    const history = new MetricsHistory();
    history.appendSession("s", "exec", { time: 1_000, interval: 10_000, cpu: 1 });
    history.appendSession("s", "exec", { time: 11_000, interval: 2_000, cpu: 2 });
    const gaps = () =>
      history
        .series(sessionHistoryKey("s", "exec"), "cpu", 30_000, 60_000, 100)
        .filter((point) => point.value === null);
    expect(gaps()).toHaveLength(0);
    history.appendSession("s", "exec", { time: 21_000, interval: 2_000, cpu: 3 });
    expect(gaps()).toHaveLength(1);
  });
});

// @covers AC-PLATFORM-RESOURCES-002.3
it("keeps a full trend for every watched session above ten", () => {
  const history = new MetricsHistory();
  const sessionIds = Array.from({ length: 17 }, (_, index) => `live-${index}`);
  for (let point = 1; point <= 61; point++) {
    for (const sessionId of sessionIds) {
      history.appendSession(sessionId, "exec-1", {
        time: point * 5_000,
        interval: 5_000,
        cpu: point,
      });
    }
  }
  for (let source = 1; source <= 11; source++) {
    history.append(`machine-${source}`, {
      time: 305_000,
      interval: 5_000,
      cpu: source,
    });
  }

  for (const sessionId of sessionIds) {
    expect(
      history
        .series(sessionHistoryKey(sessionId, "exec-1"), "cpu", 305_000, 300_000, 1_000)
        .filter((point) => point.value !== null),
    ).toHaveLength(61);
  }
  expect(history.series("machine-1", "cpu", 305_000, 300_000, 100)).toEqual([]);
  expect(history.series("machine-11", "cpu", 305_000, 300_000, 100)).toEqual([
    { time: 305_000, value: 11 },
  ]);
  expect(history.allocatedBytes).toBe(27 * 900 * 24);
});

// @covers AC-PLATFORM-RESOURCES-002.3
it("keeps seeded trends for every watched session above ten", () => {
  const history = new MetricsHistory();
  const sessionIds = Array.from({ length: 17 }, (_, index) => `seeded-${index}`);
  const samples = Array.from({ length: 61 }, (_, index) => ({
    time: (index + 1) * 5_000,
    cpu: index + 1,
  }));

  for (const sessionId of sessionIds) {
    history.seedSession(sessionId, "exec-1", {
      session_id: sessionId,
      execution_id: "exec-1",
      interval_seconds: 5,
      samples,
    });
  }

  for (const sessionId of sessionIds) {
    expect(
      history
        .series(sessionHistoryKey(sessionId, "exec-1"), "cpu", 305_000, 300_000, 1_000)
        .filter((point) => point.value !== null),
    ).toHaveLength(61);
  }
});

// @covers AC-PLATFORM-RESOURCES-002.1
it("drops earlier executions when a session reports a new execution", () => {
  const history = new MetricsHistory();
  const earlier = sessionHistoryKey("s1", "exec-1");
  const current = sessionHistoryKey("s1", "exec-2");
  history.appendSession("s1", "exec-1", { time: 5_000, interval: 5_000, cpu: 1 });
  history.appendSession("s1", "exec-1", { time: 10_000, interval: 5_000, cpu: 2 });
  history.appendSession("s1", "exec-2", { time: 15_000, interval: 5_000, cpu: 3 });

  expect(history.series(earlier, "cpu", 15_000, 60_000, 100)).toEqual([]);
  expect(history.series(current, "cpu", 15_000, 60_000, 100)).toEqual([{ time: 15_000, value: 3 }]);

  history.seedSession("s1", "exec-1", {
    interval_seconds: 5,
    samples: [{ time: 10_000, cpu: 99 }],
  });
  expect(history.series(current, "cpu", 15_000, 60_000, 100)).toEqual([{ time: 15_000, value: 3 }]);
});

it("seeds retained host and session readings, dropping duplicates and keeping gaps", () => {
  const history = new MetricsHistory();
  history.seedHost({
    interval_seconds: 5,
    samples: [
      { time: 5_000, cpu: 1, memory: 2 },
      { time: 5_000, cpu: 9, memory: 9 },
      { time: 20_000, cpu: 3, memory: 4 },
    ],
  });
  history.append(null, { time: 20_000, interval: 5_000, cpu: 99, memory: 99 });
  history.append(null, { time: 25_000, interval: 5_000, cpu: 5, memory: 6 });
  const host = history.series(null, "cpu", 25_000, 60_000, 100);
  expect(host.filter((point) => point.value !== null).map((point) => point.value)).toEqual([
    1, 3, 5,
  ]);
  expect(host.some((point) => point.value === null)).toBe(true);

  history.seedSession("s", "exec", {
    session_id: "s",
    execution_id: "exec",
    interval_seconds: 5,
    samples: [
      { time: 10_000, cpu: 0.5, memory: 100, read: 2, write: 3 },
      { time: 15_000, cpu: 0.75, memory: 200, read: 4, write: 5 },
    ],
  });
  const key = sessionHistoryKey("s", "exec");
  expect(history.series(key, "cpu", 15_000, 60_000, 100).map((point) => point.value)).toEqual([
    0.5, 0.75,
  ]);
  expect(history.series(key, "write", 15_000, 60_000, 100).map((point) => point.value)).toEqual([
    3, 5,
  ]);
});

it("draws 30-second history samples without gaps but keeps a real gap", () => {
  const history = new MetricsHistory();
  history.seedHost({
    interval_seconds: 30,
    samples: Array.from({ length: 10 }, (_, index) => ({
      time: (index + 1) * 30_000,
      cpu: index + 1,
    })),
  });
  const points = history.series(null, "cpu", 300_000, 300_000, 100);
  expect(points.filter((point) => point.value === null)).toHaveLength(0);
  expect(points.map((point) => point.value)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);

  const gapped = new MetricsHistory();
  gapped.seedHost({
    interval_seconds: 30,
    samples: [
      { time: 30_000, cpu: 1 },
      { time: 150_000, cpu: 2 },
    ],
  });
  expect(
    gapped.series(null, "cpu", 150_000, 180_000, 100).filter((point) => point.value === null),
  ).toHaveLength(1);
});

it("merges older seeded history when a live sample arrived first", () => {
  const history = new MetricsHistory();
  const key = sessionHistoryKey("s", "exec");
  history.appendSession("s", "exec", { time: 70_000, interval: 30_000, cpu: 3 });
  history.seedSession("s", "exec", {
    session_id: "s",
    execution_id: "exec",
    interval_seconds: 30,
    samples: [
      { time: 10_000, cpu: 1 },
      { time: 40_000, cpu: 2 },
      { time: 70_000, cpu: 99 },
    ],
  });
  const points = history.series(key, "cpu", 70_000, 90_000, 100);
  expect(points.filter((point) => point.value === null)).toHaveLength(0);
  expect(points.map((point) => point.value)).toEqual([1, 2, 3]);
});

// @covers AC-PLATFORM-RESOURCES-002.2
it("keeps joined readings joined and real gaps open when a reconnect reseeds history", () => {
  const history = new MetricsHistory();
  const key = sessionHistoryKey("s", "exec");
  const slots = (count: number) => ({
    interval_seconds: 5,
    samples: Array.from({ length: count }, (_, index) => ({ time: (index + 1) * 5_000, cpu: 1 })),
  });
  const gaps = (now: number) =>
    history.series(key, "cpu", now, 300_000, 1_000).filter((point) => point.value === null);

  history.seedSession("s", "exec", slots(20));
  for (let time = 102_000; time <= 120_000; time += 2_000) {
    history.appendSession("s", "exec", { time, interval: 2_000, cpu: 1 });
  }
  expect(gaps(120_000)).toHaveLength(0);

  history.disconnect();
  history.seedSession("s", "exec", slots(26));
  expect(gaps(130_000)).toHaveLength(0);

  history.appendSession("s", "exec", { time: 200_000, interval: 2_000, cpu: 1 });
  history.seedSession("s", "exec", slots(27));
  expect(gaps(200_000)).toHaveLength(1);
});
