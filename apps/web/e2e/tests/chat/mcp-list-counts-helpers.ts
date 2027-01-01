import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

const LIST_TOOL = "kandev: list_workflows_kandev";
const WORKSPACE_ID = "ws-list-counts-123456";
const STATUS_CALL_ID = "mcp-list-counts-status";
const ITEMS_CALL_ID = "mcp-list-counts-items";
const ENTRY_NAME = "Release workflow";

export type ListCountsMessageIds = {
  status: string;
  items: string;
};

function listMetadata(toolCallId: string, output: unknown) {
  return {
    status: "complete",
    tool_call_id: toolCallId,
    normalized: {
      kind: "generic",
      generic: {
        name: "other",
        input: { workspace_id: WORKSPACE_ID },
        output,
      },
    },
  };
}

export async function openListCountsSession({
  page,
  apiClient,
  seedData,
  title,
}: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  title: string;
}) {
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    description: "MCP list count transcript fixture",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "IDLE",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
  });
  const ws = watchWs(page);
  const sessionSubscriptionsReady = Promise.all([
    ws.waitForResponse("session.subscribe", {
      requestWhere: (payload) => payload.session_id === sessionId,
    }),
    ws.waitForResponse("session.conversation.subscribe", {
      requestWhere: (payload) => payload.session_id === sessionId,
    }),
  ]);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await sessionSubscriptionsReady;
  return { session, sessionId, ws };
}

function waitForListMessage(ws: WsWatcher, sessionId: string, toolCallId: string) {
  return ws.waitForEvent("session.message.added", {
    where: (payload) => {
      if (payload.session_id !== sessionId) return false;
      if (payload.content !== LIST_TOOL) return false;
      const metadata = payload.metadata;
      return (
        typeof metadata === "object" &&
        metadata !== null &&
        (metadata as Record<string, unknown>).tool_call_id === toolCallId
      );
    },
  });
}

function completedTurn(at: string) {
  return { newTurn: true, turnStartedAt: at, turnCompletedAt: at };
}

export async function seedListCountsMessages(
  apiClient: ApiClient,
  sessionId: string,
  ws: WsWatcher,
): Promise<ListCountsMessageIds> {
  const now = Date.now();
  const statusAdded = waitForListMessage(ws, sessionId, STATUS_CALL_ID);
  const status = await apiClient.seedSessionMessage(sessionId, {
    type: "tool_call",
    content: LIST_TOOL,
    authorType: "agent",
    ...completedTurn(new Date(now - 1_000).toISOString()),
    metadata: listMetadata(STATUS_CALL_ID, { success: true }),
  });
  await statusAdded;

  const itemsAdded = waitForListMessage(ws, sessionId, ITEMS_CALL_ID);
  const items = await apiClient.seedSessionMessage(sessionId, {
    type: "tool_call",
    content: LIST_TOOL,
    authorType: "agent",
    ...completedTurn(new Date(now).toISOString()),
    metadata: listMetadata(ITEMS_CALL_ID, {
      structuredContent: {
        workflows: [
          { id: "wf-release", name: ENTRY_NAME },
          { id: "wf-review", name: "Review workflow" },
        ],
        total: 2,
      },
    }),
  });
  await itemsAdded;

  return { status: status.messageId, items: items.messageId };
}

export async function expectListCountSummaries(
  page: Page,
  session: SessionPage,
  ids: ListCountsMessageIds,
) {
  const chat = session.activeChat();
  await chat
    .locator(`[data-activity-members~="${ids.status}"]`)
    .getByTestId("activity-toggle")
    .click();
  const statusRow = chat.locator(`[data-activity-entry="${ids.status}"]`);
  await expect(statusRow).toHaveCount(1);
  await expect(statusRow).toContainText("Kandev: List Workflows");
  await expect(statusRow).toContainText("Completed");
  await expect(statusRow.locator(`[title="${WORKSPACE_ID}"]`)).toBeVisible();
  await expect(statusRow).not.toContainText("0 workflows");

  await chat
    .locator(`[data-activity-members~="${ids.items}"]`)
    .getByTestId("activity-toggle")
    .click();
  const itemsRow = chat.locator(`[data-activity-entry="${ids.items}"]`);
  await expect(itemsRow).toHaveCount(1);
  await expect(itemsRow).toContainText("2 workflows");
  await expect(itemsRow.locator(`[title="${WORKSPACE_ID}"]`)).toBeVisible();
  await itemsRow.getByText("Kandev: List Workflows").click();
  await expect(itemsRow).toContainText(ENTRY_NAME);

  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}
