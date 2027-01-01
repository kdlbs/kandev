import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  getWorkflowCompletion,
  retryWorkflowCompletion,
  selectWorkflowCompletionLink,
} from "@/lib/api/domains/workflow-completion-api";
import { formatTime } from "@/lib/i18n/formats";
import type { TaskStatusSummaryWorkflowCompletion } from "@/lib/types/task-status-summary";
import { WorkflowCompletionStatus } from "./workflow-completion-status";

const { CHOOSER_LABEL, LINK_LABEL } = vi.hoisted(() => ({
  CHOOSER_LABEL: "Choose linked pull request",
  LINK_LABEL: "PR #42: Implement workflow",
}));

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
        "workflows:workflowCompletionRetry": RETRY_LABEL,
        "workflows:workflowCompletionSelectLink": CHOOSER_LABEL,
        "workflows:workflowCompletionLinkDialog": CHOOSER_LABEL,
        "workflows:workflowCompletionClose": "Close",
        "workflows:workflowCompletionOffline": "Reconnect to check again",
        "workflows:workflowCompletionRefreshFailed": "Could not refresh workflow completion",
        "workflows:workflowCompletionAccess": "GitHub permission missing",
        "workflows:workflowCompletionViewPR": "View PR",
      })[key] ?? key,
  }),
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({ useTouchDrawer: () => false }));
vi.mock("@/lib/i18n/formats", () => ({ formatTime: vi.fn(() => "17:15") }));

const getSnapshot = vi.mocked(getWorkflowCompletion);
const retry = vi.mocked(retryWorkflowCompletion);
const selectLink = vi.mocked(selectWorkflowCompletionLink);
const formatRetryTime = vi.mocked(formatTime);
const RETRY_LABEL = "Check again";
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
  formatRetryTime.mockClear();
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
    fireEvent.click(screen.getByRole("button", { name: RETRY_LABEL }));

    await waitFor(() => expect(retry).toHaveBeenCalledWith("task-1", { version: "v4" }));
    await screen.findByText("Checks passed");
  });

  it("chooses a linked PR by opaque ID", async () => {
    getSnapshot.mockResolvedValue({
      summary: summary({ action: "select_change_request" }),
      version: "v4",
      actions: ["selection"],
      links: [{ id: "link-opaque-1", label: LINK_LABEL }],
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
    fireEvent.click(await screen.findByRole("combobox", { name: CHOOSER_LABEL }));
    fireEvent.click(await screen.findByRole("option", { name: LINK_LABEL }));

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

describe("WorkflowCompletionStatus recovery refresh", () => {
  it("keeps recovery actions when an equivalent summary object is refreshed", async () => {
    getSnapshot.mockResolvedValue({
      summary: summary({ action: "select_change_request" }),
      version: "v4",
      actions: ["selection"],
      links: [{ id: "link-opaque-1", label: LINK_LABEL }],
    });

    const view = render(
      <WorkflowCompletionStatus
        taskId="task-1"
        summary={summary({ action: "select_change_request" })}
      />,
    );
    fireEvent.click(await screen.findByRole("combobox", { name: CHOOSER_LABEL }));
    expect(await screen.findByRole("option", { name: LINK_LABEL })).toBeTruthy();

    view.rerender(
      <WorkflowCompletionStatus
        taskId="task-1"
        summary={summary({ action: "select_change_request" })}
      />,
    );

    expect(getSnapshot).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("option", { name: LINK_LABEL })).toBeTruthy();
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
      name: RETRY_LABEL,
    })) as HTMLButtonElement;
    await waitFor(() => expect(button.disabled).toBe(false));
    fireEvent.click(button);
    await waitFor(() => expect(retry).toHaveBeenCalledTimes(1));
    await screen.findByRole("alert");
    await waitFor(() => expect(button.disabled).toBe(false));
    expect(button.disabled).toBe(false);
  });
});

