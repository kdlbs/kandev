import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { StateProvider } from "@/components/state-provider";
import type { HydrationState } from "@/lib/state/store";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { TaskItem } from "./task-item";

const PHONE_TASK_ID = "phone-task";
const PHONE_WORKFLOW_STEP_TITLE = "Review";
const MOBILE_TASK_ACTIVITY_TEST_ID = "mobile-task-activity";
const RUNNING_ICON_TEST_ID = "task-state-running";
const WAITING_FOR_INPUT_ICON_TEST_ID = "task-state-waiting-for-input";
const SIDEBAR_TASK_TIME_TEST_ID = "sidebar-task-time";

let previousWidth = 0;
let previousHeight = 0;
let previousMatchMedia = window.matchMedia;

beforeEach(() => {
  previousWidth = window.innerWidth;
  previousHeight = window.innerHeight;
  previousMatchMedia = window.matchMedia;
});

afterEach(() => {
  cleanup();
  Object.defineProperty(window, "innerWidth", { configurable: true, value: previousWidth });
  Object.defineProperty(window, "innerHeight", { configurable: true, value: previousHeight });
  window.matchMedia = previousMatchMedia;
});

function usePhoneViewport() {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
  Object.defineProperty(window, "innerHeight", { configurable: true, value: 844 });
  window.matchMedia = vi.fn((query: string) => {
    const matches = query.includes("pointer: coarse");
    return {
      media: query,
      matches,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
    } as unknown as MediaQueryList;
  });
}

function renderTaskItem(
  props: Partial<ComponentProps<typeof TaskItem>> = {},
  initialState: HydrationState = {},
) {
  return render(
    <StateProvider initialState={initialState}>
      <TooltipProvider>
        <TaskItem title="Needs answer" state="REVIEW" {...props} />
      </TooltipProvider>
    </StateProvider>,
  );
}

describe("TaskItem phone context", () => {
  it("shows step and request text without turning generic waiting into an attention icon", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      state: "WAITING_FOR_INPUT",
      sessionState: "IDLE",
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId("mobile-task-workflow-step").textContent).toBe(
      PHONE_WORKFLOW_STEP_TITLE,
    );
    expect(screen.getByTestId(MOBILE_TASK_ACTIVITY_TEST_ID).textContent).toBe("Idle");
    expect(screen.queryByTestId(WAITING_FOR_INPUT_ICON_TEST_ID)).toBeNull();
  });

  it("uses a yellow running icon and distinct Question label when input is pending", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      sessionState: "RUNNING",
      hasPendingClarification: true,
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId(MOBILE_TASK_ACTIVITY_TEST_ID).textContent).toContain("Question");
    expect(screen.getByTestId(RUNNING_ICON_TEST_ID).getAttribute("class")).toContain(
      "text-yellow-500",
    );
    expect(screen.queryByTestId(WAITING_FOR_INPUT_ICON_TEST_ID)).toBeNull();
  });

  it("keeps an idle session idle when its workflow task is still in progress", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      state: "IN_PROGRESS",
      sessionState: "IDLE",
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId(MOBILE_TASK_ACTIVITY_TEST_ID).textContent).toBe("Idle");
    expect(screen.queryByTestId(RUNNING_ICON_TEST_ID)).toBeNull();
  });

  it("uses the recorded wait reason ahead of the idle session label", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      state: "IN_PROGRESS",
      sessionState: "IDLE",
      waitReason: "wip_queue",
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId(MOBILE_TASK_ACTIVITY_TEST_ID).textContent).toBe(
      "Waiting for a step slot",
    );
  });

  it("uses the recorded wait reason when an in-progress task has no session projection", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      state: "IN_PROGRESS",
      waitReason: "wip_queue",
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId(MOBILE_TASK_ACTIVITY_TEST_ID).textContent).toBe(
      "Waiting for a step slot",
    );
    expect(screen.queryByTestId(RUNNING_ICON_TEST_ID)).toBeNull();
  });

  it("keeps running in the leading accessible spinner and omits the duplicate context label", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      state: "IN_PROGRESS",
      sessionState: "RUNNING",
      foregroundActivity: "generating",
      parkedOnBackgroundWork: true,
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
    });

    expect(screen.getByTestId(`mobile-task-context-${PHONE_TASK_ID}`).textContent).toBe(
      PHONE_WORKFLOW_STEP_TITLE,
    );
    expect(screen.queryByTestId(MOBILE_TASK_ACTIVITY_TEST_ID)).toBeNull();
    expect(screen.queryByText(/in progress/i)).toBeNull();
    expect(screen.queryByText("Idle")).toBeNull();
    const spinner = screen.getByTestId(RUNNING_ICON_TEST_ID);
    expect(spinner.className).toContain("text-yellow-500");
    expect(spinner.parentElement?.getAttribute("role")).toBe("img");
    expect(spinner.parentElement?.getAttribute("aria-label")).toMatch(/in progress/i);
  });
});

describe("TaskItem phone details", () => {
  it("keeps required workflow context while optional phone details are disabled", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      workflowStepTitle: PHONE_WORKFLOW_STEP_TITLE,
      updatedAt: "2026-07-24T00:00:00Z",
      repositoryPath: "acme/api",
      prInfo: { number: 42, state: "open" },
      taskRowPresentation: {
        detailsEnabled: false,
        detailOrder: ["pull_request_number", "repository", "relative_time"],
        visibleDetails: [],
        trailing: "none",
      },
    });

    expect(screen.getByTestId("mobile-task-workflow-step").textContent).toBe(
      PHONE_WORKFLOW_STEP_TITLE,
    );
    expect(screen.queryByTestId(SIDEBAR_TASK_TIME_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("sidebar-task-repository")).toBeNull();
    expect(screen.queryByText("#42")).toBeNull();
  });

  it("keeps configured phone details in their saved order", () => {
    usePhoneViewport();
    renderTaskItem({
      taskId: PHONE_TASK_ID,
      updatedAt: "2026-07-24T00:00:00Z",
      repositoryPath: "acme/api",
      prInfo: { number: 42, state: "open" },
      taskRowPresentation: {
        detailsEnabled: true,
        detailOrder: ["repository", "pull_request_number", "relative_time"],
        visibleDetails: ["repository", "pull_request_number", "relative_time"],
        trailing: "none",
      },
    });

    const repository = screen.getByTestId("sidebar-task-repository");
    const pullRequest = screen.getByText("#42");
    const relativeTime = screen.getByTestId(SIDEBAR_TASK_TIME_TEST_ID);
    expect(repository.compareDocumentPosition(pullRequest) & Node.DOCUMENT_POSITION_FOLLOWING).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(
      pullRequest.compareDocumentPosition(relativeTime) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });
});
