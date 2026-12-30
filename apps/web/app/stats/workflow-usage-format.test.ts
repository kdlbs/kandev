import type { TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import type { WorkflowStatsStep } from "@/lib/types/workflow-usage";
import { stepCells } from "./workflow-usage-format";

// Echoes the key and its values, so that a cell shows which copy it uses.
const t = ((key: string, values?: Record<string, unknown>) =>
  values ? Object.values(values).join(" ") : key) as unknown as TFunction;

const step: WorkflowStatsStep = {
  key: "implement",
  tasks: 4,
  visits: 5,
  samples: 0,
  measure: {
    usage: {
      cost: { subcents: "80000", partial: true },
      tokens: {
        in: "3000",
        cached_read: "0",
        cached_write: "0",
        out: "1000",
        thought: "0",
        total: "4000",
      },
      events: 10,
      unpriced_events: 2,
      estimated_events: 0,
    },
    turns: 10,
    covered_turns: 10,
    unpriced_turns: 2,
    agent_time: { ms: 480_000 },
  },
};

describe("step cells", () => {
  it.each([
    ["cost", "$8.00+", "$2.00+"],
    ["time", "8", "2"],
    ["tokens", "4K", "1K"],
    ["turns", "10", "2.5"],
  ] as const)("shows the %s total and its amount per task", (metric, value, perTask) => {
    const cells = stepCells(t, step, step.measure, metric);

    expect([cells.value, cells.perTask, cells.share]).toEqual([value, perTask, "100%"]);
  });

  it("says when no finished visit was measured", () => {
    const cells = stepCells(t, { ...step, median_ms: 60_000 }, step.measure, "cost");

    expect([cells.typical, cells.slow]).toEqual(["1", "stats:workflows.noFinishedVisits"]);
  });
});
