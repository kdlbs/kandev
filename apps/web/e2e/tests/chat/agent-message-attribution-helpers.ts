import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import type { SessionSlice, QueuedMessage } from "../../../lib/state/slices/session/types";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { waitForSessionState } from "../../helpers/session";
import { waitForStableActiveSession } from "../../helpers/session-store";
import { SessionPage } from "../../pages/session-page";

export const SAME_TASK_QUEUED_MESSAGE = "SAME-TASK-QUEUED-FROM-ASTRA-6Q3V";
export const SAME_TASK_LONG_SENDER_NAME = "Astra reviewer session with extended details 4N8P";

export type SameTaskAttributionScenario = {
  taskId: string;
  title: string;
  senderSessionId: string;
  senderSessionName: string;
};

/**
 * Creates a live sender session, then a running sibling destination. The test
 * sends through the sender's mock-agent MCP server after both identities exist,
 * so the queue metadata and UI projection come from the real delivery path.
 */
export async function seedSameTaskAttributionScenario(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  senderSessionName = SAME_TASK_LONG_SENDER_NAME,
): Promise<SameTaskAttributionScenario> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: 'e2e:message("sender ready")',
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");

  await waitForSessionState(apiClient, {
    taskId: task.id,
    sessionId: task.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "same-task sender must finish its setup turn before sending to a sibling",
    timeout: 60_000,
  });
  await apiClient.renameSession(task.session_id, senderSessionName);

  return {
    taskId: task.id,
    title,
    senderSessionId: task.session_id,
    senderSessionName,
  };
}

export async function startSameTaskReceiverSession(
  page: Page,
  apiClient: ApiClient,
  scenario: SameTaskAttributionScenario,
): Promise<string> {
  const session = new SessionPage(page);
  const isTouch = await page.evaluate(() => window.matchMedia("(pointer: coarse)").matches);
  if (isTouch) {
    await openPhoneTaskContext(page);
    await page.getByTestId("mobile-launch-session").tap();
  } else {
    await session.openNewSessionDialog();
  }

  await session.newSessionPromptInput().fill("/slow 45s");
  if (isTouch) await session.newSessionStartButton().tap();
  else await session.newSessionStartButton().click();
  await expect(session.newSessionDialog()).not.toBeVisible({ timeout: 10_000 });

  let receiverSessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(scenario.taskId);
        receiverSessionId =
          sessions.find((candidate) => candidate.id !== scenario.senderSessionId)?.id ?? "";
        return receiverSessionId;
      },
      { timeout: 30_000, message: "new same-task receiver session should be created" },
    )
    .not.toBe("");
  await waitForSessionState(apiClient, {
    taskId: scenario.taskId,
    sessionId: receiverSessionId,
    expectedState: "RUNNING",
    message: "same-task receiver should remain running while its message is queued",
    timeout: 30_000,
  });
  return receiverSessionId;
}

export async function selectSameTaskSession(
  page: Page,
  session: SessionPage,
  sessionId: string,
): Promise<void> {
  const isTouch = await page.evaluate(() => window.matchMedia("(pointer: coarse)").matches);
  if (isTouch) {
    const context = page.getByTestId("mobile-task-context-drawer");
    if (!(await context.isVisible())) await openPhoneTaskContext(page);
    await context.getByTestId(`mobile-session-row-${sessionId}`).tap();
  } else {
    await session.sessionTabBySessionId(sessionId).click();
  }
  await waitForStableActiveSession(page, sessionId);
}

