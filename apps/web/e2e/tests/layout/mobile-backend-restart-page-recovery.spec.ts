import { expect, test } from "../../fixtures/test-base";
import {
  expectUntouchedPageReloadsOnce,
  isMarkedDocument,
  markDocument,
  openSettledPage,
  restartUnderPage,
} from "../../helpers/backend-restart-page";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

test.describe("Mobile backend restart page recovery", () => {
  test("reloads an untouched page once without showing a notice", async ({ testPage, backend }) => {
    test.setTimeout(120_000);
    await expectUntouchedPageReloadsOnce(testPage, backend);
  });

  // @covers AC-UI-APPLICATION-RECOVERY-NOTICES-001.5
  test("keeps the touch action beside the text without horizontal overflow", async ({
    testPage,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await openSettledPage(testPage, "/stats");
    await testPage.locator("main").first().tap();
    await markDocument(testPage);

    await restartUnderPage(testPage, backend);

    const notice = testPage.getByTestId("backend-reload-required-alert");
    await expect(notice).toBeVisible();
    expect(await isMarkedDocument(testPage)).toBe(true);
    const action = notice.getByRole("button", { name: "Reload" });
    for (const width of [393, 320]) {
      await testPage.setViewportSize({ width, height: 727 });
      const [actionBox, textBox, noticeBox, mainBox] = await Promise.all([
        action.boundingBox(),
        notice.locator("p").boundingBox(),
        notice.boundingBox(),
        testPage.locator("main").first().boundingBox(),
      ]);
      expect(actionBox!.height).toBeGreaterThanOrEqual(44);
      expect(actionBox!.x).toBeGreaterThanOrEqual(textBox!.x + textBox!.width);
      expect(noticeBox!.y + noticeBox!.height).toBeLessThanOrEqual(mainBox!.y + 1);
      await assertNoDocumentHorizontalOverflow(testPage, `backend restart notice at ${width}px`);
      if (width === 393) {
        await prCapture.screenshot("mobile-backend-restart-page-recovery", {
          caption: "Compact phone notice after Kandev restarts",
        });
      }
    }

    await action.tap();
    await expect(testPage.getByTestId("app-shell")).toBeVisible();
    await expect(notice).toHaveCount(0, { timeout: 30_000 });
  });
});
