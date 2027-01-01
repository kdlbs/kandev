import { type Locator, type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { typeWhileBusy, waitForComposerQueueMode } from "../../helpers/type-while-busy";
import { SessionPage } from "../../pages/session-page";
import { seedRunningGeneratingSession } from "../../helpers/generating-session";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { waitForSessionAgentctlReady } from "../../helpers/session-store";
import { expectFullQueueScrolls, seedFullQueueTask } from "./message-queue-scroll-helpers";
import { startQuickChatFromSetup } from "./quick-chat-helpers";
import {
  expectSendNowInterruptsRunningFIFOTurn,
  expectSendNowWorkflowRunning,
} from "./message-queue-workflow-helpers";
import {
  registerSeparateQueueRows,
  requestMessageQueueSettings,
} from "../../helpers/message-queue-settings";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { mockTurnGate } from "../../helpers/mock-turn-gate";

registerSeparateQueueRows(test);

test("Send Now keeps a workflow transition running", async ({ testPage, apiClient, seedData }) => {
  await expectSendNowWorkflowRunning(testPage, apiClient, seedData, false);
});

test("Send Now interrupts a running FIFO turn", async ({ testPage, apiClient, seedData }) => {
  test.setTimeout(150_000);
  const gateway = watchWs(testPage);
  await expectSendNowInterruptsRunningFIFOTurn(testPage, apiClient, seedData, false, gateway);
});

// ---------------------------------------------------------------------------
// Quick Chat queue tests
// ---------------------------------------------------------------------------

/**
 * Open the collapsed queue panel by clicking the floating chip. The chip
 * appears above the chat input once at least one message is queued; the
 * panel only mounts after a click (collapsed by default).
 */
async function openQueuePanel(scope: Locator | Page): Promise<void> {
  const chip = scope.getByTestId("queue-chip");
  await expect(chip).toBeVisible({ timeout: 10_000 });
  await chip.click();
  await expect(scope.getByTestId("queued-ghost-list")).toBeVisible({ timeout: 5_000 });
}

async function openQuickChatWithAgent(page: Page): Promise<Locator> {
  await page.goto("/");
  await page.waitForLoadState("networkidle");

  const modifier = process.platform === "darwin" ? "Meta" : "Control";
  await page.keyboard.press(`${modifier}+Shift+q`);

  const dialog = page.getByRole("dialog", { name: "Quick Chat" });
  await expect(dialog).toBeVisible({ timeout: 10_000 });

  const setup = dialog.getByTestId("quick-chat-setup");
  if (!(await setup.isVisible({ timeout: 1_000 }).catch(() => false))) {
    await dialog.getByTestId("quick-chat-add-menu-trigger").click();
    await page.getByTestId("quick-chat-new-agent").click();
  }
  await expect(setup).toBeVisible({ timeout: 5_000 });

  const agentSelector = dialog.getByTestId("agent-profile-selector");
  if (
    await agentSelector
      .getByText("Select agent", { exact: false })
      .isVisible()
      .catch(() => false)
  ) {
    await agentSelector.click();
    await page.getByRole("option").first().click();
  }
  const quickChatStarted = waitForHttp(page, "POST", /^\/api\/v1\/workspaces\/[^/]+\/quick-chat$/, {
    timeout: 30_000,
  });
  await startQuickChatFromSetup(dialog, page, "/e2e:simple-message", quickChatStarted);
  const startResponse = await quickChatStarted;
  expect(startResponse.ok(), "Quick Chat startup request should succeed").toBe(true);
  return dialog;
}

test.describe("Quick chat queue", () => {
  test("keyboard and button queue submissions preserve panel controls and deliver both messages", async ({
    testPage,
    backend,
  }) => {
    test.setTimeout(90_000);
    const completion = "Quick chat predecessor complete";
    const turn = mockTurnGate(backend.tmpDir, completion);
    try {
      const dialog = await openQuickChatWithAgent(testPage);
      const editor = dialog.locator(".tiptap.ProseMirror");
      const modifier = process.platform === "darwin" ? "Meta" : "Control";
      await editor.fill(turn.prompt);
      await expect(editor).toContainText("Queue blocking turn started");
      await editor.press(`${modifier}+Enter`);
      await expect(new SessionPage(testPage).agentStatus(dialog)).toBeVisible({
        timeout: 15_000,
      });
      await waitForComposerQueueMode(dialog);

      const submit = dialog.getByTestId("submit-message-button");
      const cancel = dialog.getByTestId("cancel-agent-button");
      await expect(submit).not.toBeVisible();
      await expect(cancel).toBeVisible();
      const keyboardMarker = "quick-chat keyboard delivery";
      const buttonMarker = "quick-chat button delivery";
      await typeWhileBusy(testPage, editor, `e2e:message("${keyboardMarker}")`);
      await editor.press(`${modifier}+Enter`);

      const chip = dialog.getByTestId("queue-chip");
      const panel = dialog.getByTestId("queued-ghost-list");
      await expect(chip).toBeVisible({ timeout: 10_000 });
      await expect(chip).toContainText("queued");
      await expect(panel).not.toBeVisible();
      await chip.click();
      await expect(panel).toBeVisible();
      await expect(chip).not.toBeVisible();
      await dialog.getByTestId("queue-close").click();
      await expect(panel).not.toBeVisible();
      await expect(chip).toBeVisible();

      await openQueuePanel(dialog);
      // Escape must reach the queue disclosure rather than the composer guard.
      await dialog.getByTestId("queue-close").focus();
      await testPage.keyboard.press("Escape");
      await expect(panel).not.toBeVisible();
      await expect(chip).toBeVisible();

      await typeWhileBusy(testPage, editor, `e2e:message("${buttonMarker}")`);
      await expect(submit).toBeVisible();
      await submit.click();
      await expect(chip).toBeVisible();
      await expect(cancel).toBeVisible();
      await openQueuePanel(dialog);
      await expect(panel.getByTestId("queue-entry")).toHaveCount(2);

      await turn.release();
      await expect(
        dialog
          .locator("[data-agent-message-body][data-message-id]")
          .filter({ hasText: completion }),
      ).toHaveCount(1, { timeout: 30_000 });
      await expectSeparateTurnsInOrder(dialog, [keyboardMarker, buttonMarker]);
      await expect(
        dialog.locator('[data-placeholder="Continue working on the task..."]'),
      ).toBeVisible({
        timeout: 30_000,
      });
      await expect(panel).not.toBeVisible();
      await expect(chip).not.toBeVisible();
    } finally {
      await turn.release();
    }
  });
});

// ---------------------------------------------------------------------------
// Task session queue tests
// ---------------------------------------------------------------------------

type SeededSessionPage = SessionPage & {
  taskId: string;
  sessionId: string;
};

async function seedTaskAndWaitForIdle(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  description = "/e2e:simple-message",
): Promise<SeededSessionPage> {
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

  await testPage.goto(`/t/${task.id}`);

  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  if (!task.session_id) {
    throw new Error("task did not have a primary session");
  }

  return Object.assign(session, { taskId: task.id, sessionId: task.session_id });
}

async function queueMessages(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
  messages: string[],
): Promise<void> {
  const identity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
  for (const message of messages) {
    await apiClient.queueMessage(identity, message);
  }
}

function scriptedQueueMessage(marker: string, delayMs = 250): string {
  return `e2e:delay(${delayMs})\ne2e:message("${marker}")`;
}

async function expectSeparateTurnsInOrder(scope: Locator, markers: string[]): Promise<void> {
  const agentBodies = scope.locator("[data-agent-message-body][data-message-id]");
  for (const marker of markers) {
    await expect(agentBodies.filter({ hasText: marker })).toHaveCount(1, { timeout: 45_000 });
  }

  const agentTexts = await agentBodies.allTextContents();
  const agentIndexes = markers.map((marker) =>
    agentTexts.findIndex((text) => text.includes(marker)),
  );
  expect(agentIndexes.every((index) => index >= 0)).toBe(true);
  expect(agentIndexes).toEqual([...agentIndexes].sort((a, b) => a - b));

  const userTexts = await scope.getByTestId("user-message-bubble").allTextContents();
  const userIndexes = markers.map((marker) => userTexts.findIndex((text) => text.includes(marker)));
  expect(userIndexes.every((index) => index >= 0)).toBe(true);
  expect(new Set(userIndexes).size).toBe(markers.length);
  expect(userIndexes).toEqual([...userIndexes].sort((a, b) => a - b));
}

test.describe("Task session queue", () => {
  test("automatic merge compacts compatible user rows and disabled mode keeps them separate", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Automatic queue merge", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
      agentProfileId: seedData.agentProfileId,
    });
    const queueIdentity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
    await requestMessageQueueSettings(apiClient, "PATCH", { auto_merge_enabled: true });

    await apiClient.queueMessage(queueIdentity, "automatic first");
    await apiClient.queueMessage(queueIdentity, "automatic second");
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await openQueuePanel(session.activeChat());
    const panel = session.activeChat().getByTestId("queued-ghost-list");
    const entries = panel.getByTestId("queue-entry-text");
    await expect(entries).toHaveCount(1);
    const autoMerge = panel.getByTestId("queue-auto-merge");
    await expect(autoMerge).toHaveAttribute("data-state", "checked");
    await autoMerge.click();
    await expect(autoMerge).toHaveAttribute("data-state", "unchecked");

    await expect(entries.first()).toContainText("automatic first");
    await expect(entries.first()).toContainText("automatic second");

    await requestMessageQueueSettings(apiClient, "PATCH", { auto_merge_enabled: false });
    await requestMessageQueueSettings(apiClient, "PATCH", { auto_merge_enabled: true });
    await expect(autoMerge).toHaveAttribute("data-state", "unchecked");
    await apiClient.queueMessage(queueIdentity, "separate third");
    await apiClient.queueMessage(queueIdentity, "separate fourth");
    await expect(entries).toHaveCount(3, { timeout: 10_000 });
    await expect(entries.nth(1)).toHaveText("separate third");
    await expect(entries.nth(2)).toHaveText("separate fourth");
    await autoMerge.click();
    await expect(autoMerge).toHaveAttribute("data-state", "checked");
    await expect(entries).toHaveCount(1);
    await expect(entries).toHaveText(
      "automatic first\n\nautomatic second\n\nseparate third\n\nseparate fourth",
    );
    await testPage.reload();
    await session.waitForLoad();
    await openQueuePanel(session.activeChat());
    await expect(session.activeChat().getByTestId("queue-entry-text")).toHaveCount(1);
  });

  test("automatic merge accepts a compatible message into a full queue", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId, session } = await seedFullQueueTask(
      testPage,
      apiClient,
      seedData,
      "Full queue auto merge",
    );

    await test.step("full queue scrolls internally without hiding the composer", async () => {
      await expectFullQueueScrolls(session);
      await session.activeChat().getByTestId("queue-close").click();
      await expect(session.activeChat().getByTestId("queued-ghost-list")).not.toBeVisible();
    });

    // The queue is at capacity (10 separate rows, auto-merge off per spec
    // isolation). Enabling automatic merge must fold the next compatible
    // message into the tail instead of rejecting it as "queue full".
    await requestMessageQueueSettings(apiClient, "PATCH", { auto_merge_enabled: true });
    const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
    await apiClient.queueMessage(queueIdentity, "folded while full");

    const chat = session.activeChat();
    const chip = chat.getByTestId("queue-chip");
    await expect(chip).toBeVisible({ timeout: 10_000 });
    await chip.click();
    const panel = chat.getByTestId("queued-ghost-list");
    const entries = panel.getByTestId("queue-entry-text");
    await expect(entries).toHaveCount(10);
    await expect(entries.last()).toContainText("Queued item 10");
    await expect(entries.last()).toContainText("folded while full");
  });

  test("queue message via submit button on task session page", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(90_000);
    const completion = "Task page predecessor complete";
    const turn = mockTurnGate(backend.tmpDir, completion);
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue button test",
      );

      // Keep a real agent turn running while the message is queued.
      await session.sendMessage(turn.prompt);
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await waitForComposerQueueMode(testPage);

      // Type a message while agent is busy.
      const editor = testPage.locator(".tiptap.ProseMirror").first();
      const marker = "task-page queued response";
      await typeWhileBusy(testPage, editor, `e2e:message("${marker}")`);

      // Both submit and cancel-agent buttons should be visible.
      const submitBtn = testPage.getByTestId("submit-message-button");
      const cancelAgentBtn = testPage.getByTestId("cancel-agent-button");
      await expect(submitBtn).toBeVisible({ timeout: 5_000 });
      await expect(cancelAgentBtn).toBeVisible();

      // Click the submit button to queue the message.
      await submitBtn.click();

      // Collapsed chip is the queued-message indicator on the task session page.
      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });

      // Expand once so we can verify the per-entry Remove control is present.
      await openQueuePanel(testPage);
      await expect(testPage.getByTitle("Remove queued message")).toBeVisible({ timeout: 5_000 });

      await turn.release();
      await expect(
        session.chat
          .locator("[data-agent-message-body][data-message-id]")
          .filter({ hasText: completion }),
      ).toHaveCount(1, { timeout: 30_000 });
      // Require the queued payload to execute before the agent becomes idle.
      await expectSeparateTurnsInOrder(session.chat, [marker]);
      await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    } finally {
      await turn.release();
    }
  });

  test("Send Now resumes Auto-run with the selected row first", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const gateway = watchWs(testPage);
    const markerB = "targeted B response";
    const replacement = mockTurnGate(backend.tmpDir, markerB, { announceStart: false });
    const releaseEnv = await backend.useEnv({
      KANDEV_E2E_CANCEL_HOLD_DURATION: "8s",
      KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT: "12s",
    });
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue Send Now row test",
      );
      await session.sendMessage("/e2e:cancel-hold send-now-held-provider");
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await expect(session.chat.getByText("send-now-held-provider", { exact: true })).toBeVisible({
        timeout: 15_000,
      });
      const taskID = new URL(testPage.url()).pathname.split("/").pop();
      if (!taskID) throw new Error("task URL did not contain a task ID");
      const workflowStepBefore = (await apiClient.getTask(taskID)).workflow_step_id;

      const markerA = "targeted A response";
      const markerC = "targeted C response";
      const task = await apiClient.getTask(taskID);
      const sessionID = task.primary_session_id;
      if (!sessionID) throw new Error("task did not have a primary session");
      await queueMessages(apiClient, taskID, sessionID, [
        scriptedQueueMessage(markerA),
        replacement.prompt,
        scriptedQueueMessage(markerC),
      ]);

      await openQueuePanel(testPage);
      const panel = testPage.getByTestId("queued-ghost-list");
      await expect(panel.getByTestId("queue-entry-text")).toHaveCount(3);
      const autoRun = panel.getByTestId("queue-auto-run");
      await expect(autoRun).toHaveAttribute("data-state", "checked");
      await autoRun.click();
      await expect(autoRun).toHaveAttribute("data-state", "unchecked");

      const target = panel.getByTestId("queue-entry").filter({ hasText: markerB });
      await expect(target).toBeVisible();
      await target.hover();
      const sendNow = target.getByTestId("queue-entry-send-now");
      await expect(sendNow).toBeVisible({ timeout: 10_000 });
      await expect(sendNow).toBeEnabled({ timeout: 10_000 });
      const sendErrors: string[] = [];
      testPage.on("console", (message) => {
        if (message.text().includes("Failed to send queued message now:")) {
          sendErrors.push(message.text());
        }
      });
      const sendNowResponse = gateway.waitForResponse("message.queue.send_now");
      await sendNow.click();
      await sendNowResponse;

      // The selected replacement message proves cancellation and admission settled.
      await expect(
        session.chat.getByTestId("user-message-bubble").filter({ hasText: markerB }),
      ).toHaveCount(1, { timeout: 20_000 });

      expect(sendErrors).toEqual([]);
      await expect(panel.getByTestId("queue-entry-text")).toHaveCount(2, { timeout: 10_000 });
      await expect(panel.getByTestId("queue-entry-text").nth(0)).toContainText(markerA);
      await expect(panel.getByTestId("queue-entry-text").nth(1)).toContainText(markerC);
      await expect(autoRun).toHaveAttribute("data-state", "checked", { timeout: 10_000 });

      // Send Now's internal interruption must not behave like an explicit user
      // cancellation. Check while the selected replacement turn is still active;
      // successful turn completion may legitimately advance the workflow later.
      await expect(session.agentStatus()).toBeVisible({ timeout: 20_000 });
      expect((await apiClient.getTask(taskID)).workflow_step_id).toBe(workflowStepBefore);

      await replacement.release();
      await expectSeparateTurnsInOrder(session.chat, [markerB, markerA, markerC]);
      await session.waitForChatIdle({ timeout: 45_000 });
      await expect(panel).not.toBeVisible({ timeout: 15_000 });
      await expect(session.chat).not.toContainText("Turn cancelled by user");
    } finally {
      try {
        await replacement.release();
      } finally {
        await releaseEnv();
      }
    }
  });

  test("Auto-run OFF finishes the current turn, survives reload, then resumes FIFO", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const completion = "Auto-run predecessor complete";
    const turn = mockTurnGate(backend.tmpDir, completion);
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue Auto-run hold and resume",
      );
      await session.sendMessage(turn.prompt);
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await waitForComposerQueueMode(testPage);

      const taskID = new URL(testPage.url()).pathname.split("/").pop();
      if (!taskID) throw new Error("task URL did not contain a task ID");
      const task = await apiClient.getTask(taskID);
      const sessionID = task.primary_session_id;
      if (!sessionID) throw new Error("task did not have a primary session");
      const markers = ["auto-run A response", "auto-run B response", "auto-run C response"];
      await queueMessages(
        apiClient,
        taskID,
        sessionID,
        markers.map((marker) => scriptedQueueMessage(marker)),
      );
      await openQueuePanel(testPage);
      let panel = testPage.getByTestId("queued-ghost-list");
      await expect(panel.getByTestId("queue-entry-text")).toHaveCount(3);
      let autoRun = panel.getByTestId("queue-auto-run");
      await expect(autoRun).toHaveAttribute("data-state", "checked");
      await autoRun.click();
      await expect(autoRun).toHaveAttribute("data-state", "unchecked");

      await turn.release();
      await expect(
        session.chat
          .locator("[data-agent-message-body][data-message-id]")
          .filter({ hasText: completion }),
      ).toHaveCount(1, { timeout: 30_000 });
      await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByTestId("queue-entry-text")).toHaveCount(3);
      await expect(autoRun).toHaveAttribute("data-state", "unchecked");

      await testPage.reload();
      await session.waitForLoad();
      await openQueuePanel(testPage);
      panel = testPage.getByTestId("queued-ghost-list");
      autoRun = panel.getByTestId("queue-auto-run");
      await expect(panel.getByTestId("queue-entry-text")).toHaveCount(3);
      await expect(autoRun).toHaveAttribute("data-state", "unchecked");

      await autoRun.click();
      await expectSeparateTurnsInOrder(session.chat, markers);
      await session.waitForChatIdle({ timeout: 45_000 });
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible({ timeout: 15_000 });
    } finally {
      await turn.release();
    }
  });

  test("editing a later queued entry does not pause earlier FIFO delivery", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const gateway = watchWs(testPage);

    const turn = mockTurnGate(backend.tmpDir, "Queue predecessor complete");
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue edit lease ordering test",
      );
      await waitForSessionAgentctlReady(testPage, session.sessionId);
      await session.sendMessage(turn.prompt);
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await waitForComposerQueueMode(testPage);
      const queueIdentity = await apiClient.getQueueSessionIdentity(
        session.taskId,
        session.sessionId,
      );

      await queueMessages(apiClient, session.taskId, session.sessionId, [
        scriptedQueueMessage("first queued"),
        scriptedQueueMessage("second queued"),
      ]);
      await openQueuePanel(testPage);

      const rows = testPage.getByTestId("queue-entry");
      await expect(rows).toHaveCount(2, { timeout: 10_000 });
      await rows.nth(1).getByTestId("queue-entry-edit").click();

      const textarea = testPage.getByTestId("queue-edit-textarea");
      await expect(textarea).toBeVisible({ timeout: 5_000 });
      await textarea.fill(scriptedQueueMessage("second edited"));

      await turn.release();

      // The later entry stays leased while the earlier FIFO turn drains.
      await waitForAgentMessage(apiClient, session.sessionId, "first queued");
      await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(1);

      const saveResponse = gateway.waitForResponse("message.queue.update");
      await testPage.getByRole("button", { name: "Save", exact: true }).click();
      await saveResponse;

      // Saving releases the lease and resumes Auto-run for the edited entry.
      await waitForAgentMessage(apiClient, session.sessionId, "second edited");
      await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(0);
      await expect(rows).toHaveCount(0);
    } finally {
      await turn.release();
    }
  });

  test("saving the held head after its turn completes resumes Auto-run", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const gateway = watchWs(testPage);
    test.setTimeout(120_000);

    const turn = mockTurnGate(backend.tmpDir, "Queue predecessor complete");
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue edit save dispatch test",
      );
      await session.sendMessage(turn.prompt);
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await waitForComposerQueueMode(testPage);
      const queueIdentity = await apiClient.getQueueSessionIdentity(
        session.taskId,
        session.sessionId,
      );
      await queueMessages(apiClient, session.taskId, session.sessionId, [
        scriptedQueueMessage("edited head dispatched"),
      ]);

      await openQueuePanel(testPage);
      const row = testPage.getByTestId("queue-entry").first();
      const editBtn = row.getByTitle("Edit queued message");
      await expect(editBtn).toBeVisible({ timeout: 10_000 });
      await editBtn.click();
      await test.step("queue editor textarea scrolls when content is long", async () => {
        const textarea = testPage.getByTestId("queue-edit-textarea");
        await expect(textarea).toBeVisible({ timeout: 5_000 });
        // Fill via native setter + React event so the controlled component updates.
        const longText = Array.from(
          { length: 30 },
          (_, i) => `Line ${i + 1} of scroll test content`,
        ).join("\n");
        await textarea.evaluate((el: HTMLTextAreaElement, text: string) => {
          const setter = Object.getOwnPropertyDescriptor(
            HTMLTextAreaElement.prototype,
            "value",
          )!.set!;
          setter.call(el, text);
          el.dispatchEvent(new Event("input", { bubbles: true }));
          el.dispatchEvent(new Event("change", { bubbles: true }));
        }, longText);

        // Verify the textarea has a constrained max-height and is scrollable.
        // The auto-grow effect re-measures after React commits the new value, so
        // poll the metrics rather than sampling them once behind a fixed settle.
        await expect
          .poll(
            async () =>
              textarea.evaluate((el: HTMLTextAreaElement) => ({
                scrollable: el.scrollHeight > el.clientHeight,
                maxHeight: getComputedStyle(el).maxHeight,
                overflowY: getComputedStyle(el).overflowY,
              })),
            { timeout: 5_000 },
          )
          .toEqual({ scrollable: true, maxHeight: "200px", overflowY: "auto" });
      });
      await testPage
        .getByTestId("queue-edit-textarea")
        .fill(scriptedQueueMessage("edited head dispatched after save"));

      await turn.release();
      await waitForAgentMessage(apiClient, session.sessionId, "Queue predecessor complete");
      await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(1);

      const saveResponse = gateway.waitForResponse("message.queue.update");
      await testPage.getByRole("button", { name: "Save", exact: true }).click();
      await saveResponse;
      await waitForAgentMessage(apiClient, session.sessionId, "edited head dispatched after save");
      await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(0);
      await expect(testPage.getByTestId("queue-entry")).toHaveCount(0);
    } finally {
      await turn.release();
    }
  });

  test("queue editor reconciles after switching sessions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const replacementTask = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Queue editor replacement B",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!replacementTask.session_id) {
      throw new Error("replacement task did not have a primary session");
    }
    await waitForSessionDone(
      apiClient,
      replacementTask.id,
      replacementTask.session_id,
      "replacement task should finish its seed turn",
    );

    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Queue editor replacement A",
    );
    await session.sendMessage("/sleep 30s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await waitForComposerQueueMode(testPage);
    await queueMessages(apiClient, session.taskId, session.sessionId, [
      scriptedQueueMessage("replacement first"),
      scriptedQueueMessage("replacement second"),
    ]);

    await openQueuePanel(testPage);
    const rows = testPage.getByTestId("queue-entry");
    await expect(rows).toHaveCount(2, { timeout: 10_000 });
    await rows.nth(1).getByTestId("queue-entry-edit").click();
    await expect(testPage.getByTestId("queue-edit-textarea")).toBeVisible();

    await session.clickTaskInSidebar("Queue editor replacement B");
    await expect(testPage).toHaveURL(new RegExp(`/t/${replacementTask.id}$`), {
      timeout: 15_000,
    });
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    await session.clickTaskInSidebar("Queue editor replacement A");
    await expect(testPage).toHaveURL(new RegExp(`/t/${session.taskId}$`), {
      timeout: 15_000,
    });
    await session.waitForLoad();
    await openQueuePanel(testPage);
    const remountedRows = testPage.getByTestId("queue-entry");
    await expect(remountedRows).toHaveCount(2, { timeout: 10_000 });
    await remountedRows.nth(1).getByTestId("queue-entry-edit").click();
    await testPage.getByTestId("queue-edit-textarea").fill("replacement second edited");
    await testPage.getByRole("button", { name: "Save", exact: true }).click();
    await expect(testPage.getByTestId("queue-entry-text").last()).toContainText(
      "replacement second edited",
    );
  });

  test("merges a queued message into the message above it", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const session = await seedTaskAndWaitForIdle(testPage, apiClient, seedData, "Queue merge test");

    // Send a slow command to keep the agent busy while we queue two messages.
    await session.sendMessage("/sleep 10s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await waitForComposerQueueMode(testPage);

    const editor = testPage.locator(".tiptap.ProseMirror").first();
    await typeWhileBusy(testPage, editor, "first message");
    const submitBtn = testPage.getByTestId("submit-message-button");
    await expect(submitBtn).toBeVisible({ timeout: 5_000 });
    await submitBtn.click();

    await typeWhileBusy(testPage, editor, "second message");
    await expect(submitBtn).toBeVisible({ timeout: 5_000 });
    await submitBtn.click();

    // Expand the queue panel; the second row offers the merge control.
    await openQueuePanel(testPage);
    const mergeButtons = testPage.getByTestId("queue-entry-merge");
    await expect(mergeButtons).toHaveCount(1, { timeout: 5_000 });
    await mergeButtons.click();

    // After the merge the queue holds a single entry whose text contains both
    // messages, and the panel header reflects one queued message.
    const entries = testPage.getByTestId("queue-entry-text");
    await expect(entries).toHaveCount(1, { timeout: 5_000 });
    await expect(entries.first()).toContainText("first message");
    await expect(entries.first()).toContainText("second message");
    await expect(testPage.getByTestId("queued-ghost-list")).toContainText(/1 of 10/);
  });

  test("queue message with plan mode enabled via submit button", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(90_000);
    const completion = "Plan-mode predecessor complete";
    const turn = mockTurnGate(backend.tmpDir, completion);
    try {
      const session = await seedTaskAndWaitForIdle(
        testPage,
        apiClient,
        seedData,
        "Queue plan mode test",
      );

      // Enable plan mode.
      await session.togglePlanMode();

      // Keep a real agent turn running while the message is queued.
      await session.sendMessage(turn.prompt);
      await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
      await waitForComposerQueueMode(testPage);

      // In plan mode with no typed text, only the cancel button should be visible.
      // The auto-added plan context should NOT cause the send button to appear.
      const submitBtn = testPage.getByTestId("submit-message-button");
      await expect(submitBtn).not.toBeVisible();
      await expect(testPage.getByTestId("cancel-agent-button")).toBeVisible();

      // Type a message while agent is busy — send button should appear.
      const editor = testPage.locator(".tiptap.ProseMirror").first();
      const marker = "plan-mode queued response";
      await typeWhileBusy(testPage, editor, `e2e:message("${marker}")`);
      await expect(submitBtn).toBeVisible({ timeout: 5_000 });

      // Click the submit button to queue the message.
      await submitBtn.click();

      // Expand the chip first; the panel is collapsed by default.
      await openQueuePanel(testPage);

      // Verify the queued ghost list shows clean text (no system tags).
      const queueIndicator = testPage.getByTestId("queued-ghost-list");
      await expect(queueIndicator).toBeVisible({ timeout: 10_000 });
      await expect(queueIndicator).not.toContainText("kandev-system");
      await expect(session.activeChat().getByTestId("plan-mode-toggle-button")).toHaveAttribute(
        "data-plan-enabled",
        "true",
      );

      await turn.release();
      await expect(
        session.chat
          .locator("[data-agent-message-body][data-message-id]")
          .filter({ hasText: completion }),
      ).toHaveCount(1, { timeout: 30_000 });
      // Require the queued payload to execute with plan mode still enabled.
      await expectSeparateTurnsInOrder(session.chat, [marker]);
      await expect(session.planModeInput()).toBeVisible({ timeout: 30_000 });
    } finally {
      await turn.release();
    }
  });
});

