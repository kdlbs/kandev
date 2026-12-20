import fs from "node:fs/promises";
import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { pollUntil } from "../../helpers/poll-until";
import { seedIdleSession } from "../../helpers/session";
import { listTransientRetryNotices } from "../../helpers/transient-retry";
import { SessionPage } from "../../pages/session-page";
import {
  openQuickChatSetup,
  prepareMockCodexProfile,
  selectAgentIfNeeded,
} from "../chat/quick-chat-helpers";
import { completeQuickChatOpening } from "../chat/quick-chat-opening-composer-helpers";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

type SessionMessage = Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"][number];

async function expectRetainedTurnAfterRetryCancel(session: SessionPage) {
  const chat = session.activeChat();
  // Cancelling a retry can leave a cancellation notice beside the retained
  // turn failure, so do not require it to be the only recovery message.
  await expect(chat.getByTestId("session-recovery-action-message").first()).toBeVisible();
  await expect(chat.getByTestId("turn-error-dismiss-button")).toBeVisible();
  await expect(session.recoveryResumeButton()).toHaveCount(0);
  await expect(session.transientRetryCard()).toBeHidden();
  await expect(chat.getByTestId("chat-input-area")).toBeVisible();
}

async function waitForRetryNotice(
  apiClient: ApiClient,
  sessionId: string,
  minimumAttempt: number,
  timeout = 45_000,
): Promise<SessionMessage> {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.type === "status" &&
          message.metadata?.retrying === true &&
          typeof message.metadata.attempt === "number" &&
          message.metadata.attempt >= minimumAttempt,
      );
    },
    (message): message is SessionMessage => message !== undefined,
    timeout,
    `waiting for persisted transient retry attempt ${minimumAttempt}`,
  );
}

