import { test, expect } from "../../fixtures/test-base";
import { openAllDiskUsage } from "../../helpers/storage-maintenance";
import {
  analyzeStorageAndWait,
  assertWorkspaceStorageDiscoveryFixtureIsUnchanged,
  readWorkspaceStorageSummary,
  seedWorkspaceStorageBaseline,
  seedWorkspaceStorageDiscovery,
} from "../../helpers/workspace-storage-discovery";

test.describe("Mobile workspace storage discovery", () => {
  // @covers AC-SYSTEM-PAGE-STORAGE-MAINTENANCE-001.7
  // @covers AC-SYSTEM-PAGE-STORAGE-MAINTENANCE-001.9
  // @covers AC-SYSTEM-PAGE-STORAGE-MAINTENANCE-001.10
  test("measures a marked workspace beside an unrelated checkout by touch", async ({
    testPage,
    backend,
  }) => {
    const baselineFixture = seedWorkspaceStorageBaseline(backend.tmpDir);
    try {
      await testPage.goto("/settings/system/storage");
      await openAllDiskUsage(testPage);
      await expect(testPage.getByTestId("storage-overview-card")).toBeVisible();

      await analyzeStorageAndWait(testPage, "tap");
      const baseline = await readWorkspaceStorageSummary(testPage);
      expect(baseline.total_bytes).toBeGreaterThanOrEqual(baselineFixture.expectedBytes);

      const fixture = seedWorkspaceStorageDiscovery(backend.tmpDir);
      try {
        await analyzeStorageAndWait(testPage, "tap");
        const workspaces = await readWorkspaceStorageSummary(testPage);
        expect(workspaces.total_bytes).toBe(baseline.total_bytes + fixture.expectedBytes);
        expect(workspaces.warnings).toContain(
          `unclassified task directory kept: ${fixture.checkoutRoot}`,
        );

        const workspaceResource = testPage.getByTestId("storage-resource-workspaces");
        const workspaceTrigger = testPage.getByTestId("storage-resource-workspaces-trigger");
        await expect(workspaceTrigger).toContainText("Task workspaces");
        await expect(workspaceTrigger).toContainText("GB");
        await workspaceTrigger.tap();
        await expect(workspaceTrigger).toHaveAttribute("aria-expanded", "true");
        await expect(workspaceResource).toContainText("Task workspaces");
        await expect
          .poll(() =>
            testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
          )
          .toBe(true);
        assertWorkspaceStorageDiscoveryFixtureIsUnchanged(fixture);
      } finally {
        fixture.cleanup();
      }
    } finally {
      baselineFixture.cleanup();
    }
  });
});
