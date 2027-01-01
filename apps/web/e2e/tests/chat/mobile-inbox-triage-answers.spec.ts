// @covers AC-UI-INBOX-TRIAGE-002.5, AC-UI-INBOX-TRIAGE-002.6
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  expectPendingPermission,
  routeOnePermissionRespondFailure,
  seedLivePermissionTask,
  seedUnansweredQuestion,
} from "./inbox-triage-answers.helpers";

test.describe("Inbox answers on mobile", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false" });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "true" });
  });

  test("answers a live permission from the row and retries a failed decision", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const title = "Mobile Inbox permission inline answers";
    const fixture = await seedLivePermissionTask(apiClient, seedData, title);
    await testPage.goto("about:blank");
    const permissionTransport = await routeOnePermissionRespondFailure(testPage);
    await testPage.goto("/needs-you-inbox");

    const row = testPage.locator('[data-kind="permission"]').filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await row.getByRole("button", { name: "Review", exact: true }).tap();
    await expect(row.getByTestId("permission-answer")).toBeVisible();
    await expect(row.getByRole("button", { name: "Allow", exact: true })).toBeVisible();
    await prCapture.screenshot("phone-inbox-permission-expanded", {
      caption: "Phone Inbox expands a live permission request and its offered choices",
    });
    await row.getByRole("button", { name: "Allow", exact: true }).tap();
    await expect(row).toContainText("Run second command", { timeout: 30_000 });

    await expectPendingPermission(apiClient, fixture.sessionId);
    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.permissionApproveButtons()).toHaveCount(1, { timeout: 30_000 });
    await session.permissionApproveButtons().tap();
    await expectPendingPermission(apiClient, fixture.sessionId);

    await testPage.goto("/needs-you-inbox");
    const retryRow = testPage.locator('[data-kind="permission"]').filter({ hasText: title });
    await expect(retryRow).toBeVisible({ timeout: 30_000 });
    await retryRow.getByRole("button", { name: "Review", exact: true }).tap();
    permissionTransport.failNext();
    await retryRow.getByRole("button", { name: "Allow", exact: true }).tap();
    await expect(retryRow.getByTestId("permission-answer-error")).toBeVisible();
    await retryRow
      .getByTestId("permission-answer-error")
      .getByRole("button", { name: "Try again" })
      .tap();
    await expect(retryRow).toHaveCount(0, { timeout: 30_000 });
    expect(permissionTransport.failureCount()).toBe(1);

    await testPage.goto(`/t/${fixture.taskId}`);
    const completed = new SessionPage(testPage);
    await completed.waitForLoad();
    await completed.waitForChatIdle({ timeout: 60_000 });
  });

  test("answers an unanswered row and closes it from the phone action menu", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const fixture = await seedUnansweredQuestion(apiClient, seedData, "Mobile Inbox unanswered");
    await testPage.goto("/needs-you-inbox");
    const row = testPage
      .locator('[data-kind="unanswered"]')
      .filter({ hasText: "Mobile Inbox unanswered" });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(row.getByTestId("inbox-unanswered-answer")).toBeVisible();
    const actionButton = row.getByTestId("inbox-row-actions");
    const actionBox = await actionButton.boundingBox();
    expect(actionBox, "unanswered row menu should have a touch target").not.toBeNull();
    expect(actionBox!.height).toBeGreaterThanOrEqual(44);

    await row.getByTestId("inbox-unanswered-answer").tap();
    await expect(row.getByTestId("clarification-overlay")).toBeVisible();
    await expect(testPage.getByTestId("clarification-late-submit")).toBeVisible();
    await prCapture.screenshot("phone-inbox-unanswered-expanded", {
      caption: "Phone Inbox opens an unanswered question for a late answer",
    });
    await row.getByTestId("inbox-unanswered-target").tap();
    await testPage.getByRole("option", { name: "Current task session", exact: true }).tap();
    await testPage.getByTestId("clarification-option").filter({ hasText: "Staging" }).tap();
    await testPage.getByTestId("clarification-late-submit").tap();
    await expect(row).toHaveCount(0, { timeout: 30_000 });

    const messages = await apiClient.listSessionMessages(fixture.targetSessionId);
    expect(
      messages.messages.filter(
        (message) => message.author_type === "user" && message.content.includes("Staging"),
      ),
    ).toHaveLength(1);

    const other = await seedUnansweredQuestion(apiClient, seedData, "Mobile Inbox close question");
    await testPage.reload();
    const closeRow = testPage
      .locator('[data-kind="unanswered"]')
      .filter({ hasText: "Mobile Inbox close question" });
    await expect(closeRow).toBeVisible({ timeout: 30_000 });
    await closeRow.getByTestId("inbox-row-actions").tap();
    const menu = testPage.getByRole("menu");
    await expect(menu).toBeVisible();
    await expect(menu.getByRole("menuitem", { name: "Close question", exact: true })).toBeVisible();
    await menu.getByRole("menuitem", { name: "Close question", exact: true }).tap();
    await expect(closeRow).toHaveCount(0, { timeout: 30_000 });
    const otherMessages = await apiClient.listSessionMessages(other.sourceSessionId);
    expect(
      otherMessages.messages.some((message) => message.metadata?.pending_id === other.pendingId),
    ).toBe(true);
  });
});
