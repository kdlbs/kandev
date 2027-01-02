import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { installOverviewRoutes } from "./stats-overview-helpers";

test.use({ locale: "en-US", timezoneId: "UTC" });

test("keeps Overview values reachable by touch on a phone", async ({
  testPage,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  await testPage.setViewportSize({ width: 393, height: 844 });
  const state = await installOverviewRoutes(testPage, seedData.workspaceId);
  const dailyRead = waitForHttp(
    testPage,
    "GET",
    new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/daily-activity$`),
    { predicate: (response) => new URL(response.url()).searchParams.get("days") === "112" },
  );

  await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);
  await dailyRead;
  const chart = testPage.getByTestId("stats-completed-chart");
  for (const unit of ["Day", "Week", "Month"]) {
    const control = chart.getByRole("button", { name: unit, exact: true });
    await expect(control).toBeVisible();
    const bounds = await control.boundingBox();
    expect(bounds?.height).toBeGreaterThanOrEqual(44);
    await control.tap();
  }
  const firstBar = chart.locator(".recharts-rectangle").first();
  await firstBar.tap();
  await expect(chart.locator(".recharts-tooltip-wrapper")).toContainText("completed");

  const grid = testPage.getByRole("grid", { name: "Activity in the last 16 weeks" });
  const firstDay = grid.getByRole("button", { name: /^Monday, January 5, 2026/ });
  const dayBounds = await firstDay.boundingBox();
  expect(dayBounds?.height).toBeLessThan(44);
  expect(dayBounds?.width).toBeLessThan(44);
  const newestCell = testPage.getByTestId("stats-activity-latest-cell");
  await newestCell.scrollIntoViewIfNeeded();
  await expect(newestCell).toBeInViewport({ ratio: 1 });
  const gridBounds = await grid.boundingBox();
  expect(gridBounds).not.toBeNull();
  await testPage.touchscreen.tap(
    gridBounds!.x + gridBounds!.width - 3,
    gridBounds!.y + gridBounds!.height / 2,
  );
  await expect(
    testPage.getByTestId("stats-activity-grid").locator("[aria-live=polite]"),
  ).toContainText("2026");

  const repositories = testPage.getByTestId("stats-repositories");
  await repositories.getByRole("combobox", { name: "Sort repositories" }).tap();
  await testPage.getByRole("option", { name: "Repository", exact: true }).tap();
  await expect(repositories.getByTestId("stats-repository-row").first()).toContainText(
    "alpha-core",
  );
  await testPage.getByTestId("stats-tasks-by-time").getByRole("button", { name: "Quickest" }).tap();
  await expect(testPage.getByTestId("stats-tasks-by-time").locator("li").first()).toContainText(
    "Quick agent task",
  );

  await testPage.getByTestId("stats-actions-menu-trigger").tap();
  await expect(testPage.getByRole("menuitem", { name: "Copy", exact: true })).toBeEnabled();
  await testPage.keyboard.press("Escape");
  const totals = testPage.getByTestId("stats-overview-totals");
  await totals.evaluate((element) => element.scrollIntoView({ block: "start", behavior: "auto" }));
  const totalsBounds = await totals.boundingBox();
  expect(totalsBounds?.y).toBeGreaterThanOrEqual(0);
  expect(totalsBounds?.y).toBeLessThan(180);
  await prCapture.screenshot("stats-overview-phone", {
    caption:
      "Statistics Overview on a phone with touch accessible chart, activity and table values",
  });
  expect(state.dailyRequests).toBe(1);
  expect(
    await testPage.evaluate(() => {
      const root = document.scrollingElement ?? document.documentElement;
      return root.scrollWidth > root.clientWidth + 1;
    }),
  ).toBe(false);
});
