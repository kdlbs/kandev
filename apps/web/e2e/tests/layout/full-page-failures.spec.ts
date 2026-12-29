import { expect, test } from "../../fixtures/test-base";
import {
  expectErrorDetailsCopied,
  expectOfflinePageRecovers,
  openFailedRoute,
  openFailedStartup,
} from "../../helpers/full-page-failures";

test.describe("Full-page failures", () => {
  test("explains a startup failure", async ({ testPage, prCapture }) => {
    await openFailedStartup(testPage);
    await prCapture.screenshot("startup-failure-desktop", {
      caption: "Kandev could not start",
    });
  });

  test("keeps navigation and copies details after a route failure", async ({
    testPage,
    prCapture,
  }) => {
    const recovery = await openFailedRoute(testPage);
    await expect(testPage.getByTestId("app-sidebar")).toBeVisible();
    await expectErrorDetailsCopied(testPage);
    await prCapture.screenshot("route-failure-desktop", { caption: "One page crashed" });

    await testPage.getByTestId("app-sidebar").getByRole("link", { name: "Home" }).click();
    await expect(recovery).toHaveCount(0);
  });

  test("recovers from the offline page when Kandev is ready", async ({ testPage, prCapture }) => {
    await expectOfflinePageRecovers(testPage, async () => {
      await prCapture.screenshot("offline-desktop", { caption: "Kandev cannot be reached" });
    });
  });
});
