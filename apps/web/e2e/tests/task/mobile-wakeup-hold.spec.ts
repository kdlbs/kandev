import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  cancelWithoutJobs,
  exerciseLastJob,
  cleanupWakeupHoldFixture,
  createWakeupHoldFixture,
  createWakeupHoldSignalFiles,
  expectWakeupHoldState,
  fillWakeupHoldDraft,
  openWakeupHoldFixture,
  releaseWakeupHoldFixture,
  waitForWakeupHoldFixture,
  waitForWakeupHoldPromptDone,
  WAKEUP_HOLD_DRAFT,
} from "./wakeup-hold-helpers";

async function expectTouchTarget(locator: Locator) {
  const box = await locator.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(box!.width).toBeGreaterThanOrEqual(44);
}

async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

test.describe("Wakeup hold controls on a phone", () => {
  test("Stop, blocked Resume, and Allow wakeups preserve the draft and fit touch targets", async ({
    apiClient,
    backend,
    seedData,
    testPage,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    const blockedFiles = createWakeupHoldSignalFiles(
      backend,
      `phone-blocked-${Date.now()}-${testInfo.workerIndex}`,
    );
    const blockedFixture = await createWakeupHoldFixture(
      apiClient,
      seedData,
      blockedFiles.signalFile,
      "Phone wakeup hold",
    );
    try {
      let session = await openWakeupHoldFixture(testPage, blockedFixture);
      await fillWakeupHoldDraft(session);
      await cancelWithoutJobs(testPage, apiClient, blockedFixture.sessionId, session, true);
      await waitForWakeupHoldPromptDone(blockedFixture);
      await expect(session.activeChat()).toContainText("Turn cancelled by user");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await expectNoHorizontalOverflow(testPage);
      const turnsAtStop = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      const turnIDsAtStop = turnsAtStop.map((turn) => turn.id);
      const turnsBeforeBlockedWakeup = turnsAtStop.length;
      await prCapture.screenshot("held-phone", {
        caption: "Phone keeps the draft without a paused control when no jobs run",
      });

      await releaseWakeupHoldFixture(blockedFixture, "finish");
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "blocked");
      await waitForWakeupHoldFixture(blockedFixture);
      await expect(session.activeChat()).not.toContainText(
        "The unreported shell finished and I woke up.",
      );
      const blockedMessages = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      expect(
        blockedMessages.some(
          (message) => message.content === "The unreported shell finished and I woke up.",
        ),
      ).toBe(false);
      expect((await apiClient.listSessionTurns(blockedFixture.sessionId)).turns).toHaveLength(
        turnsBeforeBlockedWakeup,
      );
      const notice = testPage.getByTestId("wakeup-hold-blocked");
      await expect(notice).toBeVisible();
      await testPage.getByTestId("wakeup-hold-details-trigger").tap();
      const details = testPage.getByTestId("blocked-wakeup-details");
      await expect(details).toContainText("Kandev could not identify the job.");
      await expect(details).toContainText("Follow up after shell exit");
      await prCapture.screenshot("notice-details-phone", {
        caption: "Stopped-agent details preserve the job and tool information",
      });
      await testPage.keyboard.press("Escape");
      await expect(details).not.toBeVisible();
      const resume = testPage.getByTestId("resume-agent-button");
      await expectTouchTarget(resume);
      await expectTouchTarget(testPage.getByTestId("wakeup-hold-dismiss"));
      await expectTouchTarget(testPage.getByTestId("wakeup-hold-details-trigger"));
      await expectNoHorizontalOverflow(testPage);
      await prCapture.screenshot("blocked-phone", {
        caption: "Phone alert keeps Resume agent visible after an unreported shell wake",
      });

      await testPage.reload();
      session = await openWakeupHoldFixture(testPage, blockedFixture, false);
      await expect
        .poll(async () => (await apiClient.getTaskSession(blockedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      await expect(testPage.getByTestId("wakeup-hold-blocked")).toBeVisible();
      await expect(session.activeChat()).toContainText("Turn cancelled by user");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await expect(session.activeChat()).not.toContainText(
        "The unreported shell finished and I woke up.",
      );
      const reloadedMessages = (await apiClient.listSessionMessages(blockedFixture.sessionId))
        .messages;
      expect(
        reloadedMessages.some(
          (message) => message.content === "The unreported shell finished and I woke up.",
        ),
      ).toBe(false);
      expect((await apiClient.listSessionTurns(blockedFixture.sessionId)).turns).toHaveLength(
        turnsBeforeBlockedWakeup,
      );
      const turnsBeforeResume = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(turnsBeforeResume.map((turn) => turn.id)).toEqual(
        turnIDsAtStop,
        "no turn should be added between the visible cancellation message and Resume",
      );
      await testPage.getByTestId("wakeup-hold-dismiss").tap();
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
      await prCapture.screenshot("notice-dismissed-phone", {
        caption: "Dismissed notice keeps stopped-agent recovery available",
      });
      await stopped.tap();
      await testPage.getByTestId("resume-agent-button").tap();
      await expect
        .poll(async () => {
          const { messages } = await apiClient.listSessionMessages(blockedFixture.sessionId);
          return messages.filter((message) => message.metadata?.wakeup_hold_revision).length;
        })
        .toBe(1);
      await expectWakeupHoldState(apiClient, blockedFixture.sessionId, "none");
      await expect(session.activeChat()).toContainText(
        "Kandev blocked an agent wakeup after Stop.",
      );
      await expect
        .poll(async () => (await apiClient.getTaskSession(blockedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      const { messages } = await apiClient.listSessionMessages(blockedFixture.sessionId);
      expect(messages.filter((message) => message.metadata?.wakeup_hold_revision)).toHaveLength(1);
      const resumedTurns = (await apiClient.listSessionTurns(blockedFixture.sessionId)).turns;
      expect(resumedTurns.filter((turn) => turn.metadata?.lifecycle_only !== true)).toHaveLength(
        turnsBeforeResume.filter((turn) => turn.metadata?.lifecycle_only !== true).length + 1,
      );
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      await expectNoHorizontalOverflow(testPage);
    } finally {
      await cleanupWakeupHoldFixture(blockedFixture);
    }

    const allowedFiles = createWakeupHoldSignalFiles(
      backend,
      `phone-allowed-${Date.now()}-${testInfo.workerIndex}`,
    );
    const allowedFixture = await createWakeupHoldFixture(
      apiClient,
      seedData,
      allowedFiles.signalFile,
      "Phone allow wakeups",
    );
    try {
      const session = await openWakeupHoldFixture(testPage, allowedFixture);
      await fillWakeupHoldDraft(session);
      await exerciseLastJob(testPage, apiClient, allowedFixture.sessionId, session, {
        capture: prCapture,
        phone: true,
      });
      const held = testPage.getByTestId("wakeup-hold-held");
      await expectTouchTarget(held);
      await expectNoHorizontalOverflow(testPage);
      await expect(held).toBeVisible();
      await testPage.screenshot({ path: testInfo.outputPath("phone-row.png") });
      await held.tap();
      const drawer = testPage.getByTestId("wakeup-hold-drawer");
      await expect(drawer).toContainText("Background jobs keep running");
      await waitForFiniteAnimations(drawer);
      await expectNoHorizontalOverflow(testPage);
      await testPage.screenshot({ path: testInfo.outputPath("phone.png") });
      const allow = drawer.getByTestId("allow-wakeups-button");
      await expectTouchTarget(allow);
      await allow.tap();
      await expectWakeupHoldState(apiClient, allowedFixture.sessionId, "none");
      await expect(held).toHaveCount(0);
      await expect(drawer).toHaveCount(0);
      // The page must accept touches again once the drawer is gone.
      await session.activeChat().locator(".tiptap.ProseMirror").tap();
      await releaseWakeupHoldFixture(allowedFixture, "finish");
      await expect(session.activeChat()).toContainText(
        "The unreported shell finished and I woke up.",
        { timeout: 30_000 },
      );
      await expect
        .poll(async () => (await apiClient.getTaskSession(allowedFixture.sessionId)).session.state)
        .toBe("WAITING_FOR_INPUT");
      await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(
        WAKEUP_HOLD_DRAFT,
      );
      const { messages } = await apiClient.listSessionMessages(allowedFixture.sessionId);
      expect(messages.filter((message) => message.metadata?.wakeup_hold_revision)).toHaveLength(0);
      await expectNoHorizontalOverflow(testPage);
      await waitForWakeupHoldFixture(allowedFixture);
    } finally {
      await cleanupWakeupHoldFixture(allowedFixture);
    }
  });
});
