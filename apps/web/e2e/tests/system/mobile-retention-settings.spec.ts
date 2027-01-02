import { proveRetentionRefreshOrdering } from "../../helpers/retention-refresh-ordering";
import { test, expect } from "../../fixtures/test-base";

test.describe("Office retention settings on phones", () => {
  test("reveals invalid retention fields from Host and keeps a failed draft", async ({
    testPage,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    let writeCount = 0;
    await testPage.route("**/api/v1/system/retention", async (route) => {
      if (route.request().method() !== "PUT") return route.continue();
      writeCount += 1;
      return route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "Retention settings are unavailable." }),
      });
    });

    await testPage.goto("/settings/system/storage?tab=office-retention");
    const advanced = testPage.getByTestId("retention-advanced-settings");
    await advanced.locator("summary").tap();
    const routineWindow = testPage.getByTestId("retention-routine-runs-window-days");
    const interval = testPage.getByTestId("retention-sweep-interval");
    const originalRoutineWindow = await routineWindow.inputValue();
    const originalInterval = await interval.inputValue();
    await routineWindow.fill("0");
    await interval.fill("0");

    const saveBar = testPage.getByTestId("settings-floating-save");
    const invalidLink = saveBar.getByRole("button", { name: "2 fields need attention" });
    await expect(invalidLink).toBeVisible();
    await testPage.getByRole("tab", { name: "Host", exact: true }).tap();
    await invalidLink.tap();

    const officeTab = testPage.getByRole("tab", { name: "Office retention", exact: true });
    await expect(officeTab).toHaveAttribute("aria-selected", "true");
    await expect(advanced).toHaveAttribute("open");
    await expect(routineWindow).toBeFocused();

    await routineWindow.fill(originalRoutineWindow);
    const draftInterval = originalInterval === "168" ? "167" : "168";
    await interval.fill(draftInterval);
    await saveBar.getByRole("button", { name: "Save changes" }).tap();
    await expect(saveBar).toContainText("Couldn't save");
    await expect(saveBar).toContainText("Retention settings are unavailable.");
    await expect(testPage.getByText("Retention settings are unavailable.")).toHaveCount(1);
    await expect(routineWindow).toHaveValue(originalRoutineWindow);
    await expect(interval).toHaveValue(draftInterval);
    expect(writeCount).toBe(1);
  });

  test("keeps policy fields in one column with touch-sized controls", async ({ testPage }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await testPage.goto("/settings/system/storage?tab=office-retention");

    await expect(testPage.getByTestId("retention-policy-card")).toBeVisible();
    const visibleFields = [
      "retention-routine-runs-window-days",
      "retention-routine-runs-floor-per-owner",
      "retention-runs-window-days",
      "retention-runs-floor-per-owner",
    ];
    for (const id of visibleFields) {
      const field = testPage.getByTestId(id);
      const box = await field.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height, id).toBeGreaterThanOrEqual(44);
    }

    const advanced = testPage.getByTestId("retention-advanced-settings");
    await expect(advanced).not.toHaveAttribute("open");
    await advanced.locator("summary").tap();
    await expect(advanced).toHaveAttribute("open");
    for (const id of [
      "retention-sweep-interval",
      "retention-batch-limit",
      "retention-run-events-warn-rows",
    ]) {
      const field = testPage.getByTestId(id);
      const box = await field.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height, id).toBeGreaterThanOrEqual(44);
    }
    await advanced.locator("summary").tap();
    await expect(advanced).not.toHaveAttribute("open");

    await expect
      .poll(() =>
        testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      )
      .toBe(true);
  });
});

// @covers AC-OFFICE-RUN-HISTORY-RETENTION-004.10
test("preserves the acknowledged policy after leaving and reentering Storage", async ({
  testPage,
}) => {
  await proveRetentionRefreshOrdering(testPage, true);
});
