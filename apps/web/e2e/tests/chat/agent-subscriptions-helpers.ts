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

type PersistedWake = {
  rawContent: string;
  visibleContent: string;
  occurrenceId: string;
  occurrenceReference: string;
};

type JourneySetup = {
  coordinator: Participant;
  worker: Participant;
  workerSessionName: string;
  workerTaskTitle: string;
  subscriptionId: string;
  targetTitle: string;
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
  const workerSessionName = "Background worker";
  const workerTaskTitle = "Agent subscription worker";
  const worker = await createAgentTask(
    apiClient,
    seedData,
    workerTaskTitle,
    'e2e:message("Worker ready.")',
  );
  await apiClient.renameSession(worker.sessionId, workerSessionName);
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
  return {
    coordinator,
    worker,
    workerSessionName,
    workerTaskTitle,
    subscriptionId: subscription.id,
    targetTitle: `${workerTaskTitle} · ${workerSessionName}`,
  };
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
  let occurrenceReference = "";
  let rawContent = "";
  let visibleContent = "";
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(coordinatorSessionId);
        const wakes = messages.filter(
          (message) =>
            message.metadata?.origin === "agent_subscription" &&
            (message.raw_content ?? message.content).includes(header),
        );
        wakeCount = wakes.length;
        const wake = wakes[0];
        rawContent = wake?.raw_content ?? wake?.content ?? "";
        visibleContent = wake?.content ?? "";
        const metadataOccurrenceId = wake?.metadata?.occurrence_id;
        occurrenceId = typeof metadataOccurrenceId === "string" ? metadataOccurrenceId : "";
        occurrenceReference = rawContent.match(/occurrence=([^\]]+)\]/)?.[1] ?? "";
        return wakeCount;
      },
      { timeout: 45_000, message: "Waiting for the persisted settled wake" },
    )
    .toBe(1);
  expect(occurrenceId).not.toBe("");
  expect(occurrenceReference).not.toBe("");
  return { rawContent, visibleContent, occurrenceId, occurrenceReference };
}

