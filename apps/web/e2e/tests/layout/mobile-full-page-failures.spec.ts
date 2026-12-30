import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import {
  expectErrorDetailsCopied,
  expectOfflinePageRecovers,
  openFailedRoute,
  openFailedStartup,
} from "../../helpers/full-page-failures";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

async function expectTouchActions(page: Page, names: string[]) {
  for (const name of names) {
    const box = await page.getByRole("button", { name, exact: true }).boundingBox();
    expect(box?.height, `${name} touch target`).toBeGreaterThanOrEqual(44);
  }
  await assertNoDocumentHorizontalOverflow(page, "mobile full-page failure");
}

test.describe("Mobile full-page failures", () => {
  test("explains a startup failure", async ({ testPage, prCapture }) => {
    await openFailedStartup(testPage);
    await expectTouchActions(testPage, ["Reload"]);
    await prCapture.screenshot("startup-failure-mobile", { caption: "Kandev could not start" });
  });

  test("copies details after a route failure", async ({ testPage, prCapture }) => {
    await openFailedRoute(testPage);
    await expectTouchActions(testPage, ["Copy error details", "Reload"]);
    await expectErrorDetailsCopied(testPage);
    await prCapture.screenshot("route-failure-mobile", { caption: "One page crashed" });
  });

  test("recovers from the offline page when Kandev is ready", async ({ testPage, prCapture }) => {
    await expectOfflinePageRecovers(testPage, async () => {
      await expectTouchActions(testPage, ["Try now"]);
      await prCapture.screenshot("offline-mobile", { caption: "Kandev cannot be reached" });
    });
  });
});