// Queue rendering uses the server shape. The test API persists the corresponding
// transcript so reload exercises normal chat history and metadata decoding.
export async function checkWorkflowWaitAttribution(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  capture: PrAssetCapture,
  phone: boolean,
) {
  const task = await api.createTask(seed.workspaceId, "Check pull request #42", {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    agent_profile_id: seed.agentProfileId,
  });
  const { session_id: id } = await api.seedTaskSession(task.id, { state: "IDLE" });
  const user = await api.seedSessionMessage(id, {
    type: "message",
    authorType: "user",
    content: "The deadline for an earlier check expired.",
    newTurn: true,
  });
  const legacy = await api.seedSessionMessage(id, {
    type: "message",
    authorType: "user",
    content: "The deadline for an earlier check expired.",
    newTurn: true,
  });
  await api.updateSessionMessage(legacy.messageId, {
    metadata: { workflow_wait_id: "wait_prior", workflow_wait_settlement_id: "settle_wait_prior" },
  });
  const ws = watchWs(page);
  const subscribed = Promise.all(
    ["session.subscribe", "session.conversation.subscribe"].map((action) =>
      ws.waitForResponse(action, { requestWhere: (payload) => payload.session_id === id }),
    ),
  );
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await subscribed;
  const chat = session.activeChat();
  const badge = "workflow-message-badge";
  const label = phone ? "Flux de travail · CI" : "Workflow · CI";
  const surface = phone ? "phone" : "desktop";
  await expect(chat.locator(`#msg-${legacy.messageId}`).getByTestId(badge)).toHaveText(
    phone ? "Flux de travail" : "Workflow",
  );
  await expect(chat.locator(`#msg-${user.messageId}`).getByTestId(badge)).toHaveCount(0);
  const entry: QueuedMessage = {
    id: "wfwait_wake_wait_ci",
    session_id: id,
    task_id: task.id,
    queued_by: "server",
    plan_mode: false,
    queued_at: new Date().toISOString(),
    content:
      "CI for pull request #42 reported success. Check the latest run results before taking action. This event does not complete the workflow step.",
    metadata: {
      workflow_wait_id: "wait_ci",
      workflow_wait_settlement_id: "settle_wait_ci",
      workflow_wait_kind: "ci",
    },
  };
  const queue = (entries: QueuedMessage[]) =>
    page.evaluate(
      ({ id, entries }) => {
        const store = (
          window as Window & { __KANDEV_E2E_STORE__: { getState: () => SessionSlice } }
        ).__KANDEV_E2E_STORE__;
        store.getState().setQueueEntries(id, entries, {
          count: entries.length,
          max: 10,
          autoRun: false,
          mergeEnabled: false,
        });
      },
      { id, entries },
    );
  await queue([entry]);
  const queueChip = chat.getByTestId("queue-chip");
  if (phone) await queueChip.tap();
  else await queueChip.click();
  const check = async (stage: string, selector: string) => {
    const chip = chat.locator(selector).getByTestId(badge);
    await expect(chip).toHaveText(label);
    await expect(chip).toBeInViewport({ ratio: 1 });
    expect(
      await chip.evaluate(
        (node) =>
          node.scrollWidth <= node.clientWidth &&
          document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    await capture.screenshot(`wait-${surface}-${stage}`);
  };
  await check("queued", '[data-testid="queue-entry"]');
  await queue([]);
  const selector = await deliverWaitNotice(api, ws, entry);
  await check("delivered", selector);
  await page.reload();
  await session.waitForLoad();
  await check("reloaded", selector);
}

async function deliverWaitNotice(api: ApiClient, ws: WsWatcher, entry: QueuedMessage) {
  const id = entry.session_id;
  const added = ws.waitForEvent("session.message.added", {
    where: (payload) => payload.session_id === id && payload.content === entry.content,
  });
  const delivered = await api.seedSessionMessage(id, {
    type: "message",
    authorType: "user",
    content: entry.content,
    newTurn: true,
  });
  await added;
  const updated = ws.waitForEvent("session.message.updated", {
    where: (payload) => payload.session_id === id && payload.message_id === delivered.messageId,
  });
  await api.updateSessionMessage(delivered.messageId, { metadata: entry.metadata });
  await updated;
  return `#msg-${delivered.messageId}`;
}
