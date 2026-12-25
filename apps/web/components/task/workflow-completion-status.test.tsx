import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  getWorkflowCompletion,
  retryWorkflowCompletion,
  selectWorkflowCompletionLink,
} from "@/lib/api/domains/workflow-completion-api";
import type { TaskStatusSummaryWorkflowCompletion } from "@/lib/types/task-status-summary";
import { WorkflowCompletionStatus } from "./workflow-completion-status";

vi.mock("@/lib/api/domains/workflow-completion-api", () => ({
  getWorkflowCompletion: vi.fn(),
  retryWorkflowCompletion: vi.fn(),
  selectWorkflowCompletionLink: vi.fn(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "workflows:workflowCompletionWaiting": "Waiting for required checks",
        "workflows:workflowCompletionChecking": "Checking workflow completion",
        "workflows:workflowCompletionBlocked": "Workflow completion is blocked",
        "workflows:workflowCompletionReady": "Checks passed",
        "workflows:workflowCompletionExpected": "Expected",
        "workflows:workflowCompletionObserved": "Observed",
        "workflows:workflowCompletionRetry": "Check again",
        "workflows:workflowCompletionSelectLink": "Choose linked pull request",
        "workflows:workflowCompletionLinkDialog": "Choose linked pull request",
        "workflows:workflowCompletionClose": "Close",
        "workflows:workflowCompletionOffline": "Reconnect to check again",
        "workflows:workflowCompletionRefreshFailed": "Could not refresh workflow completion",
        "workflows:workflowCompletionAccess": "Cannot read checks. Ask a maintainer for access.",
      })[key] ?? key,
  }),
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({ useTouchDrawer: () => false }));

const getSnapshot = vi.mocked(getWorkflowCompletion);
const retry = vi.mocked(retryWorkflowCompletion);
const selectLink = vi.mocked(selectWorkflowCompletionLink);
const NEW_EXPECTED_STATE = "New expected state";

function summary(
  overrides: Partial<TaskStatusSummaryWorkflowCompletion> = {},
): TaskStatusSummaryWorkflowCompletion {
  return {
    kind: "condition",
    state: "blocked",
    reason: "required_check_pending",
    expected: "A ready PR with required checks passing.",
    observed: "PR #42 is open; checks are still running.",
    action: "wait_for_checks",
    version: "v4",
    ...overrides,
  };
}

beforeEach(() => {
  getSnapshot.mockReset();
  retry.mockReset();
  selectLink.mockReset();
});

afterEach(cleanup);

describe("WorkflowCompletionStatus", () => {
  it("shows expected and observed state and retries with the current version", async () => {
    getSnapshot.mockResolvedValue({
      summary: summary(),
      version: "v4",
      actions: ["retry"],
      links: [],
    });
    retry.mockResolvedValue({
      operation_id: "operation-1",
      version: "v5",
      summary: summary({ state: "ready", version: "v5" }),
    });

    render(<WorkflowCompletionStatus taskId="task-1" summary={summary()} />);

    expect(await screen.findByTestId("task-workflow-completion-status")).toBeTruthy();
    expect(screen.getByText("A ready PR with required checks passing.")).toBeTruthy();
    expect(screen.getByText("PR #42 is open; checks are still running.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Check again" }));

    await waitFor(() => expect(retry).toHaveBeenCalledWith("task-1", { version: "v4" }));
    await screen.findByText("Checks passed");
  });

  it("chooses a linked PR by opaque ID", async () => {
    getSnapshot.mockResolvedValue({
      summary: summary({ action: "select_change_request" }),
      version: "v4",
      actions: ["selection"],
      links: [{ id: "link-opaque-1", label: "PR #42: Implement workflow" }],
    });
    selectLink.mockResolvedValue({
      operation_id: "operation-2",
      version: "v5",
      summary: summary({ state: "checking", version: "v5" }),
    });

    render(
      <WorkflowCompletionStatus
        taskId="task-1"
        summary={summary({ action: "select_change_request" })}
      />,
    );
    fireEvent.click(await screen.findByRole("combobox", { name: "Choose linked pull request" }));
    fireEvent.click(await screen.findByRole("option", { name: "PR #42: Implement workflow" }));

    await waitFor(() =>
      expect(selectLink).toHaveBeenCalledWith("task-1", {
        version: "v4",
        linkId: "link-opaque-1",
      }),
    );
  });

  it("ignores a recovery read started for an older summary version", async () => {
    let resolveOld!: (value: Awaited<ReturnType<typeof getWorkflowCompletion>>) => void;
    const oldRead = new Promise<Awaited<ReturnType<typeof getWorkflowCompletion>>>((resolve) => {
      resolveOld = resolve;
    });
    getSnapshot.mockReturnValueOnce(oldRead).mockResolvedValueOnce({
      summary: summary({ version: "v5", state: "ready", expected: NEW_EXPECTED_STATE }),
      version: "v5",
      actions: [],
      links: [],
    });

    const view = render(<WorkflowCompletionStatus taskId="task-1" summary={summary()} />);
    view.rerender(
      <WorkflowCompletionStatus
        taskId="task-1"
        summary={summary({ version: "v5", state: "ready", expected: NEW_EXPECTED_STATE })}
      />,
    );
    expect(await screen.findByText(NEW_EXPECTED_STATE)).toBeTruthy();

    await act(async () => {
      resolveOld({
        summary: summary({ expected: "Stale expected state" }),
        version: "v4",
        actions: ["retry"],
        links: [],
      });
      await oldRead;
    });

    expect(screen.queryByText("Stale expected state")).toBeNull();
    expect(screen.getByText(NEW_EXPECTED_STATE)).toBeTruthy();
  });
});

describe("WorkflowCompletionStatus pending recovery", () => {
  beforeEach(() => {
    getSnapshot.mockReset();
    retry.mockReset();
    selectLink.mockReset();
  });

  afterEach(cleanup);

  it("clears pending after a failed retry refresh so the action can run again", async () => {
    getSnapshot
      .mockResolvedValueOnce({
        summary: summary(),
        version: "v4",
        actions: ["retry"],
        links: [],
      })
      .mockRejectedValueOnce(new Error("offline"));
    retry.mockRejectedValueOnce(new Error("failed"));
    render(<WorkflowCompletionStatus taskId="task-1" summary={summary()} />);

    const button = (await screen.findByRole("button", {
      name: "Check again",
    })) as HTMLButtonElement;
    await waitFor(() => expect(button.disabled).toBe(false));
    fireEvent.click(button);
    await waitFor(() => expect(retry).toHaveBeenCalledTimes(1));
    await screen.findByRole("alert");
    await waitFor(() => expect(button.disabled).toBe(false));
    expect(button.disabled).toBe(false);
  });
});
