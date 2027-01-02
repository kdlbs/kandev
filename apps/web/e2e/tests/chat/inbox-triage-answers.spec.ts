// @covers AC-UI-INBOX-TRIAGE-002.5
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  expectPendingPermission,
  routeOnePermissionRespondFailure,
  seedLivePermissionTask,
  seedUnansweredQuestion,
} from "./inbox-triage-answers.helpers";

test.describe("Inbox permission answers", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false" });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "true" });
  });

  test("answers in the row, handles another answer in chat, and retries a failed delivery", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const title = "Inbox permission inline answers";
    const fixture = await seedLivePermissionTask(apiClient, seedData, title);
    await testPage.goto("about:blank");
    const permissionTransport = await routeOnePermissionRespondFailure(testPage);
    await testPage.goto("/needs-you-inbox");

    const row = testPage.locator('[data-kind="permission"]').filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await row.getByRole("button", { name: "Review", exact: true }).click();
    await expect(row.getByTestId("permission-answer")).toBeVisible();
    await expect(row.getByRole("button", { name: "Allow", exact: true })).toBeVisible();
    await prCapture.screenshot("desktop-inbox-permission-expanded", {
      caption: "Desktop Inbox expands a live permission request and its offered choices",
    });
    await row.getByRole("button", { name: "Allow", exact: true }).click();
    await expect(row).toContainText("Run second command", { timeout: 30_000 });

    await expectPendingPermission(apiClient, fixture.sessionId);
    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.permissionApproveButtons()).toHaveCount(1, { timeout: 30_000 });
    await session.permissionApproveButtons().click();
    await expectPendingPermission(apiClient, fixture.sessionId);

    await testPage.goto("/needs-you-inbox");
    const retryRow = testPage.locator('[data-kind="permission"]').filter({ hasText: title });
    await expect(retryRow).toBeVisible({ timeout: 30_000 });
    await retryRow.getByRole("button", { name: "Review", exact: true }).click();
    permissionTransport.failNext();
    await retryRow.getByRole("button", { name: "Allow", exact: true }).click();
    await expect(retryRow.getByTestId("permission-answer-error")).toBeVisible();
    await expect(retryRow).toBeVisible();
    await retryRow
      .getByTestId("permission-answer-error")
      .getByRole("button", { name: "Try again" })
      .click();
    await expect(retryRow).toHaveCount(0, { timeout: 30_000 });
    expect(permissionTransport.failureCount()).toBe(1);

    await testPage.goto(`/t/${fixture.taskId}`);
    const completed = new SessionPage(testPage);
    await completed.waitForLoad();
    await completed.waitForChatIdle({ timeout: 60_000 });
  });

  test("late answers retry only the close and leave a different question alone", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const first = await seedUnansweredQuestion(apiClient, seedData, "Inbox late answer question");
    const second = await seedUnansweredQuestion(apiClient, seedData, "Inbox untouched question");
    const closeBodies: Array<{ message_id: string; session_id: string }> = [];
    let failFirstClose = true;
    await testPage.route(
      "**/api/v1/clarification-inbox/unanswered/*/late-answer",
      async (route) => {
        const body = route.request().postDataJSON() as {
          message_id: string;
          session_id: string;
        };
        closeBodies.push(body);
        if (failFirstClose) {
          failFirstClose = false;
          await route.fulfill({
            status: 503,
            contentType: "application/json",
            body: JSON.stringify({ error: "temporary close failure" }),
          });
          return;
        }
        await route.continue();
      },
    );

    await testPage.goto("/needs-you-inbox");
    const row = testPage
      .locator('[data-kind="unanswered"]')
      .filter({ hasText: "Inbox late answer question" });
    const untouchedRow = testPage
      .locator('[data-kind="unanswered"]')
      .filter({ hasText: "Inbox untouched question" });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(untouchedRow).toBeVisible();
    await row.getByTestId("inbox-unanswered-answer").click();
    await expect(row.getByTestId("clarification-overlay")).toBeVisible();
    await prCapture.screenshot("desktop-inbox-unanswered-expanded", {
      caption: "Desktop Inbox opens an unanswered question for a late answer",
    });
    await row.getByTestId("inbox-unanswered-target").click();
    await testPage.getByRole("option", { name: "Current task session", exact: true }).click();
    await testPage.getByTestId("clarification-option").filter({ hasText: "Staging" }).click();
    await testPage.getByTestId("clarification-late-submit").click();
    await expect(row.getByTestId("clarification-submit-error")).toBeVisible();
    await expect(row).toBeVisible();
    await testPage.getByTestId("clarification-retry").click();
    await expect(row).toHaveCount(0, { timeout: 30_000 });
    await expect(untouchedRow).toBeVisible();

    expect(closeBodies).toHaveLength(2);
    expect(closeBodies[1]).toEqual(closeBodies[0]);
    expect(closeBodies[0].session_id).toBe(first.targetSessionId);
    const { messages } = await apiClient.listSessionMessages(first.targetSessionId);
    expect(
      messages.filter(
        (message) => message.author_type === "user" && message.content.includes("Staging"),
      ),
    ).toHaveLength(1);

    await untouchedRow.getByTestId("inbox-unanswered-close").click();
    await expect(untouchedRow).toHaveCount(0);
    const untouchedMessages = await apiClient.listSessionMessages(second.sourceSessionId);
    expect(
      untouchedMessages.messages.some(
        (message) => message.metadata?.pending_id === second.pendingId,
      ),
    ).toBe(true);
  });
});
