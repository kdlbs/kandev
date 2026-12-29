import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { watchWs } from "../../helpers/causal-waits";
import {
  cancelWithoutJobs,
  exerciseLastJob,
  cleanupWakeupHoldFixture,
  createWakeupHoldFixture,
  createWakeupHoldSignalFiles,
  expectWakeupHoldState,
  fillWakeupHoldDraft,
  openWakeupHoldFixture,
  recordHoldJob,
  releaseWakeupHoldFixture,
  waitForWakeupHoldPromptDone,
  waitForWakeupHoldFixture,
  WAKEUP_HOLD_DRAFT,
} from "./wakeup-hold-helpers";

test.describe("Wakeup hold controls", () => {
  test("failed hold action keeps the held control visible and offers a retry", async ({
    apiClient,
    backend,
    seedData,
    testPage,
    prCapture,
  }, testInfo) => {
    test.setTimeout(120_000);
    const files = createWakeupHoldSignalFiles(
      backend,
      `desktop-action-failure-${Date.now()}-${testInfo.workerIndex}`,
    );
    const fixture = await createWakeupHoldFixture(
      apiClient,
      seedData,
      files.signalFile,
      "Desktop wakeup hold action failure",
    );
    let interceptedActions = 0;

    await testPage.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
      const server = socket.connectToServer();
      socket.onMessage((message) => {
        if (typeof message === "string") {
          const request = JSON.parse(message) as {
            id?: unknown;
            type?: unknown;
            action?: unknown;
            payload?: { session_id?: unknown; run_id?: unknown };
          };
          if (
            request.type === "request" &&
            request.action === "session.background_work.action" &&
            request.payload?.session_id === fixture.sessionId
          ) {
            interceptedActions += 1;
            socket.send(
              JSON.stringify({
                id: request.id,
                type: "response",
                action: request.action,
                payload: {
                  success: false,
                  work_id: fixture.sessionId,
                  run_id: request.payload.run_id,
                  action: "wakeups",
                },
              }),
            );
            return;
          }
        }
        server.send(message);
      });
      server.onMessage((message) => socket.send(message));
    });

    try {
      const session = await openWakeupHoldFixture(testPage, fixture);
      await recordHoldJob(apiClient, fixture.sessionId, "retry");
      await session.cancelAgentButton().click();
      await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
      await waitForWakeupHoldPromptDone(fixture);

      await testPage.getByTestId("wakeup-hold-held").click();
      await testPage.getByTestId("allow-wakeups-button").click();
      await expect(testPage.getByRole("alert")).toContainText("Change unconfirmed. Try again.");
      await expect(testPage.getByTestId("wakeup-hold-held")).toBeVisible();
      expect(interceptedActions).toBe(1);
      await prCapture.screenshot("failed-desktop", {
        caption: "Desktop keeps the held state visible and explains that Allow was unconfirmed",
      });
    } finally {
      await cleanupWakeupHoldFixture(fixture);
    }
  });

  test("Stop blocks an unreported shell wake, Resume sends one message, and Allow releases the hold", async ({
    apiClient,
    backend,
    seedData,
    testPage,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    const blockedFiles = createWakeupHoldSignalFiles(
      backend,
      `desktop-blocked-${Date.now()}-${testInfo.workerIndex}`,
    );
    const blockedFixture = await createWakeupHoldFixture(
      apiClient,
      seedData,
      blockedFiles.signalFile,
      "Desktop wakeup hold",
    );
    try {
      const ws = watchWs(testPage);
      let session = await openWakeupHoldFixture(testPage, blockedFixture);
      await fillWakeupHoldDraft(session);
      await cancelWithoutJobs(testPage, apiClient, blockedFixture.sessionId, session);
      await waitForWakeupHoldPromptDone(blockedFixture);
      await expect(session.activeChat()).toContainText("Turn cancelled by user");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await expect
        .poll(async () => {
          const { messages } = await apiClient.listSessionMessages(blockedFixture.sessionId);
          return messages.some((message) => message.content === "Turn cancelled by user");
        })
        .toBe(true);
      const turnsAtStop = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      const turnIDsAtStop = turnsAtStop.map((turn) => turn.id);
      const turnsBeforeBlockedWakeup = turnsAtStop.length;
      await prCapture.screenshot("held-desktop", {
        caption: "Desktop composer retains its draft while wakeups are paused",
      });

      await releaseWakeupHoldFixture(blockedFixture, "finish");
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "blocked");
      await waitForWakeupHoldFixture(blockedFixture);
      await expect(session.activeChat()).not.toContainText(
        "The unreported shell finished and I woke up.",
      );
      const blockedMessages = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      const blockedTurns = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(
        blockedMessages.some(
          (message) => message.content === "The unreported shell finished and I woke up.",
        ),
        `blocked wakeup unexpectedly changed conversation state: ${JSON.stringify({
          turns: blockedTurns,
          messages: blockedMessages.map(({ id, turn_id, type, content, metadata }) => ({
            id,
            turn_id,
            type,
            content,
            metadata,
          })),
        })}`,
      ).toBe(false);
      expect(blockedTurns).toHaveLength(
        turnsBeforeBlockedWakeup,
        `blocked wakeup unexpectedly changed conversation state: ${JSON.stringify({
          turns: blockedTurns,
          messages: blockedMessages.map(({ id, turn_id, type, content, metadata }) => ({
            id,
            turn_id,
            type,
            content,
            metadata,
          })),
        })}`,
      );
      const notice = testPage.getByTestId("wakeup-hold-blocked");
      await expect(notice).toBeVisible();
      const initialBox = (await notice.boundingBox())!;
      const barBox = (await testPage.getByTestId("chat-status-bar").boundingBox())!;
      expect(initialBox.x).toBeCloseTo(barBox.x, 0);
      expect(initialBox.width).toBeCloseTo(barBox.width, 0);
      const firstJobUpdate = ws.waitForEvent("session.background_work.updated");
      await recordHoldJob(apiClient, blockedFixture.sessionId, "layout");
      await firstJobUpdate;
      await expect(testPage.getByTestId("background-work-chip")).toBeVisible();
      const hydratedBox = (await notice.boundingBox())!;
      expect(hydratedBox.x).toBeCloseTo(initialBox.x, 0);
      expect(hydratedBox.width).toBeCloseTo(initialBox.width, 0);

      await testPage.getByTestId("wakeup-hold-details-trigger").click();
      const details = testPage.getByTestId("blocked-wakeup-details");
      await expect(details).toContainText("Kandev could not identify the job.");
      await expect(details).toContainText("Follow up after shell exit");
      await prCapture.screenshot("notice-details-desktop", {
        caption: "Stopped-agent details preserve the job and tool information",
      });
      await testPage.keyboard.press("Escape");
      await expect(details).not.toBeVisible();
      await prCapture.screenshot("blocked-desktop", {
        caption: "Desktop explains the blocked wakeup and offers Resume agent",
      });

      await testPage.reload();
      session = await openWakeupHoldFixture(testPage, blockedFixture, false);
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "blocked");
      await expect(testPage.getByTestId("wakeup-hold-blocked")).toBeVisible();
      const reloadedBox = (await notice.boundingBox())!;
      expect(reloadedBox.x).toBeCloseTo(initialBox.x, 0);
      expect(reloadedBox.width).toBeCloseTo(initialBox.width, 0);
      const endedJobUpdate = ws.waitForEvent("session.background_work.updated");
      await recordHoldJob(apiClient, blockedFixture.sessionId, "layout", "ended");
      await endedJobUpdate;

      await expect(session.activeChat()).toContainText("Turn cancelled by user");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await expect(session.activeChat()).not.toContainText(
        "The unreported shell finished and I woke up.",
      );
      const reloadedMessages = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      const reloadedTurns = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(
        reloadedMessages.some(
          (message) => message.content === "The unreported shell finished and I woke up.",
        ),
      ).toBe(false);
      expect(reloadedTurns.map((turn) => turn.id)).toEqual(
        turnIDsAtStop,
        `blocked wakeup unexpectedly added a turn: ${JSON.stringify({
          messages: reloadedMessages.map(({ id, turn_id, type, content, metadata }) => ({
            id,
            turn_id,
            type,
            content,
            metadata,
          })),
          turns: reloadedTurns,
          expectedCount: turnsBeforeBlockedWakeup,
        })}`,
      );

      const messagesBeforeResume = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      const turnsBeforeResume = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(turnsBeforeResume.map((turn) => turn.id)).toEqual(
        turnIDsAtStop,
        "no turn should be added between the visible cancellation message and Resume",
      );
      await testPage.getByTestId("wakeup-hold-dismiss").click();
      await expect(notice).toHaveCount(0);
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "blocked");
      await testPage.reload();
      session = await openWakeupHoldFixture(testPage, blockedFixture, false);
      await expect(notice).toHaveCount(0);
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "blocked");
      await expect
        .poll(async () => (await apiClient.getTaskSession(blockedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      const stopped = testPage.getByTestId("wakeup-hold-dismissed");
      await expect(stopped).toBeVisible();
      await prCapture.screenshot("notice-dismissed-desktop", {
        caption: "Dismissed notice keeps stopped-agent recovery available",
      });
      await stopped.click();
      await testPage.getByTestId("resume-agent-button").click();
      await expect
        .poll(async () => {
          const { messages } = await apiClient.listSessionMessages(blockedFixture.sessionId);
          return messages.filter((message) => message.metadata?.wakeup_hold_revision).length;
        })
        .toBe(1);
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "none");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toBeFocused();
      await expect(session.activeChat()).toContainText(
        "Kandev blocked an agent wakeup after Stop.",
      );
      await expect
        .poll(async () => (await apiClient.getTaskSession(blockedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      const messagesAfterResume = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      expect(
        messagesAfterResume.filter((message) => message.metadata?.wakeup_hold_revision),
      ).toHaveLength(1);
      expect(messagesAfterResume.length).toBeGreaterThan(messagesBeforeResume.length);
      const resumedTurns = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(resumedTurns.filter((turn) => turn.metadata?.lifecycle_only !== true)).toHaveLength(
        turnsBeforeResume.filter((turn) => turn.metadata?.lifecycle_only !== true).length + 1,
      );
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
    } finally {
      await cleanupWakeupHoldFixture(blockedFixture);
    }

    const allowedFiles = createWakeupHoldSignalFiles(
      backend,
      `desktop-allowed-${Date.now()}-${testInfo.workerIndex}`,
    );
    const allowedFixture = await createWakeupHoldFixture(
      apiClient,
      seedData,
      allowedFiles.signalFile,
      "Desktop allow wakeups",
    );
    try {
      const session = await openWakeupHoldFixture(testPage, allowedFixture);
      await fillWakeupHoldDraft(session);
      await exerciseLastJob(testPage, apiClient, allowedFixture.sessionId, session, {
        capture: prCapture,
        phone: false,
      });
      const held = testPage.getByTestId("wakeup-hold-held");
      expect((await held.boundingBox())!.height).toBe(24);
      await held.focus();
      await testPage.keyboard.press("Enter");
      const popover = testPage.getByTestId("wakeup-hold-popover");
      await expect(popover).toContainText("Background jobs keep running");
      await waitForFiniteAnimations(popover);
      await testPage.screenshot({ path: testInfo.outputPath("desktop.png") });
      await testPage.emulateMedia({ colorScheme: "dark" });
      await expect(testPage.locator("html")).toHaveClass(/dark/);
      await testPage.screenshot({ path: testInfo.outputPath("dark.png") });
      await testPage.emulateMedia({ colorScheme: "light" });
      await testPage.keyboard.press("Escape");
      await expect(popover).toHaveCount(0);
      await expect(held).toBeFocused();

      await held.click();
      await testPage.getByTestId("allow-wakeups-button").click();
      await expectWakeupHoldState(apiClient, allowedFixture.sessionId, "none");
      await expect(held).toHaveCount(0);
      await expect(popover).toHaveCount(0);
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toBeFocused();
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );

      await releaseWakeupHoldFixture(allowedFixture, "finish");
      await expect(session.activeChat()).toContainText(
        "The unreported shell finished and I woke up.",
        { timeout: 30_000 },
      );
      await expect
        .poll(async () => (await apiClient.getTaskSession(allowedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      const { messages } = await apiClient.listSessionMessages(allowedFixture.sessionId);
      expect(messages.filter((message) => message.metadata?.wakeup_hold_revision)).toHaveLength(0);
      expect((await apiClient.getTaskSession(allowedFixture.sessionId)).session.state).toBe(
        "WAITING_FOR_INPUT",
      );
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await waitForWakeupHoldFixture(allowedFixture);
    } finally {
      await cleanupWakeupHoldFixture(allowedFixture);
    }
  });
});
