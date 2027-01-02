import { proveRetentionRefreshOrdering } from "../../helpers/retention-refresh-ordering";
import { test, expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";

async function saveChanges(page: Page): Promise<void> {
  const saveBar = page.getByTestId("settings-floating-save");
  await expect(saveBar).toBeAttached();
  await saveBar.scrollIntoViewIfNeeded();
  await saveBar.getByRole("button", { name: "Save changes" }).click();
  await expect(saveBar).toContainText("Saved");
}

/**
 * Office run-history retention (docs/specs/office/requirements/run-history-retention*.md).
 * The sweep itself is time- and seed-dependent and is covered far more cheaply by backend
 * tests; the two honest E2E candidates are the settings round-trip through the real API
 * and a threshold warning actually reaching the Health card. Both tests restore whatever
 * global retention settings they change, since retention settings are process-global and
 * this worker's backend is reused by every test file in the shard.
 */
test.describe("System retention settings", () => {
  test("reveals invalid retention fields from Host and keeps a failed draft", async ({
    testPage,
  }) => {
    await testPage.setViewportSize({ width: 1440, height: 900 });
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
    await advanced.locator("summary").click();
    const routineWindow = testPage.getByTestId("retention-routine-runs-window-days");
    const interval = testPage.getByTestId("retention-sweep-interval");
    const originalRoutineWindow = await routineWindow.inputValue();
    const originalInterval = await interval.inputValue();
    await routineWindow.fill("0");
    await interval.fill("0");

    const saveBar = testPage.getByTestId("settings-floating-save");
    const invalidLink = saveBar.getByRole("button", { name: "2 fields need attention" });
    await expect(invalidLink).toBeVisible();
    await testPage.getByRole("tab", { name: "Host", exact: true }).click();
    await expect(testPage.getByTestId("settings-storage-host")).toBeVisible();
    await invalidLink.click();

    const officeTab = testPage.getByRole("tab", { name: "Office retention", exact: true });
    await expect(officeTab).toHaveAttribute("aria-selected", "true");
    await expect(advanced).toHaveAttribute("open");
    await expect(routineWindow).toBeFocused();

    await routineWindow.fill(originalRoutineWindow);
    const draftInterval = originalInterval === "168" ? "167" : "168";
    await interval.fill(draftInterval);
    await saveBar.getByRole("button", { name: "Save changes" }).click();
    await expect(saveBar).toContainText("Couldn't save");
    await expect(saveBar).toContainText("Retention settings are unavailable.");
    await expect(testPage.getByText("Retention settings are unavailable.")).toHaveCount(1);
    await expect(routineWindow).toHaveValue(originalRoutineWindow);
    await expect(interval).toHaveValue(draftInterval);
    expect(writeCount).toBe(1);
  });

  test("persists an admin policy edit through save and across a backend restart", async ({
    testPage,
    backend,
  }) => {
    test.setTimeout(90_000);
    await testPage.goto("/settings/system/storage?tab=office-retention");
    await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
    const batchLimit = testPage.getByTestId("retention-batch-limit");
    await expect(batchLimit).toBeVisible();
    const original = await batchLimit.inputValue();
    const updated = original === "7777" ? "8888" : "7777";

    try {
      await batchLimit.fill(updated);
      await saveChanges(testPage);

      await testPage.reload();
      await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
      await expect(testPage.getByTestId("retention-batch-limit")).toHaveValue(updated);

      await backend.restart();
      await testPage.reload();
      await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
      await expect(testPage.getByTestId("retention-batch-limit")).toHaveValue(updated);
    } finally {
      await testPage.goto("/settings/system/storage?tab=office-retention");
      await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
      await testPage.getByTestId("retention-batch-limit").fill(original);
      await saveChanges(testPage);
    }
  });

  test("shows a threshold warning on the Health card once retained runs exceed the configured limit", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    await testPage.goto("/settings/system/storage?tab=office-retention");
    await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
    const warnField = testPage.getByTestId("retention-runs-warn-rows");
    await expect(warnField).toBeVisible();
    const originalWarnRows = await warnField.inputValue();

    const initialStatus = await testPage.evaluate(async () => {
      const response = await fetch("/api/v1/system/retention");
      return response.json();
    });
    const baselineRetained =
      initialStatus.retained_counts.runs.state === "fresh"
        ? initialStatus.retained_counts.runs.retained_count
        : 0;
    // warn_rows=0 disables the threshold check entirely (AC-OFFICE-RUN-HISTORY-RETENTION-004.3),
    // and seeding 3 new terminal runs guarantees the post-seed count clears baseline+1 even when
    // baseline is 0.
    const seededRunCount = 3;
    const newWarnRows = baselineRetained + 1;
    const expectedRetained = baselineRetained + seededRunCount;
    for (let i = 0; i < seededRunCount; i++) {
      await apiClient.seedRun({ agentProfileId: seedData.agentProfileId, status: "finished" });
    }

    try {
      await warnField.fill(String(newWarnRows));
      await saveChanges(testPage);

      // The census only re-evaluates on its interval timer or at scheduler Start; a
      // restart forces an immediate re-evaluation against the settings just saved and
      // the runs just seeded, deterministically, without waiting out the real interval.
      await backend.restart();

      await testPage.goto("/settings/system/status");
      const issue = testPage.getByTestId("system-health-issue-office_retention_threshold:runs");
      await expect(issue).toBeVisible({ timeout: 15_000 });
      await expect(issue).toContainText("over its threshold");

      await testPage.goto("/settings/system/storage?tab=office-retention");
      const retainedRuns = testPage.getByTestId("retention-retained-runs");
      await expect(retainedRuns).toBeVisible();
      await expect(retainedRuns).toContainText(String(expectedRetained));
    } finally {
      await testPage.goto("/settings/system/storage?tab=office-retention");
      await testPage.getByTestId("retention-advanced-settings").locator("summary").click();
      await testPage.getByTestId("retention-runs-warn-rows").fill(originalWarnRows);
      await saveChanges(testPage);
    }
  });
});

// @covers AC-OFFICE-RUN-HISTORY-RETENTION-004.10
test("preserves the acknowledged policy after leaving and reentering Storage", async ({
  testPage,
}) => {
  await proveRetentionRefreshOrdering(testPage, false);
});
