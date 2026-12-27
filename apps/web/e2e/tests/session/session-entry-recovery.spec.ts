import { expect, test } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { openTaskSession, waitForSessionDone } from "../../helpers/session";
import { assertVerticalCentersAligned } from "../../helpers/layout-assertions";
import {
  createSettledHistoryTask,
  routeSessionEntryRecovery,
} from "../../helpers/session-entry-recovery";

async function createEntryTask(apiClient: ApiClient, seedData: SeedData, title: string) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("entry fixture did not return a session_id");
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the seeded entry conversation to settle",
    45_000,
  );
  return task;
}

test.describe("session entry recovery", () => {
  test.describe.configure({ retries: 0 });

  test("completes entry when status and subscription acknowledgements take seven seconds", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const proxy = await routeSessionEntryRecovery(testPage);
    const task = await createEntryTask(apiClient, seedData, `Delayed entry ${Date.now()}`);

    proxy.delayNextResponses(
      "task.session.status",
      1,
      7_000,
      "expose a delayed status acknowledgement without crossing the entry deadline",
    );
    proxy.delayNextResponses(
      "session.subscribe",
      1,
      7_000,
      "expose a delayed subscription acknowledgement without a reload",
    );

    const session = await openTaskSession(testPage, task.id);
    await expect(session.activeChat()).toContainText("simple mock response", { timeout: 45_000 });
    await expect(testPage.getByTestId("ensure-session-error-banner")).toHaveCount(0);
    await expect.poll(() => proxy.delayedResponseCount("task.session.status")).toBe(1);
    await expect.poll(() => proxy.delayedResponseCount("session.subscribe")).toBe(1);
  });

  test("retries a timed out subscription automatically while the page remains open", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const proxy = await routeSessionEntryRecovery(testPage);
    const task = await createEntryTask(apiClient, seedData, `Retry entry ${Date.now()}`);

    proxy.dropNextResponses("session.subscribe", 1);

    const session = await openTaskSession(testPage, task.id);
    await expect
      .poll(() => proxy.requestCount("session.subscribe"), {
        timeout: 30_000,
        message: "Waiting for the automatic second session.subscribe request",
      })
      .toBeGreaterThan(1);
    await expect(session.activeChat()).toContainText("simple mock response", { timeout: 60_000 });
    await expect(testPage.getByTestId("ensure-session-error-banner")).toHaveCount(0);
    expect(proxy.droppedResponseCount("session.subscribe")).toBe(1);
  });

  test("shows one recoverable history notice and restores it with Retry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    const proxy = await routeSessionEntryRecovery(testPage);
    const task = await createSettledHistoryTask(
      apiClient,
      seedData,
      `History recovery ${Date.now()}`,
    );

    proxy.failResponses("message.list", "Injected history read failure");

    const session = await openTaskSession(testPage, task.id);
    const historyNotice = session.activeChat().getByTestId("session-history-unavailable");
    await expect(historyNotice).toBeVisible({ timeout: 45_000 });
    await expect(
      session.activeChat().getByText("No messages yet. Start the conversation!", { exact: true }),
    ).toHaveCount(0);

    await expect.poll(() => proxy.pendingRequestCount("message.list")).toBe(0);
    proxy.allowResponses("message.list");
    const retry = historyNotice.getByTestId("session-history-retry");
    const requestsBeforeRetry = proxy.requestCount("message.list");
    await retry.click();
    await expect
      .poll(() => proxy.requestCount("message.list"))
      .toBeGreaterThan(requestsBeforeRetry);
    await expect(historyNotice).toHaveCount(0);
    await expect(session.activeChat()).toContainText("simple mock response", { timeout: 30_000 });
    expect(proxy.requestCount("message.list")).toBeGreaterThanOrEqual(2);
    expect(proxy.failedResponseCount("message.list")).toBeGreaterThan(0);
  });

  test("centers conversation progress during refresh and manual recovery", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    const proxy = await routeSessionEntryRecovery(testPage);
    const task = await createSettledHistoryTask(
      apiClient,
      seedData,
      `History progress alignment ${Date.now()}`,
    );

    proxy.holdResponses("message.list", { sessionId: task.session_id });
    const session = await openTaskSession(testPage, task.id);
    const chat = session.activeChat();
    try {
      const loading = chat.getByTestId("conversation-refresh-status");
      await expect(loading).toBeVisible();
      await assertVerticalCentersAligned(
        loading.locator(".spinner-grid"),
        loading.locator(":scope > span").nth(1),
        "refreshing conversation",
      );
    } finally {
      proxy.releaseHeldResponses("message.list");
    }
    await expect(chat.getByTestId("conversation-refresh-status")).toHaveCount(0);
    await expect(chat).toContainText("simple mock response", { timeout: 30_000 });

    const failedResponsesBeforeReload = proxy.failedResponseCount("message.list");
    proxy.failResponses("message.list", "Injected alignment test history failure");
    await testPage.reload();
    await expect
      .poll(() => proxy.failedResponseCount("message.list"), {
        timeout: 30_000,
        message: "Waiting for the reloaded history request to receive the injected failure",
      })
      .toBeGreaterThan(failedResponsesBeforeReload);
    const unavailable = chat.getByTestId("session-history-unavailable");
    await expect(unavailable).toBeVisible();
    await expect.poll(() => proxy.pendingRequestCount("message.list")).toBe(0);
    proxy.allowResponses("message.list");
    proxy.holdResponses("message.list", { sessionId: task.session_id });
    try {
      await unavailable.getByTestId("session-history-retry").click();
      const retrying = chat.getByTestId("conversation-refresh-status");
      await expect(retrying).toBeVisible();
      await assertVerticalCentersAligned(
        retrying.locator(".spinner-grid"),
        retrying.locator(":scope > span").nth(1),
        "retrying conversation",
      );
    } finally {
      proxy.releaseHeldResponses("message.list");
    }
    await expect(chat.getByTestId("conversation-refresh-status")).toHaveCount(0);
    await expect(chat).toContainText("simple mock response", { timeout: 30_000 });
  });

  test("labels exhausted status checks accurately and retries only the status read", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    const proxy = await routeSessionEntryRecovery(testPage);
    const task = await createEntryTask(apiClient, seedData, `Status recovery ${Date.now()}`);

    proxy.dropNextResponses("task.session.status", 2);

    await openTaskSession(testPage, task.id);
    const statusNotice = testPage.getByTestId("session-status-unavailable");
    await expect(statusNotice).toBeVisible({ timeout: 45_000 });
    await expect(statusNotice).not.toContainText("Couldn't start a session");

    const details = statusNotice.getByTestId("session-status-details");
    await expect(details).not.toHaveAttribute("open", "");
    await details.getByTestId("session-status-details-summary").click();
    await expect(details).toContainText("WebSocket request timed out: task.session.status");

    const launchRequestCountBeforeRetry = proxy.requestCount("session.launch");
    await statusNotice.getByTestId("session-status-retry").click();
    await expect(statusNotice).toHaveCount(0);
    expect(proxy.requestCount("task.session.status")).toBeGreaterThanOrEqual(3);
    expect(proxy.requestCount("session.launch")).toBe(launchRequestCountBeforeRetry);
    expect(proxy.droppedResponseCount("task.session.status")).toBe(2);
  });
});
