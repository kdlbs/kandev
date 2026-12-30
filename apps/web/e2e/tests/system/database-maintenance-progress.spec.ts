import { test, expect } from "../../fixtures/test-base";
import { setStoreRole } from "../../helpers/session-store";
import { RETENTION_ROUTE } from "../../helpers/tool-payload-retention";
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

test.describe("Database maintenance progress", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  test("suggests a shrink after a long run and starts it only after confirmation", async ({
    testPage: page,
    prCapture,
  }) => {
    const maintenance = await mockMaintenance(page, finishedRun());
    const storage = await mockShrinkStorage(page);
    let vacuumRequests = 0;
    page.on("request", (request) => {
      if (
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/database/vacuum")
      ) {
        vacuumRequests += 1;
      }
    });
    await page.setViewportSize({ width: 1440, height: 820 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/");

    const notice = page.getByTestId(SHRINK_NOTICE);
    await expect(notice).toContainText("Database cleanup finished");
    await expect(notice).toContainText("5.1 GB of the file is now unused.");
    await expect(notice).not.toContainText("Shrinking is optional");
    await prCapture.screenshot("desktop-D");

    await notice.getByRole("link", { name: "Shrink database" }).click();
    await expect(page).toHaveURL(/tab=database/);
    const block = page.getByTestId(SHRINK_BLOCK);
    await expect(block).toContainText("Cleanup finished. 5.1 GB of the database file is unused.", {
      timeout: CLEANUP_STATUS_TIMEOUT,
    });
    await prCapture.screenshot("desktop-section");

    await block.getByRole("button", { name: "Shrink database" }).click();
    const dialog = page.getByRole("alertdialog");
    await expect(dialog).toContainText(
      "Kandev cannot save changes until this finishes, and you cannot cancel it.",
    );
    await prCapture.screenshot("desktop-dialog");
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toHaveCount(0);
    expect(vacuumRequests).toBe(0);

    await block.getByRole("button", { name: "Shrink database" }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Shrink database" }).click();
    await expect.poll(() => vacuumRequests, { timeout: 15_000 }).toBe(1);
    maintenance.show(operation("idle"));
    storage.markShrunk();
    await expect(page.getByTestId("database-shrink-job")).toHaveAttribute(
      "data-state",
      "succeeded",
      {
        timeout: 60_000,
      },
    );
    // The suggestion clears on the refresh that follows success, with no reload.
    await expect(page.getByTestId(SHRINK_NOTICE)).toHaveCount(0);
    await expect(page.getByTestId(SHRINK_BLOCK)).toHaveCount(0, {
      timeout: CLEANUP_STATUS_TIMEOUT,
    });
    // The job this page started keeps its outcome after the limits stop being met.
    await expect(page.getByTestId("database-shrink-job")).toContainText("Shrink finished");
  });

  test("shows, follows, closes, and updates a long cleanup run", async ({
    testPage: page,
    prCapture,
  }) => {
    const maintenance = await mockMaintenance(page, operation("running", MEASURED));
    await page.setViewportSize({ width: 1440, height: 820 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/");

    const notice = page.getByTestId(NOTICE);
    await expect(notice).toContainText("Cleaning up the database");
    await expect(notice).toContainText("Kandev may use more CPU until this finishes.");
    await expect(notice).toContainText("42%, about 4 min left");
    await expect(notice.getByRole("progressbar", { includeHidden: true })).toHaveAttribute(
      "aria-valuenow",
      "42",
    );
    await prCapture.screenshot("desktop-B");

    // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
    await notice.getByRole("link", { name: "View progress" }).click();
    await expect(page).toHaveURL(/tab=database/);
    const section = page.getByTestId(SECTION);
    await expect(section.getByText("Old delivery records")).toBeVisible();
    await expect(section.getByText(/Running since/)).toBeVisible();
    await prCapture.screenshot("desktop-settings-after");
    await prCapture.screenshot("desktop-progress-section", { locator: section });

    // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
    await notice.getByRole("button", { name: "Close" }).click();
    await expect(page.getByTestId(NOTICE)).toHaveCount(0);
    await page.reload();
    await expect(page.getByTestId(NOTICE)).toHaveCount(0);

    // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.3
    maintenance.show(
      operation("running", { ...MEASURED, percent: 61, processed: 700_000, remaining: 636_000 }),
    );
    await expect(section.getByRole("progressbar", { includeHidden: true })).toHaveAttribute(
      "aria-valuenow",
      "61",
      { timeout: 15_000 },
    );

    maintenance.show(operation("waiting", MEASURED));
    await expect(section.getByText("Paused. Kandev will retry automatically.")).toBeVisible({
      timeout: 15_000,
    });

    maintenance.show(operation("idle"));
    await expect(section.getByText("Up to date")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId(NOTICE)).toHaveCount(0);
  });

  test("uses state text without numbers while the remaining work is unknown", async ({
    testPage: page,
  }) => {
    await mockMaintenance(page, operation("running", { processed: 5 }));
    await page.setViewportSize({ width: 1440, height: 820 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/");

    const notice = page.getByTestId(NOTICE);
    await expect(notice).toContainText("Cleaning up the database");
    await expect(notice).not.toContainText("%");
    await expect(notice.getByRole("progressbar", { includeHidden: true })).toHaveCount(0);
  });

  test("shows the same progress to members without cleanup controls", async ({
    testPage: page,
  }) => {
    await mockMaintenance(page, operation("running", MEASURED));
    await page.setViewportSize({ width: 1440, height: 820 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(RETENTION_ROUTE);
    await setStoreRole(page, "member");

    await expect(page.getByTestId("database-cleanup-member-note")).toBeVisible();
    const section = page.getByTestId(SECTION);
    await expect(section.getByText("Old delivery records")).toBeVisible();
    await expect(section.getByText("42%, about 4 min left")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-analyze")).toHaveCount(0);
  });
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
  test("keeps the section link native and scrolls to the section from that settings page", async ({
    testPage: page,
  }) => {
    await mockMaintenance(page, operation("running", MEASURED));
    await page.setViewportSize({ width: 1440, height: 820 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/settings/system/data-storage?tab=database");

    const notice = page.getByTestId(NOTICE);
    const link = notice.getByRole("link", { name: "View progress" });
    const section = page.getByTestId(SECTION);
    await expect(notice).toBeVisible();
    await page.getByRole("button", { name: "Factory reset" }).scrollIntoViewIfNeeded();
    await expect(section).not.toBeInViewport();

    await link.click();
    await expect(section).toBeInViewport();

    const [popup] = await Promise.all([
      page.context().waitForEvent("page"),
      link.click({ modifiers: ["ControlOrMeta"] }),
    ]);
    await expect(popup).toHaveURL(/tab=database/);
    await popup.close();
  });
});
