import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";

test("mobile Stats exposes a touch-sized retry and recovers a failed section", async ({
  testPage,
  seedData,
}) => {
  await testPage.clock.install();
  let dailyRequests = 0;
  // Keep the outage active across automatic and foreground reads until manual recovery.
  await testPage.route("**/api/v1/**", async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname !== `/api/v1/workspaces/${seedData.workspaceId}/stats/daily-activity`) {
      await route.continue();
      return;
    }
    dailyRequests += 1;
    const dailyAvailable = await testPage.evaluate(
      () => document.documentElement.dataset.e2eStatsRetry === "requested",
    );
    if (!dailyAvailable) {
      await route.fulfill({
        status: 503,
        headers: { "Retry-After": "300" },
        contentType: "application/json",
        json: { error: "statistics are busy", error_code: "analytics_busy" },
      });
      return;
    }
    await route.continue();
  });

  const failedDailyRead = waitForHttp(
    testPage,
    "GET",
    new RegExp(`^/api/v1/workspaces/${seedData.workspaceId}/stats/daily-activity$`),
    { predicate: (response) => response.status() === 503 },
  );
  await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}`);
  await failedDailyRead;
  const status = testPage.getByRole("status").filter({ hasText: "Statistics" }).first();
  await expect(status).toBeVisible();
  const retry = status.getByRole("button", { name: "Retry", exact: true });
  // Automatic retries must not end the outage before the manual retry is tested.
  const requestsBeforeRetry = dailyRequests;
  await testPage.clock.fastForward(301_000);
  await expect.poll(() => dailyRequests).toBeGreaterThan(requestsBeforeRetry);
  await expect(retry).toBeVisible();
  const retryBox = await retry.boundingBox();
  if (!retryBox) throw new Error("mobile Stats retry control is not visible");
  expect(retryBox.height).toBeGreaterThanOrEqual(44);

  const recoveredDailyRead = waitForHttp(
    testPage,
    "GET",
    new RegExp(`^/api/v1/workspaces/${seedData.workspaceId}/stats/daily-activity$`),
    { predicate: (response) => response.ok() },
  );
  await expect(retry).toBeEnabled();
  await retry.evaluate((button) => {
    button.addEventListener(
      "click",
      () => {
        document.documentElement.dataset.e2eStatsRetry = "requested";
      },
      { capture: true, once: true },
    );
  });
  await retry.tap();
  await recoveredDailyRead;
  await expect(status).toHaveCount(0);
  await testPage.getByTestId("stats-actions-menu-trigger").tap();
  await expect(testPage.getByRole("menuitem", { name: "Copy Stats", exact: true })).toBeEnabled();
  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});
