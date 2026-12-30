import { test, expect, type Page } from "../../fixtures/test-base";
import type { Locator } from "@playwright/test";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  CODEX_POLICY_WARNING_NOTICE_MISMATCH,
  createCodexPolicyWarningFixture,
  createPromptErrorFixture,
  expectCodexPolicyWarning,
  expectPromptErrorRow,
  GENERIC_PROMPT_ERROR,
  promptEventCount,
  waitForAgentResponseAfter,
  waitForCodexPolicyWarningTurn,
  waitForPromptError,
  waitForUserContinueMessages,
} from "../../helpers/acp-prompt-error-continuity";
import { SessionPage } from "../../pages/session-page";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";

test.setTimeout(300_000);
test.use({ trace: "retain-on-failure" });

function visibleTaskRow(page: Page, title: string) {
  return page
    .locator('[data-testid="sidebar-task-item"]:visible')
    .filter({ hasText: title })
    .first();
}

async function expectMobileBadge(page: Page, title: string, visible: boolean) {
  await openPhoneTaskSwitcher(page);
  const row = visibleTaskRow(page, title);
  await expect(row).toBeVisible();
  const icon = row.getByTestId("task-agent-error-icon");
  if (visible) {
    await expect(icon).toBeVisible({ timeout: 15_000 });
  } else {
    await expect(icon).toHaveCount(0);
  }
  await page.keyboard.press("Escape");
  await expect(row).toBeHidden({ timeout: 10_000 });
}

async function expectQuietRowTouchLayout(row: Locator) {
  const controls = [
    row.getByTestId("turn-error-details-toggle"),
    row.getByTestId("turn-error-continue-button"),
    row.getByTestId("turn-error-dismiss-button"),
  ];
  const boxes = await Promise.all(controls.map((control) => control.boundingBox()));
  expect(boxes.every((box) => box !== null)).toBe(true);
  const measured = boxes as NonNullable<(typeof boxes)[number]>[];
  for (const box of measured) expect(box.height).toBeGreaterThanOrEqual(44);
  // Details sits beside the sentence; Continue and Dismiss share the row below.
  expect(measured[0].y).toBeLessThan(measured[1].y);
  expect(measured[1].x).toBeLessThan(measured[2].x);
  expect(Math.abs(measured[1].y - measured[2].y)).toBeLessThan(4);
}

test("phone: generic prompt error shows one inline error with a usable composer", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createPromptErrorFixture(backend, apiClient, seedData);
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForPromptError(apiClient, fixture.sessionId);

    const row = await expectPromptErrorRow(session);
    await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await session.expectRecoveryActionAbsent("recovery-fresh-button");
    await assertNoDocumentHorizontalOverflow(testPage);

    await expectMobileBadge(testPage, fixture.taskTitle, true);

    await row.getByTestId("turn-error-details-toggle").tap();
    await expect(row.getByTestId("turn-error-details-toggle")).toHaveText("Hide details");
    const details = row.getByTestId("retained-turn-failure-details");
    await expect(details).toContainText("acp_prompt");
    await expect(details).toContainText(GENERIC_PROMPT_ERROR);
    await assertNoDocumentHorizontalOverflow(testPage);

    const dismiss = row.getByTestId("turn-error-dismiss-button");
    await expect(dismiss).toBeVisible();
    const box = await dismiss.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    await dismiss.tap();
    await expect(dismiss).toHaveCount(0);
    await expect(row.getByTestId("retained-turn-failure-sentence")).toHaveText(
      "The agent couldn't finish this turn.",
    );
    await expectMobileBadge(testPage, fixture.taskTitle, false);
  } finally {
    await fixture.dispose();
  }
});

test("phone: quiet row controls share a wrapping touch-safe line", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createPromptErrorFixture(backend, apiClient, seedData);
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForPromptError(apiClient, fixture.sessionId);
    await session.waitForDirectInput();

    const row = await expectPromptErrorRow(session, { continue: true });
    const toggle = row.getByTestId("turn-error-details-toggle");
    const continueButton = row.getByTestId("turn-error-continue-button");
    const dismissButton = row.getByTestId("turn-error-dismiss-button");
    const group = row.getByTestId("turn-error-actions");
    await expect(group).toBeVisible();

    await expectQuietRowTouchLayout(row);
    await expect(toggle).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);

    await continueButton.tap();
    const continued = await waitForUserContinueMessages(apiClient, fixture.sessionId);
    expect(continued).toHaveLength(1);
    await expect.poll(() => promptEventCount(fixture.tracePath), { timeout: 60_000 }).toBe(2);
    await waitForAgentResponseAfter(apiClient, fixture.sessionId, continued[0].created_at);
    await expect(continueButton).toHaveCount(0);
    await expect(dismissButton).toHaveCount(0);
    await expectMobileBadge(testPage, fixture.taskTitle, false);
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    await fixture.dispose();
  }
});