// ---------------------------------------------------------------------------
// Queue affordance — chip & panel behavior
// ---------------------------------------------------------------------------

test.describe("Queue affordance", () => {
  test.describe.configure({ retries: 1 });

  test("clear-all from the panel empties the queue and hides the chip", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Queue clear-all test",
    );

    await session.sendMessage("/sleep 10s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await waitForComposerQueueMode(testPage);

    const editor = testPage.locator(".tiptap.ProseMirror").first();
    await typeWhileBusy(testPage, editor, "to be cleared");
    const submitBtn = testPage.getByTestId("submit-message-button");
    await expect(submitBtn).toBeVisible({ timeout: 5_000 });
    await submitBtn.click();

    await openQueuePanel(testPage);
    await testPage.getByTestId("queue-clear-all").click();

    // Panel and chip both disappear once the queue is empty.
    await expect(testPage.getByTestId("queued-ghost-list")).not.toBeVisible({ timeout: 5_000 });
    await expect(testPage.getByTestId("queue-chip")).not.toBeVisible({ timeout: 5_000 });
  });
});

async function readQueuePreviewMetricsWithoutDisclosure(
  preview: Locator,
): Promise<{ clientHeight: number; scrollHeight: number }> {
  return preview.evaluate((element) => {
    const disclosure = element
      .closest('[data-testid="queue-entry"]')
      ?.querySelector<HTMLElement>('[data-testid="queue-entry-expand"]');
    const previousDisplay = disclosure?.style.display;
    try {
      if (disclosure) disclosure.style.display = "none";
      return {
        clientHeight: element.clientHeight,
        scrollHeight: element.scrollHeight,
      };
    } finally {
      if (disclosure) disclosure.style.display = previousDisplay ?? "";
    }
  });
}

