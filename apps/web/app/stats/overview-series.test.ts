import { describe, expect, it } from "vitest";
import { buildActivityGrid, buildCompletionSeries, mostProductiveWeekday } from "./overview-series";

const completed = [
  { date: "2025-12-30", completed_tasks: 1 },
  { date: "2025-12-31", completed_tasks: 0 },
  { date: "2026-01-01", completed_tasks: 2 },
  { date: "2026-01-02", completed_tasks: 0 },
];

describe("buildCompletionSeries", () => {
  it("keeps every day, including zero days, across a year change", () => {
    expect(buildCompletionSeries(completed, "day")).toEqual([
      { key: "2025-12-30", count: 1 },
      { key: "2025-12-31", count: 0 },
      { key: "2026-01-01", count: 2 },
      { key: "2026-01-02", count: 0 },
    ]);
  });

  it("groups by Monday-start week and month and preserves zero periods", () => {
    expect(buildCompletionSeries(completed, "week")).toEqual([{ key: "2025-12-29", count: 3 }]);
    expect(
      buildCompletionSeries(
        [
          { date: "2025-12-01", completed_tasks: 2 },
          { date: "2026-02-01", completed_tasks: 0 },
        ],
        "month",
      ),
    ).toEqual([
      { key: "2025-12", count: 2 },
      { key: "2026-01", count: 0 },
      { key: "2026-02", count: 0 },
    ]);
  });

  it("returns an empty series when there are no dates", () => {
    expect(buildCompletionSeries([], "day")).toEqual([]);
  });
});

describe("activity grid", () => {
  it("groups the same 112 days into Monday-start weeks for every period", () => {
    const days = Array.from({ length: 112 }, (_, index) => {
      const date = new Date(Date.UTC(2026, 0, 1 + index));
      return {
        date: date.toISOString().slice(0, 10),
        turn_count: 0,
        message_count: index === 111 ? 3 : 0,
        task_count: 0,
      };
    });

    const weeks = buildActivityGrid(days);

    expect(weeks.length).toBe(17);
    expect(weeks.flat().filter((day) => day !== null)).toHaveLength(112);
    expect(weeks[0]?.[0]).toBeNull();
    expect(
      weeks
        .at(-1)
        ?.filter((day) => day !== null)
        .at(-1)?.date,
    ).toBe(days.at(-1)?.date);
  });
});

describe("most productive weekday", () => {
  it("returns the earlier Monday-start weekday on a tie", () => {
    const result = mostProductiveWeekday([
      { date: "2026-01-05", completed_tasks: 2 },
      { date: "2026-01-08", completed_tasks: 2 },
    ]);
    expect(result).toBe(1);
  });

  it("does not name a weekday when no tasks were completed", () => {
    expect(mostProductiveWeekday([{ date: "2026-01-05", completed_tasks: 0 }])).toBeNull();
  });
});
