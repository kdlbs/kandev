import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { expectTouchTarget } from "../../helpers/tool-payload-retention";
import {
  CLEANUP_STATUS_TIMEOUT,
  finishedRun,
  MEASURED,
  mockMaintenance,
  mockShrinkStorage,
  NOTICE,
  operation,
  SECTION,
  SHRINK_BLOCK,
  SHRINK_NOTICE,
} from "../../helpers/database-maintenance-progress";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

test.describe("Database maintenance progress on phones", () => {
  test("keeps the notice, its actions, and the database section usable without overflow", async ({
    testPage: page,
    prCapture,
  }) => {
    await mockMaintenance(page, operation("running", MEASURED));
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/");

    const notice = page.getByTestId(NOTICE);
    await expect(notice).toContainText("Cleaning up the database");
    await expect(notice).toContainText("42%, about 4 min left");
    await prCapture.screenshot("phone-B");

    const link = notice.getByRole("link", { name: "View progress" });
    await expectTouchTarget(link);
    await expectTouchTarget(notice.getByRole("button", { name: "Close" }));
    await expectNoHorizontalOverflow(page);

    // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
    await link.click();
    await expect(page).toHaveURL(/tab=database/);
    const section = page.getByTestId(SECTION);
    await expect(section.getByText("Old delivery records")).toBeVisible();
    await expect(section.getByText("42%, about 4 min left")).toBeVisible();
    await prCapture.screenshot("phone-settings-after");
    await prCapture.screenshot("phone-progress-section", { locator: section });
    await expectNoHorizontalOverflow(page);
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  test("keeps the shrink notice, section, and confirmation usable without overflow", async ({
    testPage: page,
    prCapture,
  }) => {
    await mockMaintenance(page, finishedRun());
    await mockShrinkStorage(page);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/");

    const notice = page.getByTestId(SHRINK_NOTICE);
    await expect(notice).toContainText("Database cleanup finished");
    await expect(notice).toContainText("5.1 GB of the file is now unused.");
    // On phone the title row holds the close control, and the body and action stack below it.
    const titleBox = await notice.getByText("Database cleanup finished").boundingBox();
    const bodyBox = await notice.getByText("5.1 GB of the file is now unused.").boundingBox();
    const actionBox = await notice.getByRole("link", { name: "Shrink database" }).boundingBox();
    const closeBox = await notice.getByRole("button", { name: "Close" }).boundingBox();
    expect(titleBox && bodyBox && actionBox && closeBox).toBeTruthy();
    expect(bodyBox!.y).toBeGreaterThanOrEqual(titleBox!.y + titleBox!.height);
    expect(actionBox!.y).toBeGreaterThanOrEqual(bodyBox!.y + bodyBox!.height);
    expect(closeBox!.y + closeBox!.height / 2).toBeLessThan(bodyBox!.y);
    await prCapture.screenshot("phone-D");
    await expectTouchTarget(notice.getByRole("link", { name: "Shrink database" }));
    await expectTouchTarget(notice.getByRole("button", { name: "Close" }));
    await expectNoHorizontalOverflow(page);

    await notice.getByRole("link", { name: "Shrink database" }).click();
    await expect(page).toHaveURL(/tab=database/);
    const block = page.getByTestId(SHRINK_BLOCK);
    await expect(block).toContainText("Cleanup finished. 5.1 GB of the database file is unused.", {
      timeout: CLEANUP_STATUS_TIMEOUT,
    });
    await prCapture.screenshot("phone-section");
    await expectTouchTarget(block.getByRole("button", { name: "Shrink database" }));
    await expectNoHorizontalOverflow(page);

    await block.getByRole("button", { name: "Shrink database" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText(
      "Kandev cannot save changes until this finishes, and you cannot cancel it.",
    );
    const sheet = page.getByTestId("database-shrink-dialog-drawer");
    await expect(sheet).toBeInViewport({ ratio: 1 });
    await prCapture.screenshot("phone-dialog");
    await page
      .getByTestId("database-shrink-dialog-drawer")
      .evaluate((sheet) =>
        Promise.allSettled(sheet.getAnimations().map((animation) => animation.finished)),
      );
    // The confirmation is a bottom sheet sized to its content, with two equal buttons.
    const sheetBox = await sheet.boundingBox();
    expect(sheetBox?.height ?? Number.POSITIVE_INFINITY).toBeLessThan(844 * 0.5);
    const cancelBox = await dialog.getByRole("button", { name: "Cancel" }).boundingBox();
    const confirmBox = await dialog.getByRole("button", { name: "Shrink database" }).boundingBox();
    expect(cancelBox && confirmBox).toBeTruthy();
    expect(Math.abs(cancelBox!.width - confirmBox!.width)).toBeLessThan(1);
    await expectTouchTarget(dialog.getByRole("button", { name: "Cancel" }));
    await expectTouchTarget(dialog.getByRole("button", { name: "Shrink database" }));
    await expectNoHorizontalOverflow(page);
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toHaveCount(0);
  });
});
