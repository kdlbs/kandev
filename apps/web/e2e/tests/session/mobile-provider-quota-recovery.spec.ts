import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
// Filename starts with "mobile-" so this runs on the mobile-chrome project.
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { refuseRecoveryWithGuard } from "../../helpers/session-error-recovery-ui";
import {
  createOtherProfile,
  LONG_PROVIDER_DIAGNOSTIC,
  PROVIDER_MESSAGE,
  seedResumedUsageLimitSession,
  seedUsageLimitSession,
} from "../../helpers/usage-limit";
import { SessionPage } from "../../pages/session-page";
import { openRecoveryTechnicalDetails } from "../../helpers/recovery-notice";
import {
  waitForAgentResponseAfter,
  waitForUserContinueMessages,
} from "../../helpers/acp-prompt-error-continuity";
import { waitForSessionDone } from "../../helpers/session";

async function seedProviderQuotaRecovery(apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTask(seedData.workspaceId, "Mobile OpenCode quota recovery", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "FAILED",
    completedAt: "2026-08-02T15:15:44Z",
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: "OpenCode stopped responding after the provider rejected the stream.",
    metadata: {
      recovery_actions: true,
      failure_kind: "provider_quota_limited",
      provider_name: "OpenCode",
      model_id: "kimi-k3",
      reset_at: "2026-08-02T16:30:00Z",
      error_output: "5-hour usage limit reached. Resets in 4hr 19min.",
      actions: [
        {
          type: "archive_task",
          label: "Archive task",
          test_id: "provider-quota-archive-button",
        },
        {
          type: "delete_task",
          label: "Delete task",
          test_id: "provider-quota-delete-button",
          variant: "destructive",
        },
      ],
    },
  });
  return task;
}

