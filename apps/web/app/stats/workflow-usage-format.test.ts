import { describe, expect, it } from "vitest";
import type { WorkflowStatsStep } from "@/lib/types/workflow-usage";
import { phoneDivisor, phoneValue } from "./workflow-usage-format";

function step(overrides: {
  tasks: number;
  subcents: number;
  tokens: number;
  turns: number;
  elapsedMs: number;
  activeMs: number;
  waitingMs: number;
}): WorkflowStatsStep {
  return {
    key: "implement",
    tasks: overrides.tasks,
    measure: {
      usage: {
        cost: { subcents: String(overrides.subcents), partial: false },
        tokens: { total: String(overrides.tokens) },
      },
      turns: overrides.turns,
      elapsed: { ms: overrides.elapsedMs },
      active: { ms: overrides.activeMs },
      waiting: { ms: overrides.waitingMs },
    },
  } as unknown as WorkflowStatsStep;
}

describe("phone bar values", () => {
  const busy = step({
    tasks: 4,
    subcents: 800,
    tokens: 4000,
    turns: 8,
    elapsedMs: 40_000,
    activeMs: 10_000,
    waitingMs: 5_000,
  });
  const quiet = step({
    tasks: 1,
    subcents: 300,
    tokens: 900,
    turns: 2,
    elapsedMs: 20_000,
    activeMs: 6_000,
    waitingMs: 2_000,
  });

  it("uses totals in totals mode and per-task averages in per-task mode", () => {
    expect(phoneDivisor("totals", busy)).toBe(1);
    expect(phoneDivisor("perTask", busy)).toBe(4);
    expect(phoneValue("cost", busy, "totals")).toBe(800);
    expect(phoneValue("cost", busy, "perTask")).toBe(200);
    expect(phoneValue("tokens", busy, "perTask")).toBe(1000);
    expect(phoneValue("turns", busy, "perTask")).toBe(2);
  });

  it("orders bars the same way as the per-task labels", () => {
    // Totals favour the busy step, but per-task averages favour the quiet one.
    expect(phoneValue("cost", busy, "totals")).toBeGreaterThan(phoneValue("cost", quiet, "totals"));
    expect(phoneValue("cost", busy, "perTask")).toBeLessThan(phoneValue("cost", quiet, "perTask"));
  });

  it("draws elapsed time for the time metric, matching its label", () => {
    expect(phoneValue("time", busy, "totals")).toBe(40_000);
    expect(phoneValue("time", busy, "perTask")).toBe(10_000);
    expect(phoneValue("time", quiet, "totals")).toBe(20_000);
  });

  it("treats a task-less step as one task in per-task mode", () => {
    const empty = step({
      tasks: 0,
      subcents: 0,
      tokens: 0,
      turns: 0,
      elapsedMs: 0,
      activeMs: 0,
      waitingMs: 0,
    });
    expect(phoneDivisor("perTask", empty)).toBe(1);
  });
});
