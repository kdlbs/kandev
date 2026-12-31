import { tabTo } from "../../helpers/keyboard-focus";
import type { Locator, Page } from "@playwright/test";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import { OfficeApiClient } from "../../helpers/office-api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  useCoordinatorParentLevel,
  type CoordinatorParentLevel,
} from "../../helpers/coordinator-level";
import { assertTarget, openPicker } from "./integrated-control-helpers";

type Context = {
  testPage: Page;
  backend: BackendContext;
  apiClient: ApiClient;
  seedData: SeedData;
};

async function kanbanBoards(apiClient: ApiClient, seedData: SeedData) {
  const { workspaces } = await apiClient.listWorkspaces();
  const kanban = workspaces.filter((workspace) => !workspace.office_workflow_id);
  const seed = kanban.find((workspace) => workspace.id === seedData.workspaceId);
  const other = kanban.find((workspace) => workspace.id !== seedData.workspaceId);
  if (!seed || !other) throw new Error("Expected two Kanban workspaces");
  return { seed, other };
}

async function createApprovalTask(apiClient: ApiClient, workspaceId: string, title: string) {
  const workflow = await apiClient.createWorkflow(workspaceId, `Approval flow ${title}`);
  const step = await apiClient.createWorkflowStep(workflow.id, "Approval", 0);
  await apiClient.updateWorkflowStep(step.id, { stage_type: "approval" });
  const task = await apiClient.seedTask(workspaceId, title, {
    workflow_id: workflow.id,
    workflow_step_id: step.id,
  });
  return { workflowId: workflow.id, taskId: task.task_id };
}

async function openOverviewDirect(page: Page) {
  await page.goto("/control/workspace-overview");
  const overview = page.getByTestId("workspace-overview");
  await expect(overview).toBeVisible();
  await expect(overview.getByRole("heading", { name: "Needs your attention" })).toBeVisible();
  return overview;
}

async function toggleRunning(page: Page, mobile: boolean, toggle: Locator) {
  if (mobile) {
    await assertTarget(toggle, true);
    await toggle.tap();
  } else {
    await tabTo(toggle);
    await page.keyboard.press("Enter");
  }
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
}

async function officeScope(context: Context, mobile: boolean, level: CoordinatorParentLevel) {
  const { testPage: page, backend, apiClient, seedData } = context;
  const release = await useCoordinatorParentLevel(backend, level, {
    KANDEV_FEATURES_OFFICE: "true",
  });
  const suffix = Date.now().toString(36);
  const officeName = `Overview Office ${suffix}`;
  let officeId: string | undefined;
  try {
    const { seed, other } = await kanbanBoards(apiClient, seedData);
    const officeApi = new OfficeApiClient(backend.baseUrl, backend.ensureReady);
    const onboarded = await officeApi.completeOnboarding({
      workspaceName: officeName,
      taskPrefix: `OV${suffix.slice(-2).toUpperCase()}`,
      agentName: "Overview CEO",
      agentProfileId: seedData.agentProfileId,
      executorPreference: "local_pc",
    });
    officeId = onboarded.workspaceId;
    const listed = await apiClient.listWorkspaces();
    expect(
      listed.workspaces.find((workspace) => workspace.id === officeId)?.office_workflow_id,
    ).toBeTruthy();

    await page.goto(`/kanban?workspace=${seedData.workspaceId}`);
    await openPicker(page, mobile);
    const entry = page.getByTestId("workspace-picker-workspace-overview");
    await expect(entry).toBeVisible();
    await expect(entry).toContainText("Kanban overview");
    await entry.click();
    await expect(page).toHaveURL(/\/control\/workspace-overview$/);
    const overview = page.getByTestId("workspace-overview");
    await expect(overview.getByTestId(`workspace-overview-row-${officeId}`)).toHaveCount(0);
    await expect(overview.getByTestId(`workspace-overview-row-${seed.id}`)).toBeVisible();
    await expect(overview.getByTestId(`workspace-overview-row-${other.id}`)).toBeVisible();
    await expect(overview.getByText(officeName, { exact: true })).toHaveCount(0);

    const activity = overview.getByRole("region", { name: "Recent activity (24 hours)" });
    const selector = activity.getByRole("combobox", { name: "Workspace" });
    const options = await selector.locator("option").allTextContents();
    expect(options).toHaveLength(2);
    expect(options).not.toContain(officeName);
    expect(options).toEqual(expect.arrayContaining([seed.name, other.name]));

    const officeTaskRead = await page.evaluate(async (workspaceId) => {
      const response = await fetch(
        `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/overview/tasks?filter=waiting`,
      );
      return response.status;
    }, officeId);
    expect(officeTaskRead).toBe(404);

    const sectionOrder = await overview.evaluate((element) => {
      const attention = element.querySelector('[data-testid="workspace-overview-attention"]');
      const running = element.querySelector('[data-testid="workspace-overview-running"]');
      const region = [...element.querySelectorAll("section")].find((section) =>
        section.querySelector("h2")?.textContent?.includes("Recent activity"),
      );
      return {
        attentionBeforeRunning: Boolean(
          attention &&
          running &&
          attention.compareDocumentPosition(running) & Node.DOCUMENT_POSITION_FOLLOWING,
        ),
        runningBeforeActivity: Boolean(
          running &&
          region &&
          running.compareDocumentPosition(region) & Node.DOCUMENT_POSITION_FOLLOWING,
        ),
      };
    });
    expect(sectionOrder.attentionBeforeRunning).toBe(true);
    expect(sectionOrder.runningBeforeActivity).toBe(true);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  } finally {
    await page.unrouteAll({ behavior: "ignoreErrors" });
    if (officeId) {
      const officeApi = new OfficeApiClient(backend.baseUrl, backend.ensureReady);
      await officeApi
        .deleteWorkspace(officeId, officeName)
        .catch(() => apiClient.deleteWorkspace(officeId!, officeName))
        .catch(() => undefined);
    }
    await release();
  }
}

