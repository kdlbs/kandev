import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";

export type InterruptedUsageTotals = {
  tokens_total?: number;
  event_count?: number;
  coverage_complete?: boolean;
};

export async function readInterruptedUsageTotals(
  page: Page,
  taskId: string,
  sessionId: string,
): Promise<InterruptedUsageTotals | null> {
  const response = await page.request.get(
    `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage?view=display`,
  );
  if (!response.ok()) return null;
  return (await response.json()) as InterruptedUsageTotals;
}

export async function openInterruptedUsageTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "Reply briefly /with-usage",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The interrupted usage scenario task has no session");
  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await expect
    .poll(() => readInterruptedUsageTotals(page, task.id, sessionId), {
      timeout: 30_000,
      message: "Waiting for measured usage on the first turn",
    })
    .toMatchObject({ tokens_total: 150, event_count: 1, coverage_complete: true });
  return { taskId: task.id, sessionId, session };
}
