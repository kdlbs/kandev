import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { watchWs, type WsFrame } from "../../helpers/causal-waits";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { SessionPage } from "../../pages/session-page";
import {
  expectSidebarRootOrder,
  readPreviousSidebarViewState,
  restoreSidebarViewState,
} from "./sidebar-running-first-activity-sort-helpers";

// The legacy launch creates a tracked job. End that job while the scripted
// process probe still reports live, leaving only host evidence.
export async function showProcessFallback(page: Page, apiClient: ApiClient, sessionId: string) {
  const processChip = page.getByTestId("background-process-chip");
  await expect(page.getByTestId("background-work-chip")).toBeVisible();
  await expect(processChip).toHaveCount(0);
  const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
  expect(workloads).toHaveLength(1);
  const [job] = workloads;
  if (!job) throw new Error("Missing detached job");
  await apiClient.recordBackgroundWorkload(sessionId, {
    work_id: job.work_id,
    title: job.title,
    kind: "shell",
    state: "ended",
    revision: (job.revision ?? 0) + 1,
  });
  await expect(processChip).toBeVisible();
  return processChip;
}

export async function checkLiveStatusOrder(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  { mobile, prCapture }: { mobile: boolean; prCapture: PrAssetCapture },
  launch: (
    beforeSettle?: (taskId: string) => Promise<void>,
  ) => Promise<{ taskId: string; sessionId: string }>,
) {
  const workspace = seed.workspaceId;
  const previous = await readPreviousSidebarViewState(api, workspace);
  const options = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const coveringTaskIds: string[] = [];
  for (let index = 0; index < 99; index += 1) {
    const task = await api.seedTask(workspace, `Status order cover ${index + 1}`, {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      state: "IN_PROGRESS",
    });
    coveringTaskIds.push(task.task_id);
  }
  const active = await api.createTask(workspace, "Status order build", options);
  const run = await api.seedTaskSession(active.id, {
    state: "RUNNING",
    agentProfileId: seed.agentProfileId,
  });
  await api.setPrimarySession(run.session_id);
  const coveringTask = coveringTaskIds[0];
  if (!coveringTask) throw new Error("Missing Status order page cover task");
  const id = "background-status";
  const sort = {
    key: "state",
    direction: "desc",
    then_by: [{ key: "lastActivityAt", direction: "desc" }],
  };
  const firstPage = async () => {
    const response = await api.rawRequest(
      "POST",
      `/api/v1/workspaces/${workspace}/sidebar/query?view=summary`,
      {
        sort,
        page_size: 100,
        filters: [{ dimension: "titleMatch", op: "matches", value: "Status order" }],
      },
    );
    expect(response.ok).toBe(true);
    const result: import("../../../lib/types/http").SidebarTaskPageResponse = await response.json();
    return result.entries.filter((row) => row.kind === "task").map((row) => row.task_id);
  };
  await api.saveUserSettings({
    sidebar_view_state: {
      workspace_id: workspace,
      active_view_id: id,
      draft: null,
      views: [
        {
          id,
          name: "Status order",
          filters: [
            { id: "status-title", dimension: "titleMatch", op: "matches", value: "Status order" },
          ],
          sort,
          group: "none",
          collapsed_groups: [],
        },
      ],
    },
  });
  const ws = watchWs(page);
  try {
    const session = new SessionPage(page);
    const showRows = async () => {
      await session.waitForLoad();
      if (mobile) await openPhoneTaskSwitcher(page);
      return mobile ? page.getByRole("dialog", { name: "Tasks" }) : session.sidebar;
    };
    const userSubscribed = ws.waitForResponse("user.subscribe");
    await page.goto(`/t/${active.id}`);
    await userSubscribed;
    const surface = await showRows();
    const initialPage = await firstPage();
    expect(initialPage).toHaveLength(100);
    expect(initialPage).toContain(active.id);
    expect(initialPage).toContain(coveringTask);
    await expectSidebarRootOrder(surface, [active.id, coveringTask], [active.id, coveringTask]);

    const taskCreated = ws.waitForEvent("task.created", {
      where: (payload) =>
        payload.title === "Status order tests" && payload.workspace_id === workspace,
    });
    let parkedUpdate: Promise<WsFrame> | undefined;
    const parked = await launch(async (taskId) => {
      parkedUpdate = ws.waitForEvent("task.updated", {
        where: (payload) =>
          payload.task_id === taskId && payload.parked_on_background_work === true,
      });
    });
    const created = await taskCreated;
    expect(created.payload.task_id).toBe(parked.taskId);
    if (!parkedUpdate) throw new Error("Parked transition wait was not armed before settle");
    const initialParked = await parkedUpdate;
    const initialParkedRevision = Number(initialParked.payload.parked_revision);
    expect(Number.isFinite(initialParkedRevision)).toBe(true);
    const parkedRow = surface.locator(`[data-task-row-id="${parked.taskId}"]`);
    const icon = surface
      .locator(`[data-task-row-id="${parked.taskId}"]`)
      .getByTestId("task-state-background-running");
    await expect.poll(firstPage).not.toContain(parked.taskId);
    await expect(parkedRow).toHaveCount(0);
    await expectSidebarRootOrder(
      surface,
      [active.id, coveringTask, parked.taskId],
      [active.id, coveringTask],
    );

    const coveringTaskSettled = ws.waitForEvent("task.updated", {
      where: (payload) => payload.task_id === coveringTask && payload.state === "COMPLETED",
    });
    await api.updateTaskState(coveringTask, "COMPLETED");
    await coveringTaskSettled;
    const promotedPage = await firstPage();
    expect(promotedPage).toHaveLength(100);
    expect(promotedPage.at(-1)).toBe(parked.taskId);
    expect(promotedPage).not.toContain(coveringTask);
    await expect(parkedRow).toBeVisible();
    await expectSidebarRootOrder(
      surface,
      [active.id, coveringTask, parked.taskId],
      [active.id, parked.taskId],
    );

    const resumed = ws.waitForEvent("task.updated", {
      where: (payload) =>
        payload.task_id === parked.taskId && payload.foreground_activity === "generating",
    });
    const resumedParkedClear = ws.waitForEvent("task.updated", {
      where: (payload) =>
        payload.task_id === parked.taskId &&
        payload.parked_on_background_work === false &&
        Number(payload.parked_revision) > initialParkedRevision,
    });
    const reparked = ws.waitForEvent("task.updated", {
      where: (payload) =>
        payload.task_id === parked.taskId &&
        payload.parked_on_background_work === true &&
        Number(payload.parked_revision) > initialParkedRevision,
    });
    await api.addUserMessage(parked.taskId, parked.sessionId, "/parked-fixture 8s");
    await Promise.all([resumed, resumedParkedClear]);
    await expect(icon).toHaveCount(0);
    await expectSidebarRootOrder(
      surface,
      [active.id, coveringTask, parked.taskId],
      [parked.taskId, active.id],
    );
    const reparkedUpdate = await reparked;
    const reparkedRevision = Number(reparkedUpdate.payload.parked_revision);
    await expect(icon).toBeVisible();
    await expectSidebarRootOrder(
      surface,
      [active.id, coveringTask, parked.taskId],
      [active.id, parked.taskId],
    );

    // Create a newer idle peer after the prompt updates last activity.
    const idle = await api.createTask(workspace, "Status order review", options);
    await api.updateTaskState(idle.id, "COMPLETED");
    const ids = [active.id, coveringTask, parked.taskId, idle.id];
    await expectSidebarRootOrder(surface, ids, [active.id, parked.taskId]);
    expect(await firstPage()).toContain(parked.taskId);
    const layout = mobile ? "phone" : "desktop";
    await prCapture.screenshot(layout + "-ordered", { locator: surface });
    const settledUpdate = ws.waitForEvent("task.updated", {
      where: (payload) =>
        payload.task_id === parked.taskId &&
        payload.parked_on_background_work === false &&
        Number(payload.parked_revision) > reparkedRevision,
    });
    await api.scriptBackgroundProbe(parked.sessionId, ["settled"]);
    await settledUpdate;
    await expect
      .poll(
        async () => (await api.getTaskSession(parked.sessionId)).session.parked_on_background_work,
      )
      .toBe(false);
    await expect(icon).toHaveCount(0);
    await expectSidebarRootOrder(surface, ids, [active.id, idle.id]);
    const settledPage = await firstPage();
    expect(settledPage).toContain(idle.id);
    expect(settledPage).not.toContain(parked.taskId);
    await prCapture.screenshot(layout + "-settled", { locator: surface });
    await expect(page).toHaveURL(new RegExp(active.id));
    await page.reload();
    const reloadedSurface = await showRows();
    await expectSidebarRootOrder(reloadedSurface, ids, [active.id, idle.id]);
    await expect(reloadedSurface.locator(`[data-task-row-id="${parked.taskId}"]`)).toHaveCount(0);
  } finally {
    await restoreSidebarViewState(api, workspace, previous);
  }
}
