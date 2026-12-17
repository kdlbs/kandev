import path from "node:path";
import { waitForFiniteAnimations } from "../helpers/animations";
import { test, expect } from "../fixtures/test-base";
import { AutomationsPage } from "../pages/automations-page";

test.describe("Automations export on mobile", () => {
  test("export control meets the mobile touch target and downloads on tap", async ({
    testPage,
    seedData,
    backend,
  }) => {
    const automations = new AutomationsPage(testPage, seedData.workspaceId);
    await automations.goto();
    await expect(automations.emptyState).toBeVisible({ timeout: 10_000 });
    const more = testPage.getByTestId("automation-transfer-menu");
    await expect(more).toBeVisible();
    const newAutomationBox = (await automations.newAutomationButton.boundingBox())!;
    const moreBox = (await more.boundingBox())!;
    expect(moreBox.height).toBeGreaterThanOrEqual(44);
    expect(newAutomationBox.height).toBeCloseTo(moreBox.height, 1);
    await more.tap();
    await expect(automations.exportButton).toBeEnabled();
    await waitForFiniteAnimations(testPage.getByRole("menu"));
    expect((await automations.exportButton.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    const downloadPromise = testPage.waitForEvent("download");
    await automations.exportButton.tap();
    const download = await downloadPromise;

    expect(download.suggestedFilename()).toBe("kandev-automations.zip");
    await download.saveAs(path.join(backend.tmpDir, `export-mobile-${Date.now()}.zip`));
  });
});
