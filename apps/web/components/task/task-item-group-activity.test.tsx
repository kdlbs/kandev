import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { TaskItem } from "./task-item";

const TURN_FINISHED_ICON_TEST_ID = "task-state-turn-finished";
const RUNNING_ICON_TEST_ID = "task-state-running";
const BACKGROUND_ICON_TEST_ID = "task-state-background-running";
const WAITING_FOR_INPUT_ICON_TEST_ID = "task-state-waiting-for-input";
const PENDING_PERMISSION_ICON_TEST_ID = "task-state-pending-permission";
const INTERRUPTED_ICON_TEST_ID = "task-state-interrupted";
const YELLOW_SPINNER_CLASS = "text-yellow-500";
const GROUP_CHECK_TEST_ID = "task-state-group-check";
const GROUP_RING_DURATION_CLASS = "[animation-duration:3s]";

afterEach(() => cleanup());

function renderTaskItem(props: Partial<ComponentProps<typeof TaskItem>>) {
  return render(
    <StateProvider>
      <TooltipProvider>
        <TaskItem title="Parent" state="REVIEW" {...props} />
      </TooltipProvider>
    </StateProvider>,
  );
}

describe("TaskItem group activity ring", () => {
  it.each([
    ["turn finished", { state: "REVIEW" }, "Turn finished, awaiting instruction"],
    [
      "session ready",
      { state: "REVIEW", sessionState: "IDLE" },
      "Turn finished, awaiting instruction",
    ],
    ["workflow complete", { state: "COMPLETED", isOnLastWorkflowStep: true }, "Completed"],
    ["failed", { state: "FAILED", sessionState: "FAILED" }, "Failed"],
    ["cancelled", { state: "CANCELLED", sessionState: "CANCELLED" }, "Cancelled"],
  ] satisfies Array<[string, Partial<ComponentProps<typeof TaskItem>>, string]>)(
    "keeps the check inside a slow ring for a %s parent",
    (_name, props, stateLabel) => {
      renderTaskItem({ ...props, runningSubtaskCount: 2 });

      const icon = screen.getByRole("img", { name: `${stateLabel}. 2 subtasks working` });
      const ring = icon.querySelector("[data-compositor-spin]");
      expect(ring?.classList.contains(GROUP_RING_DURATION_CLASS)).toBe(true);
      expect(ring?.classList.contains(YELLOW_SPINNER_CLASS)).toBe(true);
      expect(ring?.contains(screen.getByTestId(GROUP_CHECK_TEST_ID))).toBe(false);
    },
  );

  it("shows the ring without a check for a parent that has not started", () => {
    renderTaskItem({ state: "TODO", runningSubtaskCount: 1 });
    expect(screen.getByRole("img", { name: "To do. 1 subtask working" })).toBeTruthy();
    expect(screen.queryByTestId(GROUP_CHECK_TEST_ID)).toBeNull();
  });

  it.each([
    ["running", { state: "IN_PROGRESS", sessionState: "RUNNING" }, RUNNING_ICON_TEST_ID],
    ["preparing", { state: "SCHEDULING" }, RUNNING_ICON_TEST_ID],
    ["background work", { foregroundActivity: "background" }, BACKGROUND_ICON_TEST_ID],
    ["clarification", { hasPendingClarification: true }, WAITING_FOR_INPUT_ICON_TEST_ID],
    ["permission", { hasPendingPermission: true }, PENDING_PERMISSION_ICON_TEST_ID],
    ["interrupted", { state: "TODO", interrupted: true }, INTERRUPTED_ICON_TEST_ID],
    ["removal", { isPendingRemoval: true }, "task-state-removal-pending"],
    ["no running subtasks", { runningSubtaskCount: 0 }, TURN_FINISHED_ICON_TEST_ID],
  ] satisfies Array<[string, Partial<ComponentProps<typeof TaskItem>>, string]>)(
    "keeps the existing icon for %s",
    (_name, props, testId) => {
      renderTaskItem({ runningSubtaskCount: 2, ...props });
      expect(screen.getByTestId(testId)).toBeTruthy();
      expect(screen.queryByTestId("task-state-group-working")).toBeNull();
    },
  );
});
