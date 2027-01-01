// @covers AC-UI-INBOX-TRIAGE-002.3, AC-UI-INBOX-TRIAGE-002.4
import { test, expect } from "../../fixtures/test-base";
import { seedFailedInboxTask } from "./inbox-triage.helpers";

const MIN_TOUCH_TARGET_PX = 44;

test.describe("Inbox Needs you on mobile", () => {
  test("shows failed tasks in Needs you with a touch-sized open action", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const title = "Mobile Inbox Failed Task Fixture";
    const { taskId } = await seedFailedInboxTask(
      apiClient,
      seedData,
      title,
      "Simulated failure for the mobile Inbox",
    );

    await testPage.goto("/needs-you-inbox?tab=failed");
    const row = testPage.getByTestId("failed-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(testPage.getByRole("tab", { name: /Needs you/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    const openTask = row.getByTestId("failed-inbox-open-task");
    const openTaskBox = await openTask.boundingBox();
    expect(openTaskBox, "open task should have a box").not.toBeNull();
    expect(openTaskBox!.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET_PX);

    const overflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);

    await openTask.click();
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${taskId}`);
  });
});
