import { expect, test } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
import { expectRunningCountPulse } from "../../helpers/workspace-running-count-pulse";

async function openNavigation(page: Page): Promise<Locator> {
  await page.getByTestId("app-nav-trigger").click();
  const sheet = page.getByTestId("app-nav-sheet");
  await expect(sheet).toBeVisible();
  return sheet;
}

test.describe("Phone workspace running counts", () => {
  test("shows each workspace count, tracks selection, and recovers after a stop", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkspace("Phone Running Counts");
    const task = await apiClient.seedTask(second.id, "Phone second workspace running task");
    const session = await apiClient.seedTaskSession(task.task_id, {
      state: "RUNNING",
      sessionId: "phone-workspace-running-counts-second",
    });

    try {
      await testPage.goto("/");
      const sheet = await openNavigation(testPage);

      const tasksBadge = testPage
        .getByTestId("mobile-navigation-tasks-toggle")
        .getByTestId("workspace-running-task-count");
      const secondBadge = testPage.getByTestId(`workspace-running-task-count-${second.id}`);
      const defaultBadge = testPage.getByTestId(
        `workspace-running-task-count-${seedData.workspaceId}`,
      );
      await expect(tasksBadge).toHaveCount(0);

      await sheet.getByTestId("mobile-workspace-trigger").tap();
      await expect(defaultBadge).toHaveText("0");
      await expect(secondBadge).toHaveText("1");

      await testPage.getByTestId(`mobile-workspace-item-${second.id}`).tap();
      await expect(testPage).toHaveURL((url) => url.searchParams.get("workspaceId") === second.id, {
        timeout: 10_000,
      });

      const secondSheet = await openNavigation(testPage);
      await expect(
        testPage
          .getByTestId("mobile-navigation-tasks-toggle")
          .getByTestId("workspace-running-task-count"),
      ).toHaveText("1");
      await expect(
        testPage
          .getByTestId("mobile-navigation-tasks-toggle")
          .getByTestId("workspace-running-task-count-dot"),
      ).toBeVisible();
      await testPage.emulateMedia({ colorScheme: "light" });
      await expect(testPage.locator("html")).not.toHaveClass(/(^|\s)dark(\s|$)/);
      await expectRunningCountPulse(tasksBadge);
      await testPage.emulateMedia({ colorScheme: "dark" });
      await expect(testPage.locator("html")).toHaveClass(/(^|\s)dark(\s|$)/);
      await expectRunningCountPulse(tasksBadge);
      await testPage.emulateMedia({ colorScheme: "light" });
      await secondSheet.getByTestId("mobile-workspace-trigger").tap();
      await expect(secondBadge).toHaveText("1");
      const noHorizontalOverflow = await testPage.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      );
      expect(noHorizontalOverflow).toBe(true);
      await testPage.keyboard.press("Escape");
      await secondSheet.getByRole("button", { name: "Close" }).tap();
      await expect(secondSheet).toBeHidden();

      // The picker is closed and the active workspace is second: its stop must
      // still refresh the badge that is visible.
      const countRefreshed = testPage.waitForResponse(
        (response) =>
          response.request().method() === "GET" &&
          response.url().includes("/api/v1/workspaces/running-task-counts"),
      );
      await apiClient.seedTaskSession(task.task_id, {
        state: "WAITING_FOR_INPUT",
        sessionId: session.session_id,
      });
      await countRefreshed;

      const zeroSheet = await openNavigation(testPage);
      await expect(
        testPage
          .getByTestId("mobile-navigation-tasks-toggle")
          .getByTestId("workspace-running-task-count"),
      ).toHaveCount(0);
      await zeroSheet.getByTestId("mobile-workspace-trigger").tap();
      await expect(testPage.getByTestId(`mobile-workspace-item-${second.id}`)).toContainText("0");
    } finally {
      await apiClient.deleteWorkspace(second.id, second.name);
    }
  });
});
