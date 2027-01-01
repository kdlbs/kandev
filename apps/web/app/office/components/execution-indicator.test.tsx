import { cleanup, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it } from "vitest";

import { ExecutionIndicator } from "./execution-indicator";

afterEach(cleanup);

function renderIndicator(status: "todo" | "in_progress" | "in_review", isRunning = false) {
  return render(
    <TooltipProvider>
      <ExecutionIndicator status={status} isRunning={isRunning} />
    </TooltipProvider>,
  );
}

describe("ExecutionIndicator", () => {
  it("pulses a static icon through an HTML compositor target while live", () => {
    const { container } = renderIndicator("todo", true);

    const pulse = container.querySelector<HTMLElement>("[data-compositor-pulse]");
    expect(pulse).toBeTruthy();
    expect(pulse?.className).toContain("animate-pulse");
    expect(pulse?.querySelector("svg")?.getAttribute("class")).not.toContain("animate-pulse");
    expect(screen.getByText("Live")).toBeTruthy();
  });

  it("does not show Live for an idle in-progress task", () => {
    renderIndicator("in_progress");
    expect(screen.queryByText("Live")).toBeNull();
  });

  it("keeps the review state static", () => {
    const { container } = renderIndicator("in_review");

    expect(container.querySelector("[data-compositor-pulse]")).toBeNull();
    expect(screen.getByText("In review")).toBeTruthy();
  });
});
