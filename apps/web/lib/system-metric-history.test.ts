import { describe, expect, it } from "vitest";
import { MetricsHistory } from "./system-metric-history";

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

  it("keeps the line when a quiet session speeds up, and breaks it on a late sample", () => {
    const history = new MetricsHistory();
    history.append("s", { time: 1_000, interval: 10_000, cpu: 1 });
    history.append("s", { time: 11_000, interval: 2_000, cpu: 2 });
    const gaps = () =>
      history.series("s", "cpu", 30_000, 60_000, 100).filter((point) => point.value === null);
    expect(gaps()).toHaveLength(0);
    history.append("s", { time: 21_000, interval: 2_000, cpu: 3 });
    expect(gaps()).toHaveLength(1);
  });
});
