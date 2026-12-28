import { describe, expect, it } from "vitest";
import type { TaskWorkflowUsage, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import { mergeWorkflowUsagePage, metricShare, tickWorkflowUsage } from "./workflow-usage";

function measure(elapsed: number | undefined, cost?: string): WorkflowUsageMeasure {
  return {
    elapsed: elapsed === undefined ? undefined : { ms: elapsed },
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
          segments: [],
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

  it("puts older visits before newer ones without changing totals", () => {
    const merged = mergeWorkflowUsagePage(usage([{ id: "2" }], 1), usage([{ id: "1" }]));

    expect(merged.steps[0].visits.map((visit) => visit.id)).toEqual(["1", "2"]);
    expect(merged.hidden_visits).toBe(0);
    expect(merged.totals.elapsed?.ms).toBe(100);
  });

  it("advances elapsed time only while a visit is open", () => {
    const open = tickWorkflowUsage(usage([{ id: "1", current: true }]), 1000);
    const closed = tickWorkflowUsage(usage([{ id: "1" }]), 1000);

    expect([open.totals.elapsed?.ms, open.steps[0].visits[0].measure.elapsed?.ms]).toEqual([
      1100, 1100,
    ]);
    expect(closed.totals.elapsed?.ms).toBe(100);
  });
});
