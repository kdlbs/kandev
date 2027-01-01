import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

export async function openContextCompactionScenario(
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
      description: "/e2e:compaction",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  expect(sessionId).toBeTruthy();
  if (!sessionId) throw new Error("agent task did not return a session id");

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(session.chat.getByTestId("context-compaction-message")).toHaveCount(2, {
    timeout: 30_000,
  });
  await session.waitForChatIdle({ timeout: 30_000 });
  return { taskId: task.id, sessionId, session };
}

export async function openActiveContextCompactionScenario(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  releaseFile: string,
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: [
        'e2e:message("The agent is compacting context.")',
        'e2e:shell_result("pnpm test","Passed")',
        'e2e:compaction_start("compaction-live")',
        `e2e:await_file(${JSON.stringify(releaseFile)})`,
        'e2e:compaction_complete("compaction-live")',
      ].join("\n"),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  expect(sessionId).toBeTruthy();
  if (!sessionId) throw new Error("agent task did not return a session id");

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(session.chat.getByTestId("context-compaction-message")).toHaveCount(1, {
    timeout: 30_000,
  });
  const activeIndicator = session.chat.getByTestId("context-compaction-active-indicator");
  await expect(activeIndicator).toBeVisible({ timeout: 15_000 });
  await activeIndicator.scrollIntoViewIfNeeded();
  const prose = session.chat.getByText("The agent is compacting context.", { exact: true });
  const tools = session.chat.getByTestId("activity-toggle");
  const status = session.chat.getByTestId("context-compaction-status");
  await expect(prose).toBeVisible();
  await expect(tools).toBeVisible();
  const left = (row: Locator) => row.evaluate((el) => el.getBoundingClientRect().left);
  const start = await left(prose);
  expect(await left(tools)).toBeCloseTo(start, 0);
  expect(await left(status)).toBeCloseTo(start, 0);
  return { taskId: task.id, sessionId, session };
}

export async function persistedCompactions(apiClient: ApiClient, sessionId: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.flatMap((message) => {
    if (message.type !== "tool_call" || !message.metadata) return [];
    const normalized = message.metadata.normalized;
    if (!normalized || typeof normalized !== "object") return [];
    const payload = normalized as { kind?: unknown; context_compaction?: unknown };
    if (payload.kind !== "context_compaction" || !payload.context_compaction) return [];
    return [payload.context_compaction as Record<string, unknown>];
  });
}

export async function contextCompactionAlignment(card: Locator) {
  return card.evaluate((element) => {
    const status = element.querySelector<HTMLElement>('[data-testid="context-compaction-status"]');
    const grid = element.querySelector<HTMLElement>(
      '[data-testid="context-compaction-active-indicator"] .spinner-grid',
    );
    if (!status || !grid) throw new Error("Active compaction status geometry is unavailable");
    const statusRect = status.getBoundingClientRect();
    const gridRect = grid.getBoundingClientRect();
    const animationNames = Array.from(
      grid.querySelectorAll<HTMLElement>(".spinner-grid-cube"),
      (cube) => getComputedStyle(cube).animationName,
    );
    return {
      statusTop: statusRect.top,
      statusHeight: statusRect.height,
      statusCenterY: statusRect.top + statusRect.height / 2,
      gridTop: gridRect.top,
      gridHeight: gridRect.height,
      gridCenterY: gridRect.top + gridRect.height / 2,
      delta: Math.abs(
        statusRect.top + statusRect.height / 2 - (gridRect.top + gridRect.height / 2),
      ),
      animationNames,
    };
  });
}
