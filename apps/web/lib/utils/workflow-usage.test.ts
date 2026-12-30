import { describe, expect, it } from "vitest";
import type { TaskWorkflowUsage, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import {
  defaultUsageMetric,
  formatShare,
  mergeWorkflowUsagePage,
  metricAmount,
  metricShare,
  tickWorkflowUsage,
} from "./workflow-usage";

function measure(agentTime: number | undefined, cost?: string): WorkflowUsageMeasure {
  return {
    agent_time: agentTime === undefined ? undefined : { ms: agentTime },
    usage: {
      tokens: { in: "0", cached_read: "0", cached_write: "0", out: "0", thought: "0", total: "0" },
      cost: cost ? { subcents: cost } : undefined,
      events: 0,
      unpriced_events: 0,
      estimated_events: 0,
    },
    turns: 0,
    unpriced_turns: 0,
    covered_turns: 0,
  };
}

function usage(visits: { id: string; current?: boolean }[], hidden = 0): TaskWorkflowUsage {
  return {
    task_id: "task-1",
    as_of: "2026-12-28T10:00:00Z",
    session_count: 1,
    totals: measure(100),
    steps: [
      {
        key: "impl",
        measure: measure(100),
        visit_count: 2,
        visits: visits.map((visit) => ({
          ...visit,
          number: 1,
          entered_at: "2026-12-28T09:00:00Z",
          measure: measure(100),
          session_ids: [],
          agent_profile_ids: [],
          models: [],
        })),
      },
    ],
    visit_count: 2,
    hidden_visits: hidden,
    next_before: hidden ? "2" : undefined,
  };
}

describe("workflow usage values", () => {
  it("has no share for an unknown amount", () => {
    expect(metricShare(measure(undefined), measure(100), "time")).toBeNull();
    expect(metricShare(measure(100), measure(100), "cost")).toBeNull();
    expect(metricShare(measure(50, "1"), measure(100, "4"), "cost")).toBe(0.25);
  });

  it("distinguishes unrecorded tokens from a recorded zero", () => {
    const unrecorded = measure(100);
    expect(metricAmount(unrecorded, "tokens")).toBeNull();
    expect(
      metricAmount({ ...unrecorded, usage: { ...unrecorded.usage, events: 1 } }, "tokens"),
    ).toBe(0);
  });

  it("puts older visits before newer ones without changing totals", () => {
    const merged = mergeWorkflowUsagePage(usage([{ id: "2" }], 1), usage([{ id: "1" }]));

    expect(merged.steps[0].visits.map((visit) => visit.id)).toEqual(["1", "2"]);
    expect(merged.hidden_visits).toBe(0);
    expect(merged.totals.agent_time?.ms).toBe(100);
  });

  it("opens on cost only when there is some to compare", () => {
    expect(defaultUsageMetric(measure(100, "1"))).toBe("cost");
    expect(defaultUsageMetric(measure(100, "0"))).toBe("time");
    expect(defaultUsageMetric(measure(100))).toBe("time");
  });

  it("never rounds a small share down to zero", () => {
    expect([0, 0.004, 0.41].map(formatShare)).toEqual(["0%", "<1%", "41%"]);
  });

  it("advances agent time only in the current visit of a running task", () => {
    const open = usage([{ id: "1" }, { id: "2", current: true }]);
    const running = tickWorkflowUsage({ ...open, activity: "running" }, 1000);

    expect(running.totals.agent_time?.ms).toBe(1100);
    expect(running.steps[0].measure.agent_time?.ms).toBe(1100);
    expect(running.steps[0].visits.map((visit) => visit.measure.agent_time?.ms)).toEqual([
      100, 1100,
    ]);
    expect(tickWorkflowUsage({ ...open, activity: "waiting_for_user" }, 1000)).toEqual({
      ...open,
      activity: "waiting_for_user",
    });
    expect(tickWorkflowUsage(open, 1000)).toBe(open);
  });
});
