import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { UsageSplitBar } from "./workflow-usage-bar";

afterEach(cleanup);

const marks = [
  { key: "a", name: "Analysis", text: "$1.00, 25%", value: 1, className: "bg-a" },
  { key: "b", name: "Implement", text: "$3.00, 75%", note: "Dec 28", value: 3, className: "bg-b" },
  { key: "c", name: "Review", text: "$0.00, 0%", value: 0, className: "bg-c" },
];

describe("UsageSplitBar", () => {
  it("names each part on focus and hover, and is a single tab stop", async () => {
    render(
      <TooltipProvider>
        <UsageSplitBar label="Cost by step" marks={marks} />
      </TooltipProvider>,
    );
    const parts = screen.getAllByRole("img");
    expect(parts.map((part) => part.getAttribute("aria-label"))).toEqual([
      "Analysis: $1.00, 25%",
      "Implement: $3.00, 75%, Dec 28",
    ]);
    expect(parts.map((part) => part.tabIndex)).toEqual([0, -1]);

    fireEvent.focus(parts[0]);
    expect((await screen.findByRole("tooltip")).textContent).toContain("Analysis $1.00, 25%");
    fireEvent.keyDown(parts[0], { key: "ArrowRight" });
    expect(document.activeElement).toBe(parts[1]);
    expect(parts.map((part) => part.tabIndex)).toEqual([-1, 0]);
    expect(screen.getByRole("tooltip").textContent).toContain("Implement $3.00, 75%");

    fireEvent.blur(parts[1]);
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.click(parts[0]);
    expect(screen.getByRole("tooltip").textContent).toContain("Analysis");
  });
});