async function assertCoordinatorChip(
  page: Page,
  sessionId: string,
  mobile: boolean,
  expectedCount = 1,
) {
  await expect(page.getByTestId(`session-tab-subscription-count-${sessionId}`)).toHaveCount(0);
  const chip = page.getByTestId("subscription-watch-chip");
  if (expectedCount === 0) await expect(chip).toHaveCount(0);
  else await expect(chip).toContainText(String(expectedCount));
  if (mobile) {
    await page.getByTestId("mobile-task-picker-trigger").tap();
    const drawer = page.getByTestId("mobile-task-context-drawer");
    await expect(drawer.getByTestId(`mobile-session-subscription-count-${sessionId}`)).toHaveCount(
      0,
    );
    await drawer.getByTestId(`mobile-session-row-${sessionId}`).tap();
    await expect(drawer).toBeHidden();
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
  await expect(historyRow).toContainText("Removed by user");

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
  await assertCoordinatorChip(page, setup.coordinator.sessionId, mobile);

  await page.getByTestId("subscription-watch-chip").click();
  const summary = page.getByTestId(
    mobile ? "subscription-watch-drawer" : "subscription-watch-popover",
  );
  await expect(summary.getByTestId(`subscription-row-${setup.subscriptionId}`)).toBeVisible();
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-live-summary.png`),
  });
  await summary.getByTestId("subscription-watch-view-all").click();
  let panel = page.getByTestId(mobile ? "subscriptions-mobile-panel" : "subscriptions-panel");
  const activeRow = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(activeRow).toBeVisible();
  await expect(activeRow).toContainText(setup.targetTitle);
  await expect(activeRow).toContainText("Observing");
  await expect(activeRow.getByTestId("subscription-conditions")).toContainText(/finishes/i);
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
  expect(wake.rawContent).toContain("Read current target state; notifications may coalesce.");
  expect(wake.rawContent).toContain(`Target: session:${setup.worker.sessionId}`);
  expect(wake.rawContent).toContain("event=settled");
  expect(wake.rawContent).toContain(`subscription=${setup.subscriptionId}`);
  expect(wake.rawContent).toContain(`occurrence=${wake.occurrenceReference}]`);
  expect(wake.occurrenceId).toContain(`${setup.subscriptionId}:settled:`);
  expect(wake.rawContent).toContain(
    `Stop: unsubscribe_kandev subscription_id=${setup.subscriptionId}`,
  );
  expect(wake.rawContent.length).toBeLessThanOrEqual(600);
  expect(wake.visibleContent).toContain(
    `**${setup.workerSessionName}** in "${setup.workerTaskTitle}" finished its turn.`,
  );
  expect(wake.visibleContent).not.toContain(setup.subscriptionId);
  expect(wake.visibleContent).not.toContain("kandev subscription=");
  const renderedWakeText = `${setup.workerSessionName} in "${setup.workerTaskTitle}" finished its turn.`;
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
  await expect(session.activeChat()).toContainText(renderedWakeText);
  await expect(session.activeChat()).not.toContainText(`subscription=${setup.subscriptionId}`);
  await page.reload();
  session = new SessionPage(page);
  await showTaskChat(page, session, mobile);
  await expect(session.activeChat()).toContainText(renderedWakeText);
  await expect(session.activeChat()).not.toContainText(`subscription=${setup.subscriptionId}`);
  const wakeMessage = session.activeChat().getByTestId("user-message-bubble").last().locator("..");
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-wake-message.png`),
  });
  await inspectWakeMessage(wakeMessage, renderedWakeText, setup.subscriptionId, mobile);
  const { messages } = await apiClient.listSessionMessages(setup.coordinator.sessionId);
  const persistedWakes = messages.filter(
    (message) =>
      message.metadata?.origin === "agent_subscription" &&
      (message.raw_content ?? message.content).includes(
        `[kandev subscription=${setup.subscriptionId} event=settled occurrence=`,
      ),
  );
  expect(persistedWakes).toHaveLength(1);
  expect(persistedWakes[0]?.raw_content ?? persistedWakes[0]?.content).toBe(wake.rawContent);
  expect(persistedWakes[0]?.content).toBe(wake.visibleContent);
  expect(persistedWakes[0]?.metadata?.occurrence_id).toBe(wake.occurrenceId);
  await assertCoordinatorChip(page, setup.coordinator.sessionId, mobile);
  panel = await openSubscriptions(page, mobile);
  const persistedRow = panel.getByTestId(`subscription-row-${setup.subscriptionId}`);
  await expect(persistedRow).toBeVisible();
  await expect(persistedRow).toContainText(/Finished .*(ago|now)/);
  await removeSubscription(page, apiClient, setup, mobile);
  await page.screenshot({
    path: testInfo.outputPath(`${mobile ? "phone" : "desktop"}-history.png`),
  });
  if (mobile) await showTaskChat(page, session, true);
  await assertCoordinatorChip(page, setup.coordinator.sessionId, mobile, 0);
}

async function inspectWakeMessage(
  wakeMessage: ReturnType<SessionPage["activeChat"]>,
  renderedWakeText: string,
  subscriptionId: string,
  mobile: boolean,
) {
  await expect(wakeMessage).toContainText(renderedWakeText);
  await expect(wakeMessage.getByTestId("workflow-message-badge")).toHaveText("Subscription");
  const wakeBubble = wakeMessage.getByTestId("user-message-bubble");
  if (mobile) await wakeBubble.tap();
  else await wakeBubble.hover();
  const rawToggle = wakeMessage.getByRole("button", { name: "Show raw text" }).last();
  await expect(rawToggle).toBeVisible();
  if (mobile) await rawToggle.tap();
  else await rawToggle.click();
  await expect(wakeMessage).toContainText(`subscription=${subscriptionId}`);
  await expect(wakeMessage).toContainText(
    `Stop: unsubscribe_kandev subscription_id=${subscriptionId}`,
  );
  const formattedToggle = wakeMessage
    .getByRole("button", { name: "Show formatted message" })
    .last();
  if (mobile) await formattedToggle.tap();
  else await formattedToggle.click();
  await expect(wakeMessage).toContainText(renderedWakeText);
}
