import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import {
  openDesktopSubscriptionsPanel,
  openPhoneSubscriptionsPanel,
} from "./subscriptions-panel-helpers";

type Participant = { taskId: string; sessionId: string };

type SubscriptionRow = {
  id: string;
  subscriber_task_id?: string;
  subscriber_session_id?: string;
  target_label?: string;
  target_session_id?: string;
  wake_count: number;
  mode: "observe" | "wait";
  end_reason?: string;
};

type SubscriptionSnapshot = {
  watching: SubscriptionRow[];
  watched_by: SubscriptionRow[];
  history: SubscriptionRow[];
};

type PersistedWake = { content: string; occurrenceId: string };

type JourneySetup = {
  coordinator: Participant;
  worker: Participant;
  subscriptionId: string;
  targetLabel: string;
};

async function createAgentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  description: string,
): Promise<Participant> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error(`Task ${task.id} did not start a session`);
  return { taskId: task.id, sessionId: task.session_id };
}

async function createJourneySetup(apiClient: ApiClient, seedData: SeedData): Promise<JourneySetup> {
  const worker = await createAgentTask(
    apiClient,
    seedData,
    "Agent subscription worker",
    'e2e:message("Worker ready.")',
  );
  await waitForAgentMessage(apiClient, worker.sessionId, "Worker ready.");
  await waitForSessionDone(
    apiClient,
    worker.taskId,
    worker.sessionId,
    "Waiting for the worker's initial turn to settle",
  );

  const subscribeArgs = {
    target: `session:${worker.sessionId}`,
    events: ["settled"],
  };
  const coordinator = await createAgentTask(
    apiClient,
    seedData,
    "Agent subscription coordinator",
    `e2e:mcp:kandev-subscriptions:subscribe_kandev(${JSON.stringify(subscribeArgs)})\ne2e:message("Coordinator subscribed.")`,
  );
  await waitForAgentMessage(apiClient, coordinator.sessionId, "Coordinator subscribed.");
  await waitForSessionDone(
    apiClient,
    coordinator.taskId,
    coordinator.sessionId,
    "Waiting for the coordinator's subscription call to finish",
  );

  const subscription = await waitForActiveSubscription(
    apiClient,
    coordinator.taskId,
    worker.sessionId,
  );
  expect(subscription.mode).toBe("observe");
  const targetLabel = subscription.target_label ?? "";
  expect(targetLabel).not.toBe("");
  return { coordinator, worker, subscriptionId: subscription.id, targetLabel };
}

async function readTaskSubscriptions(
  apiClient: ApiClient,
  taskId: string,
): Promise<SubscriptionSnapshot> {
  const response = await apiClient.rawRequest(
    "GET",
    `/api/v1/tasks/${encodeURIComponent(taskId)}/subscriptions`,
  );
  expect(response.status).toBe(200);
  return (await response.json()) as SubscriptionSnapshot;
}

async function waitForActiveSubscription(
  apiClient: ApiClient,
  taskId: string,
  workerSessionId: string,
): Promise<SubscriptionRow> {
  let subscription: SubscriptionRow | undefined;
  await expect
    .poll(
      async () => {
        const snapshot = await readTaskSubscriptions(apiClient, taskId);
        subscription = snapshot.watching.find((row) => row.target_session_id === workerSessionId);
        return subscription?.target_session_id ?? null;
      },
      { timeout: 30_000, message: "Waiting for the MCP subscription to persist" },
    )
    .toBe(workerSessionId);
  return subscription!;
}

async function waitForPersistedWake(
  apiClient: ApiClient,
  coordinatorSessionId: string,
  subscriptionId: string,
): Promise<PersistedWake> {
  const header = `[kandev subscription=${subscriptionId} event=settled occurrence=`;
  let wakeCount = 0;
  let occurrenceId = "";
  let content = "";
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(coordinatorSessionId);
        const wakes = messages.filter(
          (message) =>
            message.metadata?.origin === "agent_subscription" && message.content.includes(header),
        );
        wakeCount = wakes.length;
        content = wakes[0]?.content ?? "";
        occurrenceId = content.match(/occurrence=([^\]]+)\]/)?.[1] ?? "";
        return wakeCount;
      },
      { timeout: 45_000, message: "Waiting for the persisted settled wake" },
    )
    .toBe(1);
  expect(occurrenceId).not.toBe("");
  return { content, occurrenceId };
}