test("keeps OpenCode quota recovery touch-safe on mobile", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  const task = await seedProviderQuotaRecovery(apiClient, seedData);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const recovery = session.activeChat().getByTestId("session-recovery-card");
  await expect(recovery).toBeVisible();
  await expect(
    recovery.getByRole("heading", { name: "OpenCode usage limit reached" }),
  ).toBeVisible();
  await expect(recovery.getByTestId("quota-reset")).toHaveText("The limit should have reset.");

  const technicalOutput = recovery.locator("pre");
  await expect(technicalOutput).toHaveCount(0);
  await openRecoveryTechnicalDetails(testPage, recovery);
  await expect(technicalOutput).toBeVisible();
  await expect(recovery).toContainText("kimi-k3");
  await expect(technicalOutput).toContainText("5-hour usage limit reached");
  await expect(technicalOutput).not.toContainText("https://opencode.ai");
  await expect(technicalOutput).not.toContainText("wrk_");
  await expect(technicalOutput).not.toContainText("ses_");

  await expect(recovery.getByTestId("provider-quota-archive-button")).toHaveCount(0);
  await expect(recovery.getByTestId("provider-quota-delete-button")).toHaveCount(0);

  await openPhoneTaskSwitcher(testPage);
  const menuScope = testPage.getByRole("dialog", { name: "Tasks" });
  const taskRow = menuScope
    .getByTestId("sidebar-task-item")
    .filter({ hasText: "OpenCode quota recovery" });
  await taskRow.getByRole("button", { name: "Task actions" }).click();
  await expect(
    testPage
      .getByTestId("sidebar-task-action-sheet")
      .getByRole("button", { name: "Archive", exact: true }),
  ).toBeVisible();
  await expect(
    testPage
      .getByTestId("sidebar-task-action-sheet")
      .getByRole("button", { name: "Delete", exact: true }),
  ).toBeVisible();
  await testPage.keyboard.press("Escape");
  await taskRow.tap();
  await expect(menuScope).not.toBeVisible();
  await assertNoDocumentHorizontalOverflow(testPage, "mobile provider quota recovery");
  await testPage.screenshot({
    path: testInfo.outputPath("provider-quota-recovery-mobile.png"),
    fullPage: true,
  });
  await prCapture.screenshot("provider-quota-recovery-mobile", {
    caption: "OpenCode quota recovery remains touch-safe on mobile",
    fullPage: true,
  });
});

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.13
test("offers another agent from the phone usage limit bar", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const other = await createOtherProfile(apiClient);
  const { task } = await seedUsageLimitSession(apiClient, seedData, 130);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const bar = session.activeChat().getByTestId("provider-quota-bar");
  const resume = bar.getByTestId("recovery-resume-button");
  const useAnother = bar.getByTestId("quota-use-another-agent");
  const more = bar.getByRole("button", { name: "More actions" });
  await expect(resume).toBeVisible();
  const [text, first, second, third] = await Promise.all(
    [bar.getByTestId("quota-reset"), resume, useAnother, more].map((item) => item.boundingBox()),
  );
  for (const box of [first, second, third]) expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(first!.y).toBeGreaterThanOrEqual(text!.y + text!.height);
  expect(Math.abs(first!.y - second!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(first!.width - second!.width)).toBeLessThanOrEqual(2);
  await testPage.screenshot({ path: testInfo.outputPath("quota-bar-phone.png") });

  await useAnother.tap();
  const profile = session.handoffProfileItem(other.id);
  await expect(profile).toBeVisible();
  // The menu scales up while it opens.
  await expect
    .poll(async () => (await profile.boundingBox())?.height ?? 0)
    .toBeGreaterThanOrEqual(44);
  await profile.tap();
  await expect(session.handoffDialog()).toContainText("Another Agent");
  await assertNoDocumentHorizontalOverflow(testPage, "mobile usage limit bar");
});

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.15
test("keeps the phone bar in place after a failed resume", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const { task, sessionId } = await seedUsageLimitSession(apiClient, seedData, -5);
  await refuseRecoveryWithGuard(testPage, sessionId, ["executor_plugin_unavailable"]);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const bar = session.activeChat().getByTestId("provider-quota-bar");
  const resume = bar.getByTestId("recovery-resume-button");
  await expect(resume).toBeEnabled();
  const before = await bar.boundingBox();
  await resume.tap();
  await expect(bar.getByTestId("session-recovery-error")).toBeVisible();
  await expect(resume).toHaveText("Try again");
  expect((await bar.boundingBox())!.height).toBeCloseTo(before!.height, 0);
  expect((await resume.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await testPage.screenshot({ path: testInfo.outputPath("quota-failed-phone.png") });
  await assertNoDocumentHorizontalOverflow(testPage, "mobile failed resume bar");
});

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16
// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17
test("phone: usage-limit history explains and continues the unfinished turn", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { task, sessionId } = await seedResumedUsageLimitSession(apiClient, seedData);
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForDirectInput();

  const row = session.activeChat().getByTestId("session-recovery-history");
  await expect(row).toHaveCount(1);
  await expect(row).toHaveAttribute("data-row-kind", "usage-limit");
  await expect(row.getByTestId("usage-limit-history-sentence")).toHaveText(
    "Claude usage limit reached. The turn did not finish.",
  );
  await expect(row).not.toContainText("ACP v2 agent reported a foreground error");
  await expect(row.getByTestId("session-recovery-resolved")).toHaveCount(0);
  await expect(row.getByTestId("session-recovery-dismissed")).toHaveCount(0);
  await expect(row.getByTestId("usage-limit-history-details")).toHaveCount(0);
  await expect(row.getByTestId("turn-error-dismiss-button")).toHaveCount(0);

  const detailsToggle = row.getByTestId("usage-limit-history-details-summary");
  const continueButton = row.getByTestId("turn-error-continue-button");
  const toggleBox = await detailsToggle.boundingBox();
  const continueBox = await continueButton.boundingBox();
  expect(toggleBox?.height ?? 0).toBeGreaterThanOrEqual(44);
  expect(continueBox?.height ?? 0).toBeGreaterThanOrEqual(44);
  await expect(continueButton).toBeVisible();
  await expect(continueButton).toBeInViewport();
  const sentenceBox = await row.getByTestId("usage-limit-history-sentence").boundingBox();
  if (!sentenceBox || !toggleBox || !continueBox) throw new Error("usage-limit row has no layout");
  expect(toggleBox.y, "controls sit below the sentence").toBeGreaterThanOrEqual(
    sentenceBox.y + sentenceBox.height - 1,
  );
  expect(Math.abs(toggleBox.x - sentenceBox.x), "controls align with the text").toBeLessThan(2);
  expect(Math.abs(toggleBox.y - continueBox.y), "controls share one line").toBeLessThan(2);
  expect(continueBox.x).toBeGreaterThan(toggleBox.x + toggleBox.width);
  await detailsToggle.tap();
  const details = row.getByTestId("usage-limit-history-details");
  await expect(details).toContainText(PROVIDER_MESSAGE);
  await expect(details).toContainText(LONG_PROVIDER_DIAGNOSTIC);
  await expect(details).toContainText("Model: sonnet");
  await expect(details).toContainText("Attempt: resume-1");
  await expect(details).toContainText("Execution: 00000000-0000-4000-8000-000000000001");
  const [chatBox, detailsBox] = await Promise.all([
    session.activeChat().boundingBox(),
    details.boundingBox(),
  ]);
  expect(chatBox).not.toBeNull();
  expect(detailsBox).not.toBeNull();
  if (!chatBox || !detailsBox) throw new Error("usage-limit details are missing layout bounds");
  expect(detailsBox.x, "phone details left edge stays inside chat").toBeGreaterThanOrEqual(
    chatBox.x - 1,
  );
  expect(
    detailsBox.x + detailsBox.width,
    "phone details right edge stays inside chat",
  ).toBeLessThanOrEqual(chatBox.x + chatBox.width + 1);
  await assertNoDocumentHorizontalOverflow(testPage, "phone usage-limit history details");
  await row.scrollIntoViewIfNeeded();
  await prCapture.screenshot("usage-limit-history-row-phone-details", {
    caption: "Expanded provider details wrap within the phone chat viewport.",
  });
  await detailsToggle.tap();
  await expect(row.getByTestId("usage-limit-history-details")).toHaveCount(0);
  await prCapture.screenshot("usage-limit-history-row-phone", {
    caption: "The usage-limit row wraps safely on a phone with Continue available.",
  });

  const editor = await session.fillMessage("keep this unsent draft");
  await continueButton.tap();
  const continued = await waitForUserContinueMessages(apiClient, sessionId);
  expect(continued).toHaveLength(1);
  if (!continued[0].created_at) throw new Error("continued prompt has no creation time");
  await waitForAgentResponseAfter(apiClient, sessionId, continued[0].created_at);
  await waitForSessionDone(
    apiClient,
    task.id,
    sessionId,
    "waiting for the continued mock-agent turn",
  );
  await expect(continueButton).toHaveCount(0);
  await expect(editor).toHaveText("keep this unsent draft");
  await assertNoDocumentHorizontalOverflow(testPage, "phone usage-limit history continuation");
  await prCapture.screenshot("usage-limit-history-row-phone-after-continue", {
    caption: "The phone transcript keeps the usage-limit row after Continue was sent.",
  });

  await testPage.reload();
  await session.waitForLoad();
  const reloadedRow = session.activeChat().getByTestId("session-recovery-history");
  await expect(reloadedRow).toHaveCount(1);
  await expect(reloadedRow.getByTestId("usage-limit-history-details")).toHaveCount(0);
  await expect(reloadedRow.getByTestId("turn-error-continue-button")).toHaveCount(0);
  await expect(session.activeChat().getByText("continue", { exact: true })).toBeVisible();
  const { messages } = await apiClient.listSessionMessages(sessionId);
  expect(
    messages.filter((message) => message.author_type === "user" && message.content === "continue"),
  ).toHaveLength(1);
  await assertNoDocumentHorizontalOverflow(testPage, "reloaded phone usage-limit row");
});