it.each([
  ["check_registration_unknown", "workflowCompletionRegistration"],
  ["workflow_approval_required", "workflowCompletionWorkflowApproval"],
  ["deployment_approval_required", "workflowCompletionDeploymentApproval"],
  ["approval_missing", "workflowCompletionReview"],
  ["required_check_running", "workflowCompletionRunning"],
  ["provider_read_failed", "workflowCompletionReadFailed"],
  ["checks_unknown", "workflowCompletionLoadFailed"],
  ["required_checks_unknown", "workflowCompletionNoChecks"],
  ["approval_unknown", "workflowCompletionReviewUnknown"],
  ["required_check_held", "workflowCompletionHeld"],
  ["required_check_failed", "workflowCompletionFailed"],
  ["required_check_not_current", "workflowCompletionOutdated"],
])("explains %s and clears stale evidence after reconnect", async (reason, key) => {
  const current = summary({ reason, url: "https://github.com/acme/widget/actions/runs/99" });
  getSnapshot
    .mockResolvedValueOnce({ summary: current, version: "v4", actions: ["retry"], links: [] })
    .mockResolvedValue({ version: "v5", actions: [], links: [] });
  render(<WorkflowCompletionStatus taskId="task-1" summary={current} />);
  await screen.findByText(RETRY_LABEL);
  expect(screen.getByText("workflows:" + key)).toBeTruthy();
  expect(screen.getByRole("link", { name: "workflows:workflowCompletionViewRun" })).toBeTruthy();
  fireEvent(window, new Event("online"));
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
});

it("keeps an independent wait when a condition read is empty", async () => {
  getSnapshot.mockResolvedValue({ version: "", actions: [], links: [] });
  const wait = summary({
    kind: "wait",
    state: "waiting",
    reason: "waiting_for_event",
    version: "wait:123",
  });
  await act(async () => {
    render(<WorkflowCompletionStatus taskId="task-1" summary={wait} />);
  });
  expect(screen.getByText("Waiting for required checks")).toBeTruthy();
});

it("renders linked PRs in browsers without URL.parse", async () => {
  const parse = URL.parse;
  Object.defineProperty(URL, "parse", { configurable: true, value: undefined });
  try {
    const linked = summary({ url: "https://github.com/acme/widget/pull/42" });
    getSnapshot.mockResolvedValue({ summary: linked, version: "v4", actions: [], links: [] });
    render(<WorkflowCompletionStatus taskId="task-1" summary={linked} />);
    expect(await screen.findByRole("link", { name: "View PR" })).toBeTruthy();
  } finally {
    Object.defineProperty(URL, "parse", { configurable: true, value: parse });
  }
});

it("shows permission advice only for the confirmed denial and respects exhausted retry timing", async () => {
  const denied = summary({
    reason: "checks_access_denied",
    url: "https://github.com/acme/widget/pull/42",
  });
  const exhausted = summary({
    state: "exhausted",
    version: "v5",
    reason: "budget_exhausted",
    retry_at: new Date(Date.now() + 60000).toISOString(),
  });
  getSnapshot
    .mockResolvedValueOnce({ summary: denied, version: "v4", actions: ["retry"], links: [] })
    .mockResolvedValueOnce({ summary: exhausted, version: "v5", actions: ["retry"], links: [] });
  const view = render(<WorkflowCompletionStatus taskId="task-1" summary={denied} />);
  await screen.findByText(RETRY_LABEL);
  expect(screen.getByText("GitHub permission missing")).toBeTruthy();
  expect(screen.getByRole("link", { name: "View PR" })).toBeTruthy();
  view.rerender(<WorkflowCompletionStatus taskId="task-1" summary={exhausted} />);
  await screen.findByText("workflows:workflowCompletionExhausted");
  const retryButton = (await screen.findByRole("button", {
    name: "Check again (17:15)",
  })) as HTMLButtonElement;
  expect(retryButton.disabled).toBe(true);
  expect(formatRetryTime).toHaveBeenCalledWith(Date.parse(exhausted.retry_at!));
});