async function assertCoordinatorBell(
  page: Page,
  sessionId: string,
  mobile: boolean,
  expectedCount = 1,
) {
  const testId = mobile
    ? `mobile-session-subscription-count-${sessionId}`
    : `session-tab-subscription-count-${sessionId}`;
  const count = page.getByTestId(testId);
  if (mobile) {
    await page.getByTestId("mobile-task-picker-trigger").tap();
    const drawer = page.getByTestId("mobile-task-context-drawer");
    const row = drawer.getByTestId(`mobile-session-row-${sessionId}`);
    await expect(row).toBeVisible();
    if (expectedCount === 0) await expect(count).toHaveCount(0);
    else await expect(count).toContainText(String(expectedCount));
    await row.tap();
    await expect(drawer).toBeHidden();
  } else if (expectedCount === 0) {
    await expect(count).toHaveCount(0);
  } else {
    await expect(count).toContainText(String(expectedCount));
  }
}

async function openSubscriptions(page: Page, mobile: boolean) {
  if (mobile) {
    await openPhoneSubscriptionsPanel(page);
    return page.getByTestId("subscriptions-mobile-panel");
  }
  await openDesktopSubscriptionsPanel(page);
  return page.getByTestId("subscriptions-panel");
}

async function assertWorkerWatchedByCoordinator(
  page: Page,
  apiClient: ApiClient,
  setup: JourneySetup,
  mobile: boolean,
  testInfo: TestInfo,
) {
  await page.goto(`/t/${setup.worker.taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const panel = await openSubscriptions(page, mobile);
  const tab = panel.getByTestId("subscriptions-tab-watched-by");
  if (mobile) await tab.tap();
  else await tab.click();

  const row = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(row).toBeVisible();
  await page.screenshot({
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-watched-by.png`),
  });
  const snapshot = await readTaskSubscriptions(apiClient, setup.worker.taskId);
  expect(snapshot.watched_by).toContainEqual(
    expect.objectContaining({
      id: setup.subscriptionId,
      subscriber_task_id: setup.coordinator.taskId,
      subscriber_session_id: setup.coordinator.sessionId,
    }),
  );
}

async function showTaskChat(page: Page, session: SessionPage, mobile: boolean) {
  if (mobile) {
    await page.getByTestId("mobile-task-views-trigger").tap();
    const views = page.getByTestId("mobile-task-views-sheet");
    await expect(views).toBeVisible();
    await views.getByTestId("mobile-task-view-chat").tap();
    await expect(views).toBeHidden();
  } else {
    await session.showSessionContext();
  }
  await session.waitForLoad();
}

async function settleWorker(
  page: Page,
  apiClient: ApiClient,
  worker: Participant,
  mobile: boolean,
) {
  await page.goto(`/t/${worker.taskId}`);
  const session = new SessionPage(page);
  await showTaskChat(page, session, mobile);
  await session.waitForChatIdle({ requireEditable: true });
  const prompt = 'e2e:message("Worker completed after subscribing.")';
  if (mobile) {
    await session.sendMessageViaButton(prompt);
  } else {
    await session.sendMessage(prompt);
  }
  await waitForAgentMessage(apiClient, worker.sessionId, "Worker completed after subscribing.");
  await waitForSessionDone(
    apiClient,
    worker.taskId,
    worker.sessionId,
    "Waiting for the subscribed worker turn to settle",
  );
}