async function attentionAndRunning(
  context: Context,
  mobile: boolean,
  prCapture: PrAssetCapture,
  level: CoordinatorParentLevel,
) {
  const { testPage: page, backend, apiClient, seedData } = context;
  const release = await useCoordinatorParentLevel(backend, level, {
    KANDEV_FEATURES_OFFICE: "false",
  });
  const suffix = Date.now().toString(36);
  const idleName = `Idle Board ${suffix}`;
  let idle: { id: string; name: string } | undefined;
  let workflowId: string | undefined;
  const taskIds: string[] = [];
  try {
    const { seed, other } = await kanbanBoards(apiClient, seedData);
    idle = await apiClient.createWorkspace(idleName);

    const blocked = await apiClient.seedTask(seedData.workspaceId, "Blocked without input wait", {
      state: "BLOCKED",
    });
    taskIds.push(blocked.task_id);
    const approval = await createApprovalTask(apiClient, other.id, "Awaiting approval review");
    workflowId = approval.workflowId;
    taskIds.push(approval.taskId);

    const twoSessions = await apiClient.seedTask(seedData.workspaceId, "Two running sessions");
    taskIds.push(twoSessions.task_id);
    await apiClient.seedAutomationTaskSession(twoSessions.task_id, "RUNNING", true);
    await apiClient.seedAutomationTaskSession(twoSessions.task_id, "RUNNING", false);
    const sameBoard = await apiClient.seedTask(
      seedData.workspaceId,
      "Another same-board running task",
    );
    taskIds.push(sameBoard.task_id);
    await apiClient.seedAutomationTaskSession(sameBoard.task_id, "RUNNING", true);
    const secondaryOnly = await apiClient.seedTask(other.id, "Secondary running session");
    taskIds.push(secondaryOnly.task_id);
    await apiClient.seedAutomationTaskSession(secondaryOnly.task_id, "IDLE", true);
    await apiClient.seedAutomationTaskSession(secondaryOnly.task_id, "RUNNING", false);

    const overview = await openOverviewDirect(page);
    const attention = overview.getByTestId("workspace-overview-attention");
    await expect(attention).toBeVisible();
    const blockedRow = attention.getByTestId(`workspace-overview-task-${blocked.task_id}`);
    await expect(blockedRow).toContainText("Blocked without input wait");
    await expect(blockedRow).toContainText(seed.name);
    await expect(blockedRow).toContainText("Blocked");
    const blockedLink = blockedRow.getByRole("link", { name: "Blocked without input wait" });
    await expect(blockedLink).toHaveAttribute("href", `/t/${blocked.task_id}`);
    const approvalRow = attention.getByTestId(`workspace-overview-task-${approval.taskId}`);
    await expect(approvalRow).toContainText("Awaiting approval review");
    await expect(approvalRow).toContainText(other.name);
    await expect(approvalRow).toContainText("Waiting for approval");
    const approvalLink = approvalRow.getByRole("link", { name: "Awaiting approval review" });
    await expect(approvalLink).toHaveAttribute("href", `/t/${approval.taskId}`);
    await expect(overview.getByTestId("workspace-overview-quiet")).toHaveCount(0);
    await assertTarget(blockedLink, mobile);

    const idleRow = overview.getByTestId(`workspace-overview-row-${idle.id}`);
    await expect(idleRow).toContainText(idleName);
    await expect(idleRow.locator("details")).toHaveJSProperty("open", false);

    const running = overview.getByTestId("workspace-overview-running");
    const toggle = running.getByTestId("workspace-overview-running-toggle");
    await expect(toggle).toContainText("3 tasks running");
    await expect(toggle).toContainText("across 2 boards");
    await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-kanban-overview-busy`);
    await toggleRunning(page, mobile, toggle);
    const details = running.getByTestId("workspace-overview-running-details");
    await expect(details).toBeVisible();
    await expect(
      running.getByTestId(`workspace-overview-running-board-${seedData.workspaceId}`),
    ).toContainText(seed.name);
    await expect(running.getByTestId(`workspace-overview-running-board-${other.id}`)).toContainText(
      other.name,
    );
    const runningA = running.getByTestId(`workspace-overview-running-task-${twoSessions.task_id}`);
    await expect(runningA).toHaveCount(1);
    await expect(runningA.getByRole("link", { name: "Two running sessions" })).toHaveAttribute(
      "href",
      `/t/${twoSessions.task_id}`,
    );
    const runningC = running.getByTestId(`workspace-overview-running-task-${sameBoard.task_id}`);
    await expect(
      runningC.getByRole("link", { name: "Another same-board running task" }),
    ).toHaveAttribute("href", `/t/${sameBoard.task_id}`);
    const runningB = running.getByTestId(
      `workspace-overview-running-task-${secondaryOnly.task_id}`,
    );
    await expect(runningB).toHaveCount(1);
    await expect(runningB.getByRole("link", { name: "Secondary running session" })).toHaveAttribute(
      "href",
      `/t/${secondaryOnly.task_id}`,
    );
    await expect(running.getByTestId(`workspace-overview-running-board-${idle.id}`)).toHaveCount(0);

    // Archive a task on the other board while the overview stays expanded.
    // The running count and board list should update from the real task event.
    await apiClient.archiveTask(secondaryOnly.task_id);
    await expect(toggle).toContainText("2 tasks running");
    await expect(toggle).toContainText("across 1 board");
    await expect(running.getByTestId(`workspace-overview-running-board-${other.id}`)).toHaveCount(
      0,
    );
    await expect(runningB).toHaveCount(0);
    await expect(runningA).toBeVisible();
    await expect(runningC).toBeVisible();

    // A second archive on the same board exercises the open details query:
    // the remaining task must stay visible after its sibling disappears.
    await apiClient.archiveTask(twoSessions.task_id);
    await expect(toggle).toContainText("1 task running");
    await expect(toggle).toContainText("across 1 board");
    await expect(runningA).toHaveCount(0);
    await expect(runningC).toBeVisible();

    const waitPattern = new RegExp(
      `/api/v1/workspaces/${other.id}/overview/tasks\\?filter=waiting`,
    );
    await page.route(waitPattern, (route) =>
      route.fulfill({ status: 503, json: { error: "unavailable" } }),
    );
    await overview.getByRole("button", { name: "Refresh" }).click();
    await expect(overview.getByTestId("workspace-overview-partial")).toBeVisible();
    await expect(attention.getByTestId(`workspace-overview-task-${blocked.task_id}`)).toContainText(
      "Blocked without input wait",
    );
    await expect(attention.getByTestId(`workspace-overview-task-${approval.taskId}`)).toHaveCount(
      0,
    );
    await expect(overview.getByTestId("workspace-overview-quiet")).toHaveCount(0);
    await page.unroute(waitPattern);
    await overview.getByRole("button", { name: "Retry" }).click();
    await expect(overview.getByTestId("workspace-overview-partial")).toHaveCount(0);
    await expect(attention.getByTestId(`workspace-overview-task-${approval.taskId}`)).toContainText(
      "Awaiting approval review",
    );

    await blockedLink.click();
    await expect(page).toHaveURL(new RegExp(`/t/${blocked.task_id}`));
    await page.goBack();
    await expect(page.getByTestId("workspace-overview")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  } finally {
    await page.unrouteAll({ behavior: "ignoreErrors" });
    for (const taskId of taskIds) {
      await apiClient.deleteTask(taskId).catch(() => undefined);
    }
    if (workflowId) await apiClient.deleteWorkflow(workflowId).catch(() => undefined);
    if (idle) await apiClient.deleteWorkspace(idle.id, idle.name).catch(() => undefined);
    await release();
  }
}

async function retryRunningDetails(page: Page, running: Locator, mobile: boolean) {
  const runningRead = /\/api\/v1\/workspaces\/[^/]+\/overview\/tasks\?filter=running/;
  await page.route(runningRead, (route) =>
    route.fulfill({ status: 503, json: { error: "unavailable" } }),
  );
  const toggle = running.getByTestId("workspace-overview-running-toggle");
  await toggleRunning(page, mobile, toggle);
  const details = running.getByTestId("workspace-overview-running-details");
  const retry = details.getByRole("button", { name: "Retry" });
  await expect(retry).toBeVisible();
  await page.unroute(runningRead);

  if (mobile) {
    await assertTarget(retry, true);
    await retry.tap();
  } else {
    await tabTo(retry);
    await page.keyboard.press("Enter");
    await expect(toggle).toBeFocused();
  }
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  const firstTask = details.getByRole("link").first();
  await expect(firstTask).toBeVisible();
  if (!mobile) {
    await page.keyboard.press("Tab");
    await expect(firstTask).toBeFocused();
  }
  return details;
}

async function quietAndFailure(
  context: Context,
  mobile: boolean,
  prCapture: PrAssetCapture,
  level: CoordinatorParentLevel,
) {
  const { testPage: page, backend, apiClient, seedData } = context;
  const release = await useCoordinatorParentLevel(backend, level, {
    KANDEV_FEATURES_OFFICE: "false",
  });
  const { other } = await kanbanBoards(apiClient, seedData);
  const taskIds: string[] = [];
  const waitPattern = new RegExp(`/api/v1/workspaces/${other.id}/overview/tasks\\?filter=waiting`);
  try {
    const overview = await openOverviewDirect(page);
    const quiet = overview.getByTestId("workspace-overview-quiet");
    await expect(quiet).toContainText("Nothing needs your attention across your 2 boards.");
    const running = overview.getByTestId("workspace-overview-running");
    await expect(running).toContainText("No tasks are running.");
    for (const workspaceId of [seedData.workspaceId, other.id]) {
      await expect(
        overview.getByTestId(`workspace-overview-row-${workspaceId}`).locator("details"),
      ).toHaveJSProperty("open", false);
    }
    await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-kanban-overview-quiet`);

    const runningA = await apiClient.seedTask(seedData.workspaceId, "Quiet board running A");
    taskIds.push(runningA.task_id);
    await apiClient.seedAutomationTaskSession(runningA.task_id, "RUNNING", true);
    const runningB = await apiClient.seedTask(seedData.workspaceId, "Quiet board running B");
    taskIds.push(runningB.task_id);
    await apiClient.seedAutomationTaskSession(runningB.task_id, "RUNNING", false);

    await page.reload();
    await expect(overview.getByTestId("workspace-overview-quiet")).toContainText(
      "Nothing needs your attention across your 2 boards.",
    );
    const refreshedRunning = overview.getByTestId("workspace-overview-running");
    const toggle = refreshedRunning.getByTestId("workspace-overview-running-toggle");
    await expect(toggle).toContainText("2 tasks running");
    await expect(toggle).toContainText("across 1 board");
    const details = await retryRunningDetails(page, refreshedRunning, mobile);
    if (!mobile) await prCapture.screenshot("desktop-kanban-overview-retry-focus");
    await expect(details.getByRole("link", { name: "Quiet board running A" })).toHaveAttribute(
      "href",
      `/t/${runningA.task_id}`,
    );
    await expect(details.getByRole("link", { name: "Quiet board running B" })).toHaveAttribute(
      "href",
      `/t/${runningB.task_id}`,
    );

    await page.route(waitPattern, (route) =>
      route.fulfill({ status: 503, json: { error: "unavailable" } }),
    );
    await overview.getByRole("button", { name: "Refresh" }).click();
    await expect(overview.getByTestId("workspace-overview-partial")).toBeVisible();
    await expect(overview.getByTestId("workspace-overview-quiet")).toHaveCount(0);
    await page.unroute(waitPattern);
    await overview.getByRole("button", { name: "Retry" }).click();
    await expect(overview.getByTestId("workspace-overview-partial")).toHaveCount(0);
    await expect(overview.getByTestId("workspace-overview-quiet")).toContainText(
      "Nothing needs your attention across your 2 boards.",
    );
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  } finally {
    await page.unrouteAll({ behavior: "ignoreErrors" });
    for (const taskId of taskIds) {
      await apiClient.deleteTask(taskId).catch(() => undefined);
    }
    await release();
  }
}

export function kanbanOverviewOfficeScopeCase(mobile: boolean) {
  test("scopes Kanban overview and activity to eligible boards when Office and Coordinator are disabled", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    await officeScope({ testPage, backend, apiClient, seedData }, mobile, "disabled");
  });
}

export function kanbanOverviewAttentionAndRunningCase(mobile: boolean) {
  test("leads with attention tasks and expands distinct running tasks at the E2E default Coordinator level", async ({
    testPage,
    backend,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await attentionAndRunning(
      { testPage, backend, apiClient, seedData },
      mobile,
      prCapture,
      "default",
    );
  });
}

export function kanbanOverviewQuietAndFailureCase(mobile: boolean) {
  test("shows quiet states only from complete reads and recovers after a failed board at Proposals", async ({
    testPage,
    backend,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await quietAndFailure(
      { testPage, backend, apiClient, seedData },
      mobile,
      prCapture,
      "proposals",
    );
  });
}
