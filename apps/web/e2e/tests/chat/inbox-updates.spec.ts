// @covers AC-UI-INBOX-TRIAGE-005.1, AC-UI-INBOX-TRIAGE-005.2, AC-UI-INBOX-TRIAGE-005.3, AC-UI-INBOX-TRIAGE-005.4
import { test, expect } from "../../fixtures/test-base";
import { seedFinishedInboxUpdate } from "./inbox-triage.helpers";

test.describe("Inbox Updates", () => {
  test("opens a finished update and keeps a result that arrives during Mark all read", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
    backend,
  }) => {
    test.setTimeout(120_000);
    await apiClient.saveUserSettings({ unread_divider: false, unread_task_dot: false });
    const now = Date.now();
    const older = await seedFinishedInboxUpdate(
      apiClient,
      seedData,
      backend,
      "Inbox update earlier task",
      new Date(now - 5 * 60_000).toISOString(),
    );
    const newer = await seedFinishedInboxUpdate(
      apiClient,
      seedData,
      backend,
      "Inbox update newest task",
      new Date(now - 60_000).toISOString(),
    );
    const seededResponse = await apiClient.rawRequest(
      "GET",
      `/api/v1/inbox?workspace_id=${encodeURIComponent(seedData.workspaceId)}&view=updates`,
    );
    const seededPage = (await seededResponse.json()) as {
      items: Array<{ task_id: string; session_id: string; message_id: string }>;
    };
    expect(seededResponse.ok, JSON.stringify(seededPage)).toBe(true);
    expect(seededPage.items.map((item) => item.task_id)).toEqual([newer.taskId, older.taskId]);

    let injectedUpdate: Awaited<ReturnType<typeof seedFinishedInboxUpdate>> | null = null;
    let markReadPayload: { updates: Array<{ session_id: string; message_id: string }> } | null =
      null;
    await testPage.route("**/api/v1/inbox/updates/read", async (route) => {
      if (route.request().method() === "POST" && injectedUpdate === null) {
        markReadPayload = route.request().postDataJSON() as {
          updates: Array<{ session_id: string; message_id: string }>;
        };
        injectedUpdate = await seedFinishedInboxUpdate(
          apiClient,
          seedData,
          backend,
          "Inbox update arrived during mark all",
          new Date().toISOString(),
        );
      }
      await route.continue();
    });

    await testPage.goto("/needs-you-inbox?tab=updates");
    const rows = testPage.getByTestId("inbox-update-row");
    await expect(rows).toHaveCount(2, { timeout: 30_000 });
    await expect(rows.nth(0)).toContainText("Inbox update newest task");
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveText("2");
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);
    const tabs = await testPage.getByRole("tab").allTextContents();
    expect(tabs.map((value) => value.replace(/\d+/g, "").trim())).toEqual([
      "Needs you",
      "Updates",
      "Snoozed",
      "History",
    ]);
    await prCapture.screenshot("desktop-inbox-updates", {
      caption: "Desktop Inbox Updates with its own count and Mark all read action",
    });

    const readResponse = testPage.waitForResponse(
      (response) =>
        response.url().includes(`/api/v1/task-sessions/${newer.sessionId}/mark-read`) &&
        response.request().method() === "POST",
    );
    await rows.nth(0).getByTestId("inbox-update-open").click();
    await readResponse;
    await expect(testPage).toHaveURL(new RegExp(`/t/${newer.taskId}(?:$|\\?)`));
    await expect(testPage.getByTestId("unread-divider")).toHaveCount(0);
    await testPage.goBack();
    const olderRow = rows.filter({ hasText: "Inbox update earlier task" });
    await expect(olderRow).toHaveCount(1, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveText("1");

    await testPage.getByTestId("inbox-updates-mark-all").click();
    await expect(testPage.getByTestId("inbox-update-row")).toHaveCount(1, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-update-row")).toContainText(
      "Inbox update arrived during mark all",
    );
    expect(injectedUpdate).not.toBeNull();
    expect(markReadPayload?.updates.map((entry) => entry.session_id)).toEqual([older.sessionId]);
    expect(markReadPayload?.updates.map((entry) => entry.message_id)).toEqual([older.messageId]);

    await testPage.getByTestId("inbox-update-actions").click();
    await testPage.getByRole("menuitem", { name: "Mark read" }).click();
    await expect(testPage.getByTestId("inbox-update-row")).toHaveCount(0, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveCount(0);
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);
  });

  test("shows an Updates-only retry when its list read fails", async ({ testPage, prCapture }) => {
    let fail = true;
    await testPage.route("**/api/v1/inbox?*", async (route) => {
      const url = new URL(route.request().url());
      if (url.searchParams.get("view") !== "updates") {
        await route.continue();
        return;
      }
      if (fail) {
        fail = false;
        await route.fulfill({ status: 503, contentType: "application/json", body: "{}" });
        return;
      }
      await route.continue();
    });

    await testPage.goto("/needs-you-inbox?tab=updates");
    await expect(testPage.getByTestId("inbox-updates-error")).toBeVisible({ timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-updates-badge")).toHaveCount(0);
    await prCapture.screenshot("desktop-inbox-updates-error", {
      caption: "Desktop Inbox keeps an Updates-only error and retry on the Updates tab",
    });
    await testPage.getByRole("button", { name: "Try again" }).click();
    await expect(testPage.getByTestId("inbox-updates-empty")).toBeVisible({ timeout: 30_000 });
    await testPage.getByRole("tab", { name: "Needs you", exact: true }).click();
    await expect(testPage.getByTestId("inbox-empty")).toBeVisible();
    prCapture.flush();
  });
});
