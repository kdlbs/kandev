import { randomUUID } from "node:crypto";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForActiveSessionCancellationPending } from "../../helpers/session-store";
import { waitForSessionState } from "../../helpers/session";
import {
  FOLLOW_UP_PROMPT,
  FOLLOW_UP_RESPONSE,
  PARKED_PROMPT,
  QUEUED_CANCEL_PROMPT,
  queueFromBusyComposer,
  seedQueuedPauseSession,
  waitForAcceptedQueuedTurn,
  waitForCompletedUserPrompt,
  waitForSessionExecution,
} from "./queued-prompt-cancel.helpers";

test.describe("mobile: queued prompt pause", () => {
  test.describe.configure({ retries: 0 });
  let releaseBackendEnv: (() => Promise<void>) | undefined;

  test.beforeEach(async ({ backend }) => {
    // Keep provider acknowledgement pending while the progress controls are inspected.
    releaseBackendEnv = await backend.useEnv({
      KANDEV_E2E_CANCEL_HOLD_DURATION: "8s",
      KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT: "12s",
    });
  });

  test.afterEach(async () => {
    await releaseBackendEnv?.();
    releaseBackendEnv = undefined;
  });

  test("pauses an accepted queued prompt and keeps the execution usable", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { session, taskId, sessionId, executionId } = await seedQueuedPauseSession(
      testPage,
      apiClient,
      seedData,
      "Mobile queued prompt pause",
    );
    const chat = session.activeChat();
    const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
    await apiClient.setQueueAutoMerge(queueIdentity, false);
    await apiClient.setQueueAutoRun(queueIdentity, false);
    const acceptanceMarker = `queued-pause-provider-accepted-${randomUUID()}`;
    const queuedCancelPrompt = `${QUEUED_CANCEL_PROMPT} ${acceptanceMarker}`;

    await session.sendMessageViaButton("/slow 18s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await expect(
      chat.getByText("Running slow response (18s total)...", { exact: false }),
    ).toBeVisible({
      timeout: 25_000,
    });
    await queueFromBusyComposer(testPage, session, queuedCancelPrompt, true);
    await queueFromBusyComposer(testPage, session, PARKED_PROMPT, true);
    await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(2);
    await expect(chat.getByTestId("queue-chip")).toBeVisible();
    await waitForSessionState(apiClient, {
      taskId,
      sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "the streaming turn should settle before queue dispatch is enabled",
      timeout: 30_000,
    });
    const queueStart = await apiClient.setQueueAutoRun(queueIdentity, true);
    expect(queueStart).toMatchObject({ auto_run: true, dispatched: true });

    const accepted = await waitForAcceptedQueuedTurn(
      apiClient,
      sessionId,
      queuedCancelPrompt,
      acceptanceMarker,
    );
    await waitForSessionState(apiClient, {
      taskId,
      sessionId,
      expectedState: "RUNNING",
      message: "the queued cancellation fixture should own an active turn",
      timeout: 30_000,
    });
    await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(1);
    await expect
      .poll(() => waitForSessionExecution(apiClient, taskId, sessionId))
      .toBe(executionId);

    const cancel = session.cancelAgentButton();
    await expect(cancel).toBeVisible();
    const cancelBox = await cancel.boundingBox();
    expect(cancelBox).not.toBeNull();
    expect(cancelBox!.width).toBeGreaterThanOrEqual(44);
    expect(cancelBox!.height).toBeGreaterThanOrEqual(44);
    await cancel.tap();
    await waitForActiveSessionCancellationPending(testPage, true);
    await expect(cancel).toBeDisabled();
    await expect(cancel.getByRole("status", { name: "Cancelling..." })).toBeVisible();

    await waitForActiveSessionCancellationPending(testPage, false);
    await waitForSessionState(apiClient, {
      taskId,
      sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "pause should settle the accepted queued turn",
      timeout: 30_000,
    });
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.cancelAgentButton()).not.toBeVisible();
    await expect(chat.getByTestId("queue-chip")).toBeVisible();
    await expect
      .poll(async () => apiClient.getQueueStatus(queueIdentity))
      .toMatchObject({
        count: 1,
        auto_run: false,
      });
    await expect
      .poll(async () => {
        const { turns } = await apiClient.listSessionTurns(sessionId);
        return turns.find((turn) => turn.id === accepted.turnId)?.completed_at ?? null;
      })
      .not.toBeNull();
    await expect
      .poll(() => waitForSessionExecution(apiClient, taskId, sessionId))
      .toBe(executionId);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile queued-prompt pause");

    await session.sendMessageViaButton(FOLLOW_UP_PROMPT);
    await expect(chat.getByText(FOLLOW_UP_RESPONSE, { exact: true })).toBeVisible({
      timeout: 30_000,
    });
    await expect
      .poll(async () => apiClient.getQueueStatus(queueIdentity))
      .toMatchObject({
        count: 0,
        auto_run: true,
      });
    // The queue empties before the parked prompt reaches the transcript.
    await waitForCompletedUserPrompt(apiClient, sessionId, PARKED_PROMPT);
    await waitForSessionState(apiClient, {
      taskId,
      sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "follow-up and parked prompt should finish on the same session",
      timeout: 30_000,
    });

    const { messages } = await apiClient.listSessionMessages(sessionId);
    const followUpIndex = messages.findIndex(
      (message) =>
        message.author_type.toLowerCase() === "user" && message.content.trim() === FOLLOW_UP_PROMPT,
    );
    const parkedIndex = messages.findIndex(
      (message) =>
        message.author_type.toLowerCase() === "user" && message.content.trim() === PARKED_PROMPT,
    );
    expect(followUpIndex).toBeGreaterThanOrEqual(0);
    expect(parkedIndex).toBeGreaterThan(followUpIndex);
    expect(
      messages.filter(
        (message) =>
          message.author_type.toLowerCase() === "user" &&
          message.content.trim() === FOLLOW_UP_PROMPT,
      ),
    ).toHaveLength(1);
    expect(
      messages.filter(
        (message) =>
          message.author_type.toLowerCase() === "user" && message.content.trim() === PARKED_PROMPT,
      ),
    ).toHaveLength(1);
    expect(
      messages.filter(
        (message) =>
          message.author_type.toLowerCase() === "agent" &&
          message.content.trim() === FOLLOW_UP_RESPONSE,
      ),
    ).toHaveLength(1);
    await expect
      .poll(() => waitForSessionExecution(apiClient, taskId, sessionId))
      .toBe(executionId);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile queued-prompt follow-up");
  });
});
