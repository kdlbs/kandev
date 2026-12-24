import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import type { PRCIState } from "@/lib/types/github";
import { PRStatusGlyph } from "./pr-status-glyph";

afterEach(() => cleanup());

const RING = "pr-ci-progress-ring";
const CI_TEST_IDS: Record<Exclude<PRCIState, "none">, string> = {
  failed: "pr-ci-bubble-failed",
  failed_in_progress: "pr-ci-bubble-failed-in-progress",
  approval_required: "pr-ci-bubble-approval-required",
  attention: "pr-ci-bubble-attention",
  in_progress: "pr-ci-bubble-in-progress",
};

const APPROVAL_BUBBLE = "pr-ci-bubble-approval-required";
const CONFLICT_BADGE = "pr-merge-conflict-warning";
const ALL_CI_STATES: PRCIState[] = [
  "none",
  "failed",
  "failed_in_progress",
  "approval_required",
  "attention",
  "in_progress",
];

describe("PRStatusGlyph", () => {
  it("renders no upper-right element for none", () => {
    const { container } = render(<PRStatusGlyph ciState="none" />);
    for (const testId of Object.values(CI_TEST_IDS)) {
      expect(screen.queryByTestId(testId)).toBeNull();
    }
    expect(container.querySelector(".absolute.-right-1")).toBeNull();
  });

  it.each(Object.entries(CI_TEST_IDS))("renders the %s bubble", (state, testId) => {
    render(<PRStatusGlyph ciState={state as Exclude<PRCIState, "none">} />);
    expect(screen.getByTestId(testId)).not.toBeNull();
  });

  it("uses the shared amber token for approval and attention", () => {
    render(<PRStatusGlyph ciState="approval_required" />);
    expect(screen.getByTestId(APPROVAL_BUBBLE).className).toContain("text-[#D97706]");
    expect(screen.getByTestId(APPROVAL_BUBBLE).className).toContain("dark:text-[#FBBF24]");
  });

  it("retains the legacy approval test id", () => {
    render(<PRStatusGlyph ciState="approval_required" />);
    expect(screen.getByTestId(APPROVAL_BUBBLE).getAttribute("data-legacy-testid")).toBe(
      "pr-workflow-approval-warning",
    );
  });

  it("animates the progress ring only under motion-safe", () => {
    render(<PRStatusGlyph ciState="in_progress" />);
    const ring = screen.getByTestId("pr-ci-bubble-in-progress").firstElementChild;
    expect(ring?.className).toContain("motion-safe:animate-spin");
  });

  it("renders a conflict in the upper-right slot for either glyph size", () => {
    for (const size of ["task", "topbar"] as const) {
      const { container, rerender, unmount } = render(
        <PRStatusGlyph
          size={size}
          ciState="failed"
          hasMergeConflicts
          autoFixEnabled
          autoMergeEnabled
        />,
      );
      const glyph = within(container);

      for (const ciState of ALL_CI_STATES) {
        rerender(
          <PRStatusGlyph
            size={size}
            ciState={ciState}
            hasMergeConflicts
            autoFixEnabled
            autoMergeEnabled
          />,
        );
        const conflict = glyph.getByTestId(CONFLICT_BADGE);
        const baseGlyph = container.querySelector("span.relative.inline-flex.shrink-0");
        expect(conflict.parentElement).toBe(baseGlyph);
        for (const testId of Object.values(CI_TEST_IDS)) {
          expect(glyph.queryByTestId(testId)).toBeNull();
        }
        expect(glyph.getByTestId("pr-task-automation-auto-fix")).not.toBeNull();
        expect(glyph.getByTestId("pr-task-automation-auto-merge")).not.toBeNull();
      }

      for (const ciState of ALL_CI_STATES) {
        rerender(<PRStatusGlyph size={size} ciState={ciState} />);
        expect(glyph.queryByTestId(CONFLICT_BADGE)).toBeNull();
        const expectedBubble = ciState === "none" ? undefined : CI_TEST_IDS[ciState];
        for (const testId of Object.values(CI_TEST_IDS)) {
          expect(glyph.queryByTestId(testId) !== null).toBe(testId === expectedBubble);
        }
      }

      unmount();
    }
  });

  it("shows both enabled automation dots on the PR glyph", () => {
    render(<PRStatusGlyph autoFixEnabled autoMergeEnabled />);
    expect(screen.getByTestId("pr-task-automation-auto-fix")).not.toBeNull();
    expect(screen.getByTestId("pr-task-automation-auto-merge")).not.toBeNull();
  });

  it("keeps the topbar base glyph at 16px", () => {
    render(<PRStatusGlyph size="topbar" />);
    const glyph = document.querySelector(".relative.inline-flex.shrink-0");
    expect(glyph?.className).toContain("size-4");
  });
});

