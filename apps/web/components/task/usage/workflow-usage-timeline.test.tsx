import { describe, expect, it } from "vitest";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import { timelineDomain, timelineSpan } from "./workflow-usage-timeline";

const at = (minute: number) => new Date(Date.UTC(2026, 0, 1, 10, minute)).toISOString();

describe("workflow usage timeline positions", () => {
  it("spans from the first entry to the open visit's snapshot time", () => {
    const usage = {
      as_of: at(60),
      steps: [
        {
          visits: [
            { entered_at: at(20), exited_at: at(30), segments: [] },
            { entered_at: at(40), current: true, segments: [] },
          ],
        },
        { visits: [{ entered_at: at(0), exited_at: at(20), segments: [] }] },
      ],
    } as unknown as TaskWorkflowUsage;

    expect(timelineDomain(usage)).toEqual({ from: Date.parse(at(0)), to: Date.parse(at(60)) });
  });

  it.each([
    ["at the recorded closing time", { closed_at: at(30), segments: [] }, 30],
    [
      "at the last recorded interval when the closing time is unknown",
      { segments: [], active_segments: [{ from: at(0), to: at(10) }] },
      10,
    ],
  ])("ends a closed task's last visit %s", (_, visit, minute) => {
    const usage = {
      as_of: at(60),
      steps: [{ visits: [{ entered_at: at(0), ...visit }] }],
    } as unknown as TaskWorkflowUsage;

    expect(timelineDomain(usage).to).toBe(Date.parse(at(minute)));
  });

  it("places recorded intervals at their real positions", () => {
    const domain = { from: Date.parse(at(0)), to: Date.parse(at(60)) };

    expect(timelineSpan({ from: at(15), to: at(30) }, domain)).toEqual({ left: 25, width: 25 });
    expect(timelineSpan({ from: at(45), to: at(90) }, domain)).toEqual({ left: 75, width: 25 });
  });

  it("draws nothing on an empty axis", () => {
    expect(timelineSpan({ from: at(0), to: at(1) }, { from: 0, to: 0 })).toEqual({
      left: 0,
      width: 0,
    });
  });
});
