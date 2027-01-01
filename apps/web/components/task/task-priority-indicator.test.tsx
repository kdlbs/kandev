import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { getSessionStateIcon } from "@/lib/ui/state-icons";
import { TaskPriorityIndicator } from "./task-priority-indicator";

afterEach(cleanup);

function renderMedium(showMediumPriorityIcon: boolean) {
  const userSettings = { ...defaultState.userSettings, showMediumPriorityIcon };
  return render(
    <StateProvider initialState={{ userSettings }}>
      <TaskPriorityIndicator priority="medium" />
    </StateProvider>,
  );
}

describe("TaskPriorityIndicator", () => {
  it.each(["critical", "high", "low"] as const)("renders an indicator for %s", (priority) => {
    render(<TaskPriorityIndicator priority={priority} />);
    expect(screen.getByTestId("task-priority-indicator")).not.toBeNull();
  });

  it("renders nothing for medium, the default and majority case", () => {
    const { container } = renderMedium(false);
    expect(container.querySelector('[data-testid="task-priority-indicator"]')).toBeNull();
    expect(container.textContent).toBe("");
  });

  it("renders a labeled icon of its own shape for medium when the user turned it on", () => {
    const { container } = renderMedium(true);
    const medium = screen.getByRole("img", { name: "Priority Medium" }).querySelector("svg");
    expect(medium).not.toBeNull();

    for (const priority of ["critical", "high", "low"] as const) {
      const { container: other } = render(<TaskPriorityIndicator priority={priority} />);
      expect(other.querySelector("svg")?.innerHTML).not.toBe(medium?.innerHTML);
    }
    expect(container.textContent).toBe("");
  });

  it.each([undefined, null, "", "urgent"])(
    "renders nothing and no raw text for an unrecognized value (%s)",
    (priority) => {
      const { container } = render(<TaskPriorityIndicator priority={priority} />);
      expect(container.querySelector('[data-testid="task-priority-indicator"]')).toBeNull();
      expect(container.textContent).toBe("");
    },
  );

  it("renders a visually distinct treatment for each of critical, high and low", () => {
    const { container: critical } = render(<TaskPriorityIndicator priority="critical" />);
    const { container: high } = render(<TaskPriorityIndicator priority="high" />);
    const { container: low } = render(<TaskPriorityIndicator priority="low" />);

    expect(critical.querySelector("svg")?.outerHTML).not.toBe(high.querySelector("svg")?.outerHTML);
    expect(high.querySelector("svg")?.outerHTML).not.toBe(low.querySelector("svg")?.outerHTML);
    expect(critical.querySelector("svg")).not.toBeNull();
    expect(high.querySelector("svg")).not.toBeNull();
    expect(low.querySelector("svg")).not.toBeNull();
  });

  it("renders a Critical priority glyph distinct from a failed session", () => {
    const { container } = render(
      <>
        <TaskPriorityIndicator priority="critical" />
        {getSessionStateIcon("FAILED")}
      </>,
    );
    const [criticalSvg, failedSvg] = Array.from(container.querySelectorAll("svg"));

    expect(criticalSvg).toBeDefined();
    expect(failedSvg).toBeDefined();
    expect(criticalSvg.innerHTML).not.toBe(failedSvg.innerHTML);
  });

  it("gives the indicator an accessible name including the localized label", () => {
    render(<TaskPriorityIndicator priority="critical" />);
    expect(screen.getByRole("img", { name: /Critical/i })).not.toBeNull();
  });
});