describe("PRStatusGlyph combined progress", () => {
  it("keeps the running ring fixed when a check fails", () => {
    const { rerender } = render(<PRStatusGlyph ciState="in_progress" />);
    const halo = () => screen.getByTestId(RING).parentElement!;
    const original = halo().className;
    rerender(<PRStatusGlyph ciState="failed_in_progress" />);
    expect(halo().className).toBe(original);
    expect(halo().querySelector("svg")).toBeNull();
    expect(screen.getByTestId(RING).className).toContain("text-red-500");
  });
  it("keeps a stationary center symbol below the arc", () => {
    render(<PRStatusGlyph ciState="approval_required" cornerHasProgress />);
    const badge = screen.getByTestId("pr-ci-bubble-approval-required");
    expect(badge.getAttribute("data-combined")).toBe("true");
    expect(badge.className).toContain("size-2.5");
    const ring = within(badge).getByTestId(RING);
    const symbol = screen.getByTestId("pr-ci-badge-symbol");
    expect(ring?.className).toContain("motion-safe:animate-spin");
    expect(symbol.className).not.toContain("animate-spin");
    expect(symbol.querySelector("svg")?.getAttribute("class")).toContain("size-1.5");
  });

  it("uses an 8px open arc and keeps the base glyph width", () => {
    render(<PRStatusGlyph ciState="attention" cornerHasProgress />);
    const ring = screen.getByTestId(RING);
    expect(ring.className).toContain("border-t-transparent");
    expect(ring.className).not.toContain("border-t-amber");
    const glyph = document.querySelector(".relative.inline-flex.shrink-0");
    expect(glyph?.className).toContain("size-3.5");
  });

  it("shows conflict progress as one combined corner", () => {
    render(
      <PRStatusGlyph count={2} hasMergeConflicts ciState="failed_in_progress" cornerHasProgress />,
    );
    const conflict = screen.getByTestId(CONFLICT_BADGE);
    expect(screen.queryByText("2")).toBeNull();
    expect(conflict.getAttribute("data-combined")).toBe("true");
    expect(within(conflict).queryByTestId(RING)).not.toBeNull();
    expect(screen.queryByTestId("pr-ci-bubble-failed-in-progress")).toBeNull();
  });

  it("keeps a static conflict when there is no concurrent activity", () => {
    render(<PRStatusGlyph hasMergeConflicts />);
    const conflict = screen.getByTestId(CONFLICT_BADGE);
    expect(conflict.getAttribute("data-combined")).toBeNull();
    expect(within(conflict).queryByTestId(RING)).toBeNull();
  });

  it("uses the open standalone spinner when progress is the only condition", () => {
    render(<PRStatusGlyph ciState="in_progress" cornerHasProgress />);
    const badge = screen.getByTestId("pr-ci-bubble-in-progress");
    expect(badge.className).toContain("size-2.5");
    const ring = screen.getByTestId(RING);
    expect(ring.className).toContain("size-2");
    expect(ring.className).toContain("border-t-transparent");
    expect(screen.queryByTestId("pr-ci-badge-symbol")).toBeNull();
  });
});