async function removeSubscription(
  page: Page,
  apiClient: ApiClient,
  setup: JourneySetup,
  mobile: boolean,
) {
  const panel = await openSubscriptions(page, mobile);
  const row = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(row).toBeVisible();
  const remove = panel.getByTestId(`subscription-remove-${setup.subscriptionId}`);
  if (mobile) await remove.tap();
  else await remove.click();

  const dialog = page.getByTestId("subscription-remove-dialog");
  await expect(dialog).toBeVisible();
  const confirm = dialog.getByTestId("subscription-remove-confirm");
  const deletion = page.waitForResponse((response) => {
    const url = new URL(response.url());
    return (
      response.request().method() === "DELETE" &&
      url.pathname === `/api/v1/agent-subscriptions/${encodeURIComponent(setup.subscriptionId)}`
    );
  });
  if (mobile) await confirm.tap();
  else await confirm.click();
  expect((await deletion).status()).toBe(200);

  await expect(panel.getByTestId("subscriptions-tab-watching")).toContainText("(0)");
  const historyTab = panel.getByTestId("subscriptions-tab-history");
  if (mobile) await historyTab.tap();
  else await historyTab.click();
  const historyRow = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(
    historyRow.getByTestId(`subscription-end-reason-${setup.subscriptionId}`),
  ).toContainText("Removed by user");

  const snapshot = await readTaskSubscriptions(apiClient, setup.coordinator.taskId);
  expect(snapshot.history).toContainEqual(
    expect.objectContaining({
      id: setup.subscriptionId,
      end_reason: "removed_by_user",
    }),
  );
}

export async function runAgentSubscriptionJourney(
  apiClient: ApiClient,
  seedData: SeedData,
  page: Page,
  mobile: boolean,
  testInfo: TestInfo,
) {
  watchWs(page);
  const setup = await createJourneySetup(apiClient, seedData);
  await page.goto(`/t/${setup.coordinator.taskId}`);
  let session = new SessionPage(page);
  await session.waitForLoad();
  await assertCoordinatorBell(page, setup.coordinator.sessionId, mobile);

  let panel = await openSubscriptions(page, mobile);
  const activeRow = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(activeRow).toBeVisible();
  await expect(activeRow).toContainText(setup.targetLabel);
  await expect(activeRow).toContainText("Observing");
  await expect(activeRow.getByTestId("subscription-events")).toContainText(/settled/i);
  await page.screenshot({
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-watching.png`),
  });

  await assertWorkerWatchedByCoordinator(page, apiClient, setup, mobile, testInfo);
  await settleWorker(page, apiClient, setup.worker, mobile);
  const wake = await waitForPersistedWake(
    apiClient,
    setup.coordinator.sessionId,
    setup.subscriptionId,
  );
  expect(wake.content).toContain("Read current target state; notifications may coalesce.");
  expect(wake.content).toContain(setup.targetLabel);
  expect(wake.content).toContain("event=settled");
  expect(wake.content).toContain(`subscription=${setup.subscriptionId}`);
  expect(wake.content).toContain("settled.");
  expect(wake.content).toContain(`occurrence=${wake.occurrenceId}`);
  expect(wake.content).toContain(
    `Stop: unsubscribe_kandev subscription_id=${setup.subscriptionId}`,
  );
  const snapshotAfterWake = await readTaskSubscriptions(apiClient, setup.coordinator.taskId);
  expect(snapshotAfterWake.watching).toContainEqual(
    expect.objectContaining({
      id: setup.subscriptionId,
      wake_count: 1,
    }),
  );
  await page.goto(`/t/${setup.coordinator.taskId}`);
  session = new SessionPage(page);
  await showTaskChat(page, session, mobile);
  await expect(session.activeChat()).toContainText(wake.content);
  await page.reload();
  session = new SessionPage(page);
  await showTaskChat(page, session, mobile);
  await expect(session.activeChat()).toContainText(wake.content);
  const { messages } = await apiClient.listSessionMessages(setup.coordinator.sessionId);
  const persistedWakes = messages.filter(
    (message) =>
      message.metadata?.origin === "agent_subscription" &&
      message.content.includes(
        `[kandev subscription=${setup.subscriptionId} event=settled occurrence=`,
      ),
  );
  expect(persistedWakes).toHaveLength(1);
  expect(persistedWakes[0]?.content).toBe(wake.content);
  await assertCoordinatorBell(page, setup.coordinator.sessionId, mobile);
  panel = await openSubscriptions(page, mobile);
  const persistedRow = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(persistedRow).toBeVisible();
  await expect(
    persistedRow.getByTestId(`subscription-last-wake-${setup.subscriptionId}`),
  ).toContainText(/settled/i);
  await removeSubscription(page, apiClient, setup, mobile);
  await page.screenshot({
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-history.png`),
  });
  if (mobile) await showTaskChat(page, session, true);
  await assertCoordinatorBell(page, setup.coordinator.sessionId, mobile, 0);
}
