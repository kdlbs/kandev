import fs from "node:fs";
import path from "node:path";
import { randomUUID } from "node:crypto";
import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import { registerSeparateQueueRows } from "../../helpers/message-queue-settings";
import { waitForActiveSessionSupportsSteering } from "../../helpers/session-store";
import {
  seedRunningGeneratingSession,
  type SeedRunningGeneratingSessionOptions,
} from "../../helpers/generating-session";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

registerSeparateQueueRows(test);

let sessionToStopAfterTest: { taskId: string; sessionId: string } | undefined;

async function seedRunningSession(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  options: SeedRunningGeneratingSessionOptions = {},
) {
  return seedRunningGeneratingSession(testPage, apiClient, seedData, title, {
    ...options,
    onSessionCreated: (identity) => {
      sessionToStopAfterTest = identity;
    },
  });
}

test.afterEach(async ({ apiClient }) => {
  const identity = sessionToStopAfterTest;
  sessionToStopAfterTest = undefined;
  if (!identity) return;

  const readState = async () => {
    const { sessions } = await apiClient.listTaskSessions(identity.taskId);
    return sessions.find((session) => session.id === identity.sessionId)?.state ?? "MISSING";
  };
  const terminalStates = /^(CANCELLED|COMPLETED|FAILED|WAITING_FOR_INPUT|MISSING)$/;
  if (terminalStates.test(await readState())) return;

  await apiClient
    .stopSession({
      session_id: identity.sessionId,
      reason: "running-input-queue e2e cleanup",
      force: true,
    })
    .catch(() => undefined);
  await expect
    .poll(readState, {
      timeout: 20_000,
      message: "The running input queue session should stop before the next test",
    })
    .toMatch(terminalStates);
});

// Running input queues in submission order even for an agent that advertises
// prompt queueing. The withdrawn concurrent experiments never bypass the queue.

test.describe.serial("Running input queues behind the active turn", () => {
  test.describe.configure({ retries: 0 });

  test("queues input while the active turn is generating", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { session } = await seedRunningSession(
      testPage,
      apiClient,
      seedData,
      "Running input queues",
    );

    await waitForActiveSessionSupportsSteering(testPage, false);
    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    await typeWhileBusy(testPage, editor, "queue this follow-up");
    await testPage.getByTestId("submit-message-button").click();

    await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    await expect(
      session.activeChat().getByTestId("user-message-bubble").filter({
        hasText: "queue this follow-up",
      }),
    ).not.toBeVisible();
    await testPage.getByTestId("queue-chip").click();
    await expect(
      session.activeChat().getByTestId("queued-ghost-list").getByTestId("queue-entry-text").first(),
    ).toHaveText("queue this follow-up");
  });

  test("keeps a later message behind an already queued message", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { session, taskId, sessionId } = await seedRunningSession(
      testPage,
      apiClient,
      seedData,
      "Running input queue order",
      { sleepSeconds: 60 },
    );

    await waitForActiveSessionSupportsSteering(testPage, false);
    const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
    await apiClient.queueMessage(queueIdentity, "already queued");

    const chat = session.activeChat();
    await expect(chat.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });

    const editor = chat.locator(".tiptap.ProseMirror:visible");
    await typeWhileBusy(testPage, editor, "queued after");
    await testPage.getByTestId("submit-message-button").click();

    await chat.getByTestId("queue-chip").click();
    const entries = chat.getByTestId("queued-ghost-list").getByTestId("queue-entry-text");
    await expect(entries).toHaveCount(2, { timeout: 10_000 });
    await expect(entries.nth(0)).toHaveText("already queued");
    await expect(entries.nth(1)).toHaveText("queued after");
  });

  test("drains queued input once after normal completion", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const releaseMarker = path.join(backend.tmpDir, `queue-drain-${randomUUID()}.release`);
    const { session } = await seedRunningSession(
      testPage,
      apiClient,
      seedData,
      "Running input drains after completion",
      {
        predecessorPrompt: `e2e:message("Queue drain ready")\ne2e:await_file(${JSON.stringify(releaseMarker)})`,
      },
    );
    try {
      await waitForActiveSessionSupportsSteering(testPage, false);
      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "queued follow-up after completion");
      await testPage.getByTestId("submit-message-button").click();
      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });

      fs.writeFileSync(releaseMarker, "");
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible({ timeout: 30_000 });
      const bubbles = session
        .activeChat()
        .getByTestId("user-message-bubble")
        .filter({ hasText: "queued follow-up after completion" });
      await expect(bubbles).toHaveCount(1, { timeout: 15_000 });
    } finally {
      fs.writeFileSync(releaseMarker, "");
    }
  });

  test.describe("prompt queueing advertisement absent", () => {
    test.beforeAll(async ({ backend }) => {
      await backend.restart({ KANDEV_MOCK_AGENT_PROMPT_QUEUEING: "false" });
    });

    test.afterAll(async ({ backend }) => {
      await backend.restart();
    });

    test("still queues input while running", async ({ testPage, apiClient, seedData }) => {
      test.setTimeout(120_000);
      const { session } = await seedRunningSession(
        testPage,
        apiClient,
        seedData,
        "Running input without queueing advertisement",
      );

      await waitForActiveSessionSupportsSteering(testPage, false);
      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "advertisement absent follow-up");
      await testPage.getByTestId("submit-message-button").click();
      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    });
  });
});