test.describe("transient provider error (529 Overloaded) retry", () => {
  test.afterEach(async ({ testPage, apiClient, backend }, testInfo) => {
    if (testInfo.status === testInfo.expectedStatus) return;
    const sessionId = await new SessionPage(testPage)
      .activeChat()
      .getAttribute("data-session-id", { timeout: 1_000 })
      .catch(() => null);
    if (!sessionId) return;

    // Retain first-attempt evidence without recording prompts, credentials,
    // tool arguments, or arbitrary provider error data from the backend log.
    const fields = [
      "ts",
      "level",
      "msg",
      "task_id",
      "session_id",
      "execution_id",
      "agent_execution_id",
      "prompt_generation",
      "event_prompt_generation",
      "session_state",
      "stop_reason",
      "attempt",
      "is_error",
    ];
    const logs = (await fs.readFile(backend.logPath, "utf8").catch(() => ""))
      .split("\n")
      .flatMap((line) => {
        try {
          const objectStart = line.lastIndexOf("\t{");
          const record = JSON.parse(
            objectStart >= 0 ? line.slice(objectStart + 1) : line,
          ) as Record<string, unknown>;
          if (record.session_id !== sessionId) return [];
          if (objectStart >= 0) {
            const header = line.slice(0, objectStart).split("\t");
            record.ts = header[0];
            record.msg = header.at(-1);
          }
          return [
            Object.fromEntries(
              fields.filter((key) => key in record).map((key) => [key, record[key]]),
            ),
          ];
        } catch {
          return [];
        }
      })
      .slice(-200);
    const turns = await apiClient.listSessionTurns(sessionId).catch(() => null);
    const history = await apiClient.listSessionMessages(sessionId).catch(() => null);
    await testInfo.attach("transient-retry-settlement", {
      contentType: "application/json",
      body: JSON.stringify({
        sessionId,
        logs,
        turns: turns?.turns.map(({ id, started_at, completed_at }) => ({
          id,
          started_at,
          completed_at,
        })),
        messages: history?.messages.map(({ id, turn_id, type, author_type, metadata }) => ({
          id,
          turn_id,
          type,
          author_type,
          retrying: metadata?.retrying,
          attempt: metadata?.attempt,
          retry_in_seconds: metadata?.retry_in_seconds,
          retry_at: metadata?.retry_at,
        })),
      }),
    });
  });

  test("Quick Chat opening prompt recovers from a Codex 429 after reload", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    test.setTimeout(120_000);
    await prepareMockCodexProfile(apiClient, backend);
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock Codex");
    const prompt = "/codex-rate-limit:2";
    const started = await completeQuickChatOpening(testPage, dialog, apiClient, prompt, {
      submit: (button) => button.click(),
      expectExactPrompt: true,
    });

    const firstNotice = await waitForRetryNotice(apiClient, started.session_id, 1);
    const activeNotices = await listTransientRetryNotices(apiClient, started.session_id);
    expect(activeNotices).toHaveLength(1);
    expect(activeNotices[0]).toMatchObject({ id: firstNotice.id, attempt: 1 });
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(started.task_id);
        return sessions.find((session) => session.id === started.session_id)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    await expect(testPage.getByTestId("transient-retry-card")).toBeVisible();
    await expect(dialog.locator(".tiptap.ProseMirror:visible").last()).toBeEmpty();

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    await expect
      .poll(
        async () =>
          (await apiClient.listSessionMessages(started.session_id)).messages.filter(
            (message) => message.author_type === "user" && message.content === prompt,
          ).length,
      )
      .toBe(1);
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(started.session_id);
          return messages.some(
            (message) =>
              message.author_type === "agent" &&
              message.content.includes("Codex rate limit cleared after 2 transient failure(s)"),
          );
        },
        { timeout: 30_000 },
      )
      .toBe(true);

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    const finalMessages = (await apiClient.listSessionMessages(started.session_id)).messages;
    expect(finalMessages.filter((message) => message.author_type === "user")).toEqual([
      expect.objectContaining({ content: prompt }),
    ]);
    expect(await listTransientRetryNotices(apiClient, started.session_id)).toHaveLength(0);
  });

  test("Cancel stops the retry for a Codex 429 Quick Chat opening prompt", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    test.setTimeout(120_000);
    await prepareMockCodexProfile(apiClient, backend);
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock Codex");
    const prompt = "/codex-rate-limit:9";
    const started = await completeQuickChatOpening(testPage, dialog, apiClient, prompt, {
      submit: (button) => button.click(),
      expectExactPrompt: true,
    });

    const firstNotice = await waitForRetryNotice(apiClient, started.session_id, 1);
    expect(await listTransientRetryNotices(apiClient, started.session_id)).toEqual([
      expect.objectContaining({ id: firstNotice.id, attempt: 1 }),
    ]);
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessions(started.task_id);
        return sessions.find((session) => session.id === started.session_id)?.state;
      })
      .toBe("WAITING_FOR_INPUT");
    await expect(testPage.getByTestId("transient-retry-card")).toBeVisible();
    await expect(dialog.locator(".tiptap.ProseMirror:visible").last()).toBeEmpty();
    await testPage.getByTestId("recovery-cancel-retry-button").click();

    await expect
      .poll(async () => (await listTransientRetryNotices(apiClient, started.session_id)).length)
      .toBe(0);
    await expect(
      testPage.getByText("Automatic retry was cancelled. You can send another message.", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(dialog.locator(".tiptap.ProseMirror:visible").last()).toBeEditable();
    const beforeReload = (await apiClient.listSessionMessages(started.session_id)).messages;
    expect(beforeReload.filter((message) => message.author_type === "user")).toEqual([
      expect.objectContaining({ content: prompt }),
    ]);

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    const afterReload = (await apiClient.listSessionMessages(started.session_id)).messages;
    expect(afterReload.filter((message) => message.author_type === "user")).toEqual([
      expect.objectContaining({ content: prompt }),
    ]);
    expect(await listTransientRetryNotices(apiClient, started.session_id)).toHaveLength(0);
  });

  test("shows the yellow retrying card, not the red error banner", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedIdleSession(testPage, apiClient, seedData, "Overloaded Retry Test");
    const sessionId = await session.activeChat().getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat did not expose a session id");
    const firstRetryNotice = waitForRetryNotice(apiClient, sessionId, 1);

    // /overloaded:9 keeps failing so the retry loop stays visible until cancel.
    await session.sendMessage("/overloaded:9");
    await firstRetryNotice;

    // The calm yellow "retrying" card + Cancel button must appear...
    await expect(session.transientRetryCard()).toHaveCount(1);
    await expect(session.recoveryCancelRetryButton()).toBeVisible();

    // ...and the red recovery banner must NOT be shown yet (retries in flight).
    await expect(session.recoveryResumeButton()).toBeHidden();

    // Stop the retry loop before this worker starts another task.
    await session.recoveryCancelRetryButton().click();
    await expectRetainedTurnAfterRetryCancel(session);
  });

  test("Cancel stops the retry loop and surfaces the retained turn error", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedIdleSession(testPage, apiClient, seedData, "Overloaded Cancel Test");
    const sessionId = await session.activeChat().getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat did not expose a session id");
    const firstRetryNotice = waitForRetryNotice(apiClient, sessionId, 1);

    await session.sendMessage("/overloaded:9");
    await firstRetryNotice;

    const cancelButton = session.recoveryCancelRetryButton();
    await expect(cancelButton).toBeVisible({ timeout: 10_000 });

    await cancelButton.click();

    await expect
      .poll(async () => (await listTransientRetryNotices(apiClient, sessionId)).length, {
        timeout: 30_000,
      })
      .toBe(0);

    // Cancelling settles the retained turn: the runtime stays usable and the
    // inline error replaces the retry card, so no restart recovery is needed.
    await expectRetainedTurnAfterRetryCancel(session);
  });

  test("retries are paced — the attempt counter advances across the backoff", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const session = await seedIdleSession(testPage, apiClient, seedData, "Overloaded Backoff Test");
    const sessionId = await session.activeChat().getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat did not expose a session id");

    // /overloaded:9 keeps failing, so each backoff retry re-drives the prompt
    // and the orchestrator advances the attempt counter. Read the persisted
    // status row instead of depending on a websocket notification. The row is
    // the durable contract and remains observable when a busy gateway drops a
    // short-lived notification.
    const firstNoticePromise = waitForRetryNotice(apiClient, sessionId, 1);
    await session.sendMessage("/overloaded:9");
    const firstNotice = await firstNoticePromise;
    const firstMetadata = firstNotice.metadata as Record<string, unknown>;
    expect(firstMetadata).toMatchObject({ attempt: 1, retry_in_seconds: 5 });
    const createdAt = Date.parse(String(firstNotice.created_at));
    const retryAt = Date.parse(String(firstMetadata.retry_at));
    expect(Number.isFinite(createdAt)).toBe(true);
    expect(Number.isFinite(retryAt)).toBe(true);
    expect(retryAt - createdAt).toBeGreaterThanOrEqual(4_000);
    expect(retryAt - createdAt).toBeLessThanOrEqual(6_000);

    await expect(session.transientRetryCard()).toBeVisible({ timeout: 30_000 });
    await expect(session.transientRetryCard()).toContainText(/attempt [1-5] of 5/i);

    const advancedNotice = await waitForRetryNotice(apiClient, sessionId, 2);
    const advancedMetadata = advancedNotice.metadata as Record<string, unknown>;
    expect(advancedMetadata.attempt).toBeGreaterThanOrEqual(2);

    const advanced = await listTransientRetryNotices(apiClient, sessionId);
    expect(advanced).toHaveLength(1);
    const firstNoticeId = advancedNotice.id;
    await expect(session.transientRetryCard()).toHaveCount(1);
    await expect(session.transientRetryCard()).toContainText(/attempt [2-5] of 5/i);

    await testPage.reload();
    await session.waitForLoad();
    const afterReload = await listTransientRetryNotices(apiClient, sessionId);
    expect(afterReload).toHaveLength(1);
    expect(afterReload[0].id).toBe(firstNoticeId);
    expect(afterReload[0].attempt).toBeGreaterThanOrEqual(2);
    await expect(session.transientRetryCard()).toHaveCount(1);
    await expect(session.transientRetryCard()).toContainText(/attempt [2-5] of 5/i);

    await session.recoveryCancelRetryButton().click();
    await expectRetainedTurnAfterRetryCancel(session);
  });

  test("a 529 on the very first turn retries (launch prompt is cached)", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Start the task with the failing prompt as the INITIAL turn. Initial
    // launches go through LaunchPreparedSession, not PromptTask, so the prompt
    // must be cached there too or the retry would park behind a stuck card.
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Initial Overload Test",
      seedData.agentProfileId,
      {
        description: "/overloaded:9",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    if (!task.session_id) throw new Error("Initial launch did not create a session");
    // Navigation can finish after the first backoff. A persisted second attempt
    // proves that the cached launch prompt was submitted again.
    const advancedNotice = await waitForRetryNotice(apiClient, task.session_id, 2);
    expect(advancedNotice.metadata?.attempt).toBeGreaterThanOrEqual(2);
    await expect(session.transientRetryCard()).toHaveCount(1);
    await expect(session.transientRetryCard()).toContainText(/attempt [2-5] of 5/i);

    await session.recoveryCancelRetryButton().click();
    await expectRetainedTurnAfterRetryCancel(session);
  });
});
