import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TaskWorkflowUsage, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";
import { WorkflowUsageSteps } from "./workflow-usage-steps";
import { WorkflowUsageTable } from "./workflow-usage-table";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) => select({ agentProfiles: { items: [] } }),
}));
afterEach(cleanup);

function measure(subcents: number): WorkflowUsageMeasure {
  const tokens = { in: "0", cached_read: "0", cached_write: "0", out: "0", thought: "0" };
  return {
    usage: {
      tokens: { ...tokens, total: "0" },
      cost: { subcents: String(subcents) },
      events: 1,
      unpriced_events: 0,
      estimated_events: 0,
    },
    turns: 1,
    unpriced_turns: 0,
    covered_turns: 1,
  };
}

const usage = {
  totals: measure(50_000),
  steps: [
    {
      key: "impl",
      name: "Implement",
      measure: measure(50_000),
      visit_count: 0,
      visits: [],
      unresolved: measure(30_000),
    },
  ],
} as unknown as TaskWorkflowUsage;

describe("step work without a visit", () => {
  it.each([
    ["compact steps", <WorkflowUsageSteps key="steps" usage={usage} metric="cost" />],
    ["full table", <WorkflowUsageTable key="table" usage={usage} metric="cost" />],
  ])("is shown separately in the %s", (_, view) => {
    render(view);
    fireEvent.click(screen.getByRole("button", { name: /Implement/ }));
    const row = screen.getByTestId("workflow-usage-unresolved");
    expect(within(row).getByText("Not tied to a visit")).toBeTruthy();
    expect(row.textContent).toContain("$3.00");
  });
});
