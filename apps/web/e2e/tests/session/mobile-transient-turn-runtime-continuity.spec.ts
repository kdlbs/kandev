import { driveCapacityRetries, waitForCapacityRetry } from "../../helpers/capacity-retry-clock";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { watchWs } from "../../helpers/causal-waits";
import {
  assertCompletedCapacityACPTrace,
  assertKnownFailedCommandCapacityACPTrace,
  assertRetainedACPTrace,
  assertRetainedFailureMessage,
  createRetainedCapacityFixture,
  expectCompletedCapacityProgress,
  expectKnownFailedCommandVisible,
  waitForKnownFailedCommandMessage,
  expectRetainedTurnReady,
  readMockACPTrace,
  waitForRetainedTurnFailure,
} from "../../helpers/transient-turn-runtime-continuity";
import { pollUntil } from "../../helpers/poll-until";
import { SessionPage } from "../../pages/session-page";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test.setTimeout(300_000);
test.use({ trace: "retain-on-failure" });

async function waitForExecutionId(
  apiClient: Parameters<typeof createRetainedCapacityFixture>[1],
  taskId: string,
  sessionId: string,
) {
  return pollUntil(
    async () => {
      const { sessions } = await apiClient.listTaskSessions(taskId);
      return sessions.find((candidate) => candidate.id === sessionId)?.agent_execution_id ?? "";
    },
    (executionId) => executionId.length > 0,
    30_000,
    "waiting for the task session execution identity",
  );
}

test("phone: capacity after tools shows one inline error and keeps the composer and runtime usable", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "after-tools");
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    const failure = await waitForRetainedTurnFailure(apiClient, fixture.sessionId, "refused");
    assertRetainedFailureMessage(failure);
    const executionId = await pollUntil(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return (
          sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id ?? ""
        );
      },
      (value) => value.length > 0,
      30_000,
      "waiting for the task session execution identity",
    );

    const errorRows = session.activeChat().getByTestId("session-recovery-action-message");
    await expect(errorRows).toHaveCount(1);
    await expect(errorRows).toContainText("Selected model is at capacity.");
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await expect(session.recoveryFreshButton()).toHaveCount(0);
    await expect(session.activeChat().getByTestId("session-recovery-card")).toHaveCount(0);
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    await expect(
      session.activeChat().getByRole("button", { name: "Session model settings" }),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);

    const details = errorRows.locator("details");
    await expect(details).toHaveCount(1);
    await details.locator("summary").tap();
    await expect(details.locator("pre")).toContainText("acp_prompt");
    await expect(details.locator("pre")).toContainText("-32603");
    await assertNoDocumentHorizontalOverflow(testPage);

    await session.sendMessageViaButton("/e2e:simple-message");
    await expect
      .poll(
        () =>
          readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt").length,
      )
      .toBe(2);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.filter(
          (message) =>
            message.author_type === "agent" &&
            message.content?.includes("simple mock response") === true,
        ).length;
      })
      .toBeGreaterThan(0);
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.filter((message) => message.metadata?.runtime_retained === true).length;
      })
      .toBe(1);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id;
      })
      .toBe(executionId);
    assertRetainedACPTrace(fixture.tracePath, 2);
    await assertNoDocumentHorizontalOverflow(testPage);

    await testPage.reload();
    await session.waitForLoad();
    await expect(session.activeChat().getByTestId("session-recovery-action-message")).toHaveCount(
      1,
    );
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});

test("phone: completed tools continue on the same runtime across reload and a second viewer", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(
    backend,
    apiClient,
    seedData,
    "completed-tools",
  );
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await expectCompletedCapacityProgress(session);
    await assertNoDocumentHorizontalOverflow(testPage);

    const executionId = await pollUntil(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return (
          sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id ?? ""
        );
      },
      (value) => value.length > 0,
      30_000,
      "waiting for the task session execution identity",
    );
    await testPage.reload();
    await session.waitForLoad();
    await expectCompletedCapacityProgress(session);
    await assertNoDocumentHorizontalOverflow(testPage);

    const viewer = await testPage.context().newPage();
    try {
      await viewer.goto(`/t/${fixture.taskId}`);
      const otherViewer = new SessionPage(viewer);
      await otherViewer.waitForLoad();
      await expectCompletedCapacityProgress(otherViewer);
    } finally {
      await viewer.close();
    }

    await expect
      .poll(
        () =>
          readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt").length,
        {
          timeout: 60_000,
        },
      )
      .toBe(2);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.filter(
          (message) =>
            message.author_type === "agent" &&
            message.content?.includes(
              "continued the unfinished request without repeating completed work",
            ) === true,
        ).length;
      })
      .toBeGreaterThan(0);
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    assertCompletedCapacityACPTrace(fixture.tracePath, "/capacity-completed-tools");
    await expect(session.transientRetryCard()).toHaveCount(0);
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});