test.describe("Queued row controls", () => {
  test.describe.configure({ timeout: 120_000 });

  // @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.9
  // @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.10
  test("adapts queued row controls to rendered overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = "adaptive-width-probe ".repeat(12).trim();
    await testPage.setViewportSize({ width: 1280, height: 900 });
    const { session, taskId, sessionId } = await seedRunningGeneratingSession(
      testPage,
      apiClient,
      seedData,
      "Adaptive queued row controls",
      { sleepSeconds: 60 },
    );
    await testPage.getByRole("button", { name: "Collapse sidebar" }).click();
    await expect(testPage.getByTestId("app-sidebar")).toHaveAttribute("data-collapsed", "true");
    const chatMaximize = testPage
      .locator(
        '.dv-groupview:has([data-testid^="session-tab-"]) .dv-tabs-and-actions-container [data-testid="dockview-maximize-btn"]',
      )
      .first();
    await expect(chatMaximize).toBeVisible();
    await chatMaximize.click();
    const identity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
    const autoRunResponse = await apiClient.setQueueAutoRun(identity, false);
    expect(autoRunResponse).toMatchObject({ session_id: sessionId, auto_run: false });
    await waitForComposerQueueMode(testPage);
    await apiClient.queueMessage(identity, fixture);
    await expect
      .poll(() => apiClient.getQueueStatus(identity))
      .toMatchObject({ count: 1, auto_run: false });

    const chat = session.activeChat();
    await chat.getByTestId("queue-chip").click();
    const panel = chat.getByTestId("queued-ghost-list");
    const row = panel.getByTestId("queue-entry").filter({ hasText: fixture });
    const preview = row.getByTestId("queue-entry-text");
    const actions = row.getByTestId("queue-entry-actions");
    const remove = row.getByTestId("queue-entry-remove");
    await expect(row).toBeVisible();
    await expect
      .poll(async () => {
        const metrics = await readQueuePreviewMetricsWithoutDisclosure(preview);
        return metrics.scrollHeight === metrics.clientHeight;
      })
      .toBe(true);
    await expect(row.getByTestId("queue-entry-expand")).toHaveCount(0);

    await testPage.setViewportSize({ width: 800, height: 900 });
    await expect
      .poll(async () => {
        const metrics = await readQueuePreviewMetricsWithoutDisclosure(preview);
        return metrics.scrollHeight > metrics.clientHeight;
      })
      .toBe(true);
    const expand = row.getByTestId("queue-entry-expand");
    await expect(expand).toBeVisible();

    await testPage.mouse.move(0, 0);
    await expect(actions).toHaveCSS("opacity", "0");
    await row.hover();
    await expect(actions).toHaveCSS("opacity", "1");
    expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
    await expect(remove).toHaveAttribute("title", "Remove queued message");
    await expect(
      row.getByRole("button", { name: "Remove queued message", exact: true }),
    ).toHaveCount(1);
    await expect(remove.locator("svg")).toHaveClass(/tabler-icon-trash/);
    const order = await actions.evaluate((container) => {
      const direct = [...container.children] as HTMLElement[];
      const disclosure = direct.find((element) => element.dataset.testid === "queue-entry-expand");
      const terminal = direct.at(-1);
      return {
        adjacent: disclosure?.nextElementSibling === terminal,
        terminalTestId: (terminal as HTMLElement | undefined)?.dataset.testid,
      };
    });
    expect(order).toEqual({ adjacent: true, terminalTestId: "queue-entry-remove" });

    const colors = await remove.evaluate((button) => {
      const muted = document.createElement("span");
      muted.className = "text-muted-foreground";
      const destructive = document.createElement("span");
      destructive.className = "text-destructive";
      button.parentElement?.append(muted, destructive);
      const values = {
        muted: getComputedStyle(muted).color,
        destructive: getComputedStyle(destructive).color,
      };
      muted.remove();
      destructive.remove();
      return values;
    });
    await expect(remove).toHaveCSS("color", colors.muted);
    await remove.hover();
    await expect(remove).toHaveCSS("color", colors.destructive);

    await testPage.setViewportSize({ width: 1280, height: 900 });
    await expect
      .poll(async () => {
        const metrics = await readQueuePreviewMetricsWithoutDisclosure(preview);
        return metrics.scrollHeight === metrics.clientHeight;
      })
      .toBe(true);
    await expect(row.getByTestId("queue-entry-expand")).toHaveCount(0);

    await remove.click();
    await expect(row).toHaveCount(0);
  });
});
