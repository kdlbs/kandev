// @covers AC-UI-INBOX-TRIAGE-001.5, AC-UI-INBOX-TRIAGE-005.2, AC-UI-INBOX-TRIAGE-005.3
import { test, expect } from "../../fixtures/test-base";
import { seedFinishedInboxUpdate } from "./inbox-triage.helpers";

test.describe("phone Inbox Updates", () => {
  test("keeps Open visible and marks individual updates read with both unread settings off", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await apiClient.saveUserSettings({ unread_divider: false, unread_task_dot: false });
    const now = Date.now();
    const first = await seedFinishedInboxUpdate(
      apiClient,
      seedData,
      backend,
      "Phone update first task",
      new Date(now - 2 * 60_000).toISOString(),
    );
    const second = await seedFinishedInboxUpdate(
      apiClient,
      seedData,
      backend,
      "Phone update second task",
      new Date(now - 60_000).toISOString(),
    );

    await testPage.goto("/needs-you-inbox?tab=updates");
    const rows = testPage.getByTestId("inbox-update-row");
    await expect(rows).toHaveCount(2, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveText("2");
    await expect(rows.nth(0).getByTestId("inbox-update-open")).toBeVisible();
    await expect(rows.nth(1).getByTestId("inbox-update-open")).toBeVisible();
    const tabs = await testPage.getByRole("tab").allTextContents();
    expect(tabs.map((value) => value.replace(/\d+/g, "").trim())).toEqual([
      "Needs you",
      "Updates",
      "Snoozed",
      "History",
    ]);
    const overflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);
    await prCapture.screenshot("mobile-inbox-updates", {
      caption: "Phone Inbox Updates keeps Open visible beside each finished task",
    });

    const firstRow = rows.filter({ hasText: "Phone update first task" });
    const markFirstRead = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/inbox/updates/read") &&
        response.request().method() === "POST",
    );
    await firstRow.getByTestId("inbox-update-actions").click();
    await testPage.getByRole("menuitem", { name: "Mark read" }).click();
    const firstReadResponse = await markFirstRead;
    expect(firstReadResponse.request().postDataJSON()).toMatchObject({
      updates: [{ session_id: first.sessionId, message_id: first.messageId }],
    });
    await expect(firstRow).toHaveCount(0, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveText("1");

    const markRead = testPage.waitForResponse(
      (response) =>
        response.url().includes(`/api/v1/task-sessions/${second.sessionId}/mark-read`) &&
        response.request().method() === "POST",
    );
    await rows
      .filter({ hasText: "Phone update second task" })
      .getByTestId("inbox-update-open")
      .click();
    await markRead;
    await expect(testPage).toHaveURL(new RegExp(`/t/${second.taskId}(?:$|\\?)`));
    await expect(testPage.getByTestId("unread-divider")).toHaveCount(0);
    await testPage.goBack();
    await expect(testPage.getByTestId("inbox-update-row")).toHaveCount(0, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveCount(0);
  });
});