test("phone: confirmed failed command shows the retry notice and continues once", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(
    backend,
    apiClient,
    seedData,
    "known-failed-command",
    { controlRetryClock: true },
  );
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await expectKnownFailedCommandVisible(session);
    await waitForKnownFailedCommandMessage(apiClient, fixture.sessionId);
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);

    const notice = await waitForCapacityRetry(apiClient, fixture.sessionId, 1);
    expect(notice.metadata?.retry_in_seconds).toBeGreaterThan(0);
    await expect(session.transientRetryCard()).toBeVisible({ timeout: 30_000 });
    await assertNoDocumentHorizontalOverflow(testPage);
    await driveCapacityRetries(backend, apiClient, fixture.sessionId, 1);

    await expect
      .poll(
        () =>
          readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt").length,
        { timeout: 90_000 },
      )
      .toBe(2);
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.filter(
          (message) =>
            message.author_type === "agent" &&
            message.content?.includes(
              "continued the unfinished request without repeating completed work",
            ) === true,
        ).length;
      })
      .toBeGreaterThan(0);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    await expectKnownFailedCommandVisible(session);
    assertKnownFailedCommandCapacityACPTrace(fixture.tracePath);
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});

test("phone: capacity retry can be cancelled during backoff", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "cancel", {
    initialPrompt: "/e2e:simple-message",
    controlRetryClock: true,
  });
  try {
    const ws = watchWs(testPage);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.sendMessageViaButton("/capacity-cancel");
    await expect(session.transientRetryCard()).toBeVisible({ timeout: 30_000 });
    await expect(session.transientRetryCard()).toContainText(/attempt 1 of 11/i);
    await expect(session.recoveryCancelRetryButton()).toBeVisible();
    const bounds = await session.recoveryCancelRetryButton().boundingBox();
    expect(bounds?.height).toBeGreaterThanOrEqual(44);
    expect(bounds?.width).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage);
    const cancelled = ws.waitForResponse("session.recover");
    await session.recoveryCancelRetryButton().tap();
    expect((await cancelled).payload).toMatchObject({ cancelled: true });

    const failure = await waitForRetainedTurnFailure(apiClient, fixture.sessionId, "cancelled");
    assertRetainedFailureMessage(failure);
    const attemptsStarted = failure.metadata?.attempts_started as number;
    expect(Number.isInteger(attemptsStarted)).toBe(true);
    expect(attemptsStarted).toBe(0);
    await expect(session.transientRetryCard()).toBeHidden();
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    assertRetainedACPTrace(fixture.tracePath, attemptsStarted + 2);
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});

test("phone and desktop: one capacity episode exhausts after eleven dispatches and keeps Chat available", async ({
  testPage,
  desktopTestPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "exhaust");
  try {
    const watchers = [watchWs(testPage), watchWs(desktopTestPage)];
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    const desktopSession = new SessionPage(desktopTestPage);
    await desktopTestPage.goto(`/t/${fixture.taskId}`);
    await desktopSession.waitForLoad();
    expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
    expect(await desktopTestPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
    expect(await desktopTestPage.evaluate(() => innerWidth)).toBeGreaterThanOrEqual(1024);
    await expect(session.transientRetryCard()).toBeVisible();
    await expect(desktopSession.transientRetryCard()).toBeVisible();
    const executionId = await pollUntil(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return (
          sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id ?? ""
        );
      },
      (value) => value.length > 0,
      30_000,
      "waiting for the task session execution identity",
    );
    // Persistence can finish while either browser is still draining retry events.
    const delivered = watchers.map((watcher) =>
      watcher.waitForEvent("session.conversation.changed", {
        timeout: 180_000,
        where: (payload) =>
          payload.session_id === fixture.sessionId &&
          Array.isArray(payload.operations) &&
          payload.operations.some(
            (operation: { message?: { metadata?: Record<string, unknown> } }) =>
              operation.message?.metadata?.runtime_retained === true &&
              operation.message.metadata.recovery_disposition === "exhausted",
          ),
      }),
    );
    await Promise.all([
      driveCapacityRetries(backend, apiClient, fixture.sessionId, 11),
      ...delivered,
    ]);
    const failure = await waitForRetainedTurnFailure(apiClient, fixture.sessionId, "exhausted");
    assertRetainedFailureMessage(failure);
    expect(failure.metadata?.attempts_started).toBe(11);
    await expect(session.transientRetryCard()).toBeHidden();
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await expect(session.recoveryFreshButton()).toHaveCount(0);
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    const feedback = session.activeChat().getByTestId("retained-turn-recovery-feedback");
    await expect(feedback).toBeVisible();
    await expect(feedback).toContainText("11");
    expect(
      await pollUntil(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
          return (
            sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id ??
            ""
          );
        },
        (value) => value.length > 0,
        30_000,
        "waiting for the retained task session execution identity",
      ),
    ).toBe(executionId);
    await expectRetainedTurnReady(desktopSession);
    const desktopFeedback = desktopSession
      .activeChat()
      .getByTestId("retained-turn-recovery-feedback");
    await expect(desktopFeedback).toBeVisible();
    await expect(desktopFeedback).toContainText("11");
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(messages.filter((message) => message.metadata?.runtime_retained === true)).toHaveLength(
      1,
    );
    assertRetainedACPTrace(fixture.tracePath, 12);
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});
