import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";

export async function openTaskWithStaleRecentStatus(page: Page, api: ApiClient, seed: SeedData) {
  const title = "Recently finished task";
  const { task_id: previousId } = await api.seedTask(seed.workspaceId, title, {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    state: "COMPLETED",
  });
  const { task_id: currentId } = await api.seedTask(
    seed.workspaceId,
    "Current task for switching",
    {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
    },
  );
  await page.addInitScript(
    ({ key, entry }) => {
      if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify([entry]));
    },
    {
      key: "kandev.recentTasks.v1",
      entry: {
        taskId: previousId,
        title,
        visitedAt: "2026-12-01T10:00:00Z",
        taskState: "IN_PROGRESS",
        sessionState: "RUNNING",
        workspaceId: seed.workspaceId,
      },
    },
  );
  await page.goto(`/t/${currentId}`);
  await expect(
    page.getByText("Current task for switching", { exact: true }).filter({ visible: true }).first(),
  ).toBeVisible();
  return { previousId, currentId };
}
