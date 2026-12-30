import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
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
  launch: () => Promise<{ taskId: string; sessionId: string }>,
) {
  const workspace = seed.workspaceId;
  const previous = await readPreviousSidebarViewState(api, workspace);
  const options = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const active = await api.createTask(workspace, "Status order build", options);
  const run = await api.seedTaskSession(active.id, {
    state: "RUNNING",
    agentProfileId: seed.agentProfileId,
  });
  await api.setPrimarySession(run.session_id);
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
        page_size: 2,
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
  try {
    const session = new SessionPage(page);
    const showRows = async () => {
      await session.waitForLoad();
      if (mobile) await openPhoneTaskSwitcher(page);
      return mobile ? page.getByRole("dialog", { name: "Tasks" }) : session.sidebar;
    };
    await page.goto(`/t/${active.id}`);
    const surface = await showRows();
    await expectSidebarRootOrder(surface, [active.id], [active.id]);
    const parked = await launch();
    const pair = [active.id, parked.taskId];
    const icon = surface
      .locator(`[data-task-row-id="${parked.taskId}"]`)
      .getByTestId("task-state-background-running");
    await expect(icon).toBeVisible({ timeout: 15000 });
    await expectSidebarRootOrder(surface, pair, pair);
    await api.addUserMessage(parked.taskId, parked.sessionId, "/parked-fixture 8s");
    await expect
      .poll(async () => (await api.getTaskSession(parked.sessionId)).session.state)
      .toBe("RUNNING");
    await expect(icon).toHaveCount(0);
    await expectSidebarRootOrder(surface, pair, [parked.taskId, active.id]);
    await expect(icon).toBeVisible({ timeout: 20000 });
    await expectSidebarRootOrder(surface, pair, pair);

    // Create a newer idle peer after the prompt updates last activity.
    const idle = await api.createTask(workspace, "Status order review", options);
    await api.updateTaskState(idle.id, "COMPLETED");
    const ids = [...pair, idle.id];
    await expectSidebarRootOrder(surface, ids, ids);
    await expect.poll(firstPage).toEqual(ids.slice(0, 2));
    const layout = mobile ? "phone" : "desktop";
    await prCapture.screenshot(layout + "-ordered", { locator: surface });
    await api.scriptBackgroundProbe(parked.sessionId, ["settled"]);
    await expect
      .poll(
        async () => (await api.getTaskSession(parked.sessionId)).session.parked_on_background_work,
      )
      .toBe(false);
    await expect(icon).toHaveCount(0, { timeout: 15000 });
    const settled = [active.id, idle.id, parked.taskId];
    await expectSidebarRootOrder(surface, ids, settled);
    await expect.poll(firstPage).toEqual(settled.slice(0, 2));
    await prCapture.screenshot(layout + "-settled", { locator: surface });
    await expect(page).toHaveURL(new RegExp(active.id));
    await page.reload();
    await expectSidebarRootOrder(await showRows(), ids, settled);
  } finally {
    await restoreSidebarViewState(api, workspace, previous);
  }
}
