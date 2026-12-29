import { expect, test } from "../../fixtures/test-base";
import {
  expectUntouchedPageReloadsOnce,
  isMarkedDocument,
  markDocument,
  openSettledPage,
  restartUnderPage,
} from "../../helpers/backend-restart-page";

test.describe("Backend restart page recovery", () => {
  // @covers AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.13
  test("reloads an untouched page once without showing a notice", async ({ testPage, backend }) => {
    test.setTimeout(120_000);
    await expectUntouchedPageReloadsOnce(testPage, backend);
  });

  // @covers AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.7, AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.14
  test("keeps typed text and shows one compact notice on a touched page", async ({
    testPage,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await openSettledPage(testPage, "/tasks");
    const search = testPage.getByPlaceholder("Search tasks...");
    await search.fill("unsent text");
    await markDocument(testPage);

    await restartUnderPage(testPage, backend);

    const notice = testPage.getByTestId("backend-reload-required-alert");
    await expect(notice).toBeVisible();
    await expect(notice).toContainText("Kandev restarted");
    await expect(notice).toContainText("Unsaved edits on this page will be lost.");
    await expect(search).toHaveValue("unsent text");
    expect(await isMarkedDocument(testPage)).toBe(true);
    expect((await notice.boundingBox())?.height).toBeLessThanOrEqual(40);
    await prCapture.screenshot("backend-restart-page-recovery-desktop", {
      caption: "Compact notice after Kandev restarts under a page in use",
    });

    await notice.getByRole("button", { name: "Reload" }).click();
    await expect(testPage.getByTestId("app-shell")).toBeVisible();
    await expect(notice).toHaveCount(0, { timeout: 30_000 });
    expect(await isMarkedDocument(testPage)).toBe(false);
  });
});
