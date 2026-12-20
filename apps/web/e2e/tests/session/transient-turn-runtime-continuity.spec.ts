import { test, expect } from "../../fixtures/test-base";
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
import { advanceCapacityRetries, waitForCapacityRetry } from "../../helpers/capacity-retry-clock";
import { pollUntil } from "../../helpers/poll-until";
import { SessionPage } from "../../pages/session-page";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test.setTimeout(480_000);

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

async function countRetainedFailures(
  apiClient: Parameters<typeof createRetainedCapacityFixture>[1],
  sessionId: string,
) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter((message) => message.metadata?.runtime_retained === true);
}

test("desktop: capacity after tools keeps one error and the same runtime for model change and follow-up", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "after-tools");
  const ws = watchWs(testPage);
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    const failure = await waitForRetainedTurnFailure(apiClient, fixture.sessionId, "refused");
    assertRetainedFailureMessage(failure);
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);
    await expectRetainedTurnReady(session);

    const details = session
      .activeChat()
      .getByTestId("session-recovery-action-message")
      .locator("details");
    await expect(details).toHaveCount(1);
    await details.locator("summary").click();
    await expect(details.locator("pre")).toContainText("acp_prompt");
    await expect(details.locator("pre")).toContainText("mock-agent");
    await expect(details.locator("pre")).toContainText("-32603");
    expect(await countRetainedFailures(apiClient, fixture.sessionId)).toHaveLength(1);
    assertRetainedACPTrace(fixture.tracePath, 1);

    await testPage.reload();
    await session.waitForLoad();
    await expectRetainedTurnReady(session);
    const viewer = await testPage.context().newPage();
    try {
      await viewer.goto(`/t/${fixture.taskId}`);
      const otherViewer = new SessionPage(viewer);
      await otherViewer.waitForLoad();
      await expectRetainedTurnReady(otherViewer);
    } finally {
      await viewer.close();
    }

    const modelTrigger = session
      .activeChat()
      .getByRole("button", { name: "Session model settings" });
    const modelsUpdated = ws.waitForEvent("session.models_updated", {
      where: (payload) =>
        payload.session_id === fixture.sessionId && payload.current_model_id === "mock-smart",
    });
    await modelTrigger.click();
    const modelList = testPage.getByRole("listbox");
    await expect(modelList).toBeVisible();
    await modelList.getByRole("option", { name: /Mock Smart/ }).click();
    await modelsUpdated;
    await expect(modelTrigger).toContainText("Mock Smart");
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.agent_execution_id;
      })
      .toBe(executionId);
    expect(
      readMockACPTrace(fixture.tracePath).some(
        (record) => record.event === "set_config_option" && record.value === "mock-smart",
      ),
    ).toBe(true);

    await expect(modelList).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(modelList).toBeHidden();
    await session.sendMessage("/e2e:simple-message");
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
      .poll(async () => (await countRetainedFailures(apiClient, fixture.sessionId)).length)
      .toBe(1);
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    assertRetainedACPTrace(fixture.tracePath, 2);
  } finally {
    await fixture.dispose();
  }
});

test("desktop: eligible retry stays on the live ACP runtime and does not duplicate a failure", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "retry");
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);
    await expect
      .poll(
        () =>
          readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt").length,
        {
          timeout: 90_000,
        },
      )
      .toBe(2);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        return sessions.find((candidate) => candidate.id === fixture.sessionId)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    expect(await countRetainedFailures(apiClient, fixture.sessionId)).toHaveLength(0);
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    assertRetainedACPTrace(fixture.tracePath, 2);
    await expect(session.recoveryResumeButton()).toHaveCount(0);
  } finally {
    await fixture.dispose();
  }
});

test("desktop: completed tools continue once on the same runtime across reload and a second viewer", async ({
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
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);

    await testPage.reload();
    await session.waitForLoad();
    await expectCompletedCapacityProgress(session);
    const viewer = await testPage.context().newPage();
    try {
      await viewer.goto(`/t/${fixture.taskId}`);
      const otherViewer = new SessionPage(viewer);
      await otherViewer.waitForLoad();
      await expectCompletedCapacityProgress(otherViewer);

      await expect
        .poll(
          () =>
            readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt")
              .length,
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
      await expect
        .poll(async () => {
          const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
          return messages.filter((message) => message.metadata?.retrying === true).length;
        })
        .toBe(0);
      for (const currentViewer of [session, otherViewer]) {
        await expect(
          currentViewer
            .activeChat()
            .getByText(
              "Mock provider continued the unfinished request without repeating completed work.",
              { exact: true },
            ),
        ).toBeVisible();
        await expect(currentViewer.transientRetryCard()).toHaveCount(0);
      }
    } finally {
      await viewer.close();
    }

    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    expect(await countRetainedFailures(apiClient, fixture.sessionId)).toHaveLength(0);
    assertCompletedCapacityACPTrace(fixture.tracePath, "/capacity-completed-tools");
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
  } finally {
    await fixture.dispose();
  }
});

test("desktop: confirmed failed command keeps capacity continuation on the same runtime", async ({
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
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);

    await expectKnownFailedCommandVisible(session);
    await waitForKnownFailedCommandMessage(apiClient, fixture.sessionId);
    const notice = await waitForCapacityRetry(apiClient, fixture.sessionId, 1);
    expect(notice.metadata?.retry_in_seconds).toBeGreaterThan(0);
    await advanceCapacityRetries(backend, Number(notice.metadata?.retry_in_seconds));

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

    expect(await countRetainedFailures(apiClient, fixture.sessionId)).toHaveLength(0);
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    await expectKnownFailedCommandVisible(session);
    assertKnownFailedCommandCapacityACPTrace(fixture.tracePath);
    await expect(session.transientRetryCard()).toHaveCount(0);
  } finally {
    await fixture.dispose();
  }
});

test("desktop: idle cancellation preserves the live runtime with zero retry dispatches", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createRetainedCapacityFixture(backend, apiClient, seedData, "cancel", {
    initialPrompt: "/e2e:simple-message",
  });
  try {
    const ws = watchWs(testPage);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    const executionId = await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId);
    await session.sendMessage("/capacity-cancel");
    await expect(session.transientRetryCard()).toBeVisible({ timeout: 30_000 });
    const cancelled = ws.waitForResponse("session.recover");
    await session.recoveryCancelRetryButton().click();
    expect((await cancelled).payload).toMatchObject({ cancelled: true });
    const failure = await waitForRetainedTurnFailure(apiClient, fixture.sessionId, "cancelled");
    assertRetainedFailureMessage(failure);
    const attemptsStarted = failure.metadata?.attempts_started as number;
    expect(Number.isInteger(attemptsStarted)).toBe(true);
    expect(attemptsStarted).toBe(0);
    await expectRetainedTurnReady(session);
    await expect(session.activeChat().getByTestId("retained-turn-recovery-feedback")).toBeVisible();
    expect(await countRetainedFailures(apiClient, fixture.sessionId)).toHaveLength(1);
    expect(await waitForExecutionId(apiClient, fixture.taskId, fixture.sessionId)).toBe(
      executionId,
    );
    assertRetainedACPTrace(fixture.tracePath, attemptsStarted + 2);
  } finally {
    await fixture.dispose();
  }
});