test("phone: visible per-row task actions expose Dismiss turn error", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  const fixture = await createPromptErrorFixture(backend, apiClient, seedData);
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForPromptError(apiClient, fixture.sessionId);

    await openPhoneTaskSwitcher(testPage);
    const row = visibleTaskRow(testPage, fixture.taskTitle);
    await expect(row).toBeVisible();
    const trigger = row.locator("button.mobile-task-actions-button");
    await expect(trigger).toBeVisible();
    const triggerBox = await trigger.boundingBox();
    expect(triggerBox?.width ?? 0).toBeGreaterThanOrEqual(44);
    await trigger.tap();
    const dismiss = testPage.getByTestId("task-context-dismiss-turn-error");
    await expect(dismiss).toBeVisible();
    const menu = testPage.getByTestId("sidebar-task-action-sheet").filter({ has: dismiss });
    await expect(menu).toBeVisible();
    await waitForFiniteAnimations(menu);
    const box = await dismiss.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    await dismiss.tap();

    await expect(visibleTaskRow(testPage, fixture.taskTitle)).toBeVisible();
    await expect(
      visibleTaskRow(testPage, fixture.taskTitle).getByTestId("task-agent-error-icon"),
    ).toHaveCount(0);
    await testPage.keyboard.press("Escape");
    const errorRow = session.activeChat().getByTestId("session-recovery-action-message");
    await expect(errorRow).toBeVisible();
    await expect(errorRow.getByTestId("turn-error-dismiss-button")).toHaveCount(0);
    expect(promptEventCount(fixture.tracePath)).toBe(1);
  } finally {
    await fixture.dispose();
  }
});

test("phone: Codex policy warning keeps one accessible link, controls and history", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const fixture = await createCodexPolicyWarningFixture(backend, apiClient, seedData);
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForCodexPolicyWarningTurn(apiClient, fixture.sessionId);

    const warning = await expectCodexPolicyWarning(session);
    await assertNoDocumentHorizontalOverflow(testPage);
    const dismiss = warning.getByTestId("turn-error-dismiss-button");
    await expect(dismiss).toBeVisible();
    const box = await dismiss.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    await warning.scrollIntoViewIfNeeded();
    await prCapture.screenshot("phone-current", {
      caption: "Phone Codex policy warning shows one explanation, safe link and 44px controls.",
    });
    await dismiss.tap();
    await expect(dismiss).toHaveCount(0);
    await expect(warning).toBeVisible();
    await expect(warning).toContainText(
      "This content was flagged for possible cybersecurity risk.",
    );

    await testPage.reload();
    await session.waitForLoad();
    const reloaded = session.activeChat().getByTestId("codex-policy-warning");
    await expect(reloaded).toHaveCount(1, { timeout: 30_000 });
    await expect(reloaded.getByTestId("turn-error-dismiss-button")).toHaveCount(0);
    await expect(reloaded).toContainText(
      "This content was flagged for possible cybersecurity risk.",
    );
    await reloaded.scrollIntoViewIfNeeded();
    await prCapture.screenshot("phone-history", {
      caption: "Reloaded phone history keeps the acknowledged explanation without live controls.",
    });

    await session.sendMessageViaButton("/e2e:codex-policy-warning-mismatch");
    await waitForCodexPolicyWarningTurn(apiClient, fixture.sessionId, 2);
    const mismatchMessage = session.activeChat().getByText(CODEX_POLICY_WARNING_NOTICE_MISMATCH, {
      exact: true,
    });
    await expect(mismatchMessage).toBeVisible({ timeout: 30_000 });
    await expect(session.activeChat().getByTestId("codex-policy-warning")).toHaveCount(1);
    await expect(session.activeChat().getByTestId("session-recovery-action-message")).toHaveCount(
      2,
    );
    await assertNoDocumentHorizontalOverflow(testPage);
    await mismatchMessage.scrollIntoViewIfNeeded();
    await prCapture.screenshot("phone-fallback", {
      caption: "Phone keeps the original mismatch notice and generic failure rows.",
    });
  } finally {
    await fixture.dispose();
  }
});
