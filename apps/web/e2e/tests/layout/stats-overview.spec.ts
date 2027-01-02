import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  clearUsageHistoryOverride,
  setUsageHistoryInSettings,
} from "../../helpers/usage-history-startup";
import { installOverviewRoutes } from "./stats-overview-helpers";

test.describe("Statistics Overview", () => {
  test.describe.configure({ retries: 0 });

  test("shows totals, calendar, sortable repositories and task time with isolated cost recovery", async ({
    testPage,
    seedData,
    prCapture,
  }) => {
    const state = await installOverviewRoutes(testPage, seedData.workspaceId, {
      costInitiallyAvailable: false,
    });
    const dailyRead = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/daily-activity$`),
      { predicate: (response) => new URL(response.url()).searchParams.get("days") === "112" },
    );
    const failedCostRead = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/token-usage$`),
      { predicate: (response) => response.status() === 503 },
    );

    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);
    await Promise.all([dailyRead, failedCostRead]);

    const totals = testPage.getByTestId("stats-overview-totals");
    await expect(totals).toContainText("of 10");
    await expect(totals).toContainText("2h");
    await expect(totals).toContainText("+280");
    await expect(totals).toContainText("−42");
    await expect(totals).toContainText("Unavailable");
    await expect(testPage.getByRole("button", { name: "Copy", exact: true })).toBeEnabled();
    await prCapture.screenshot("stats-overview-cost-failed", {
      caption: "Statistics Overview with a failed optional cost read",
    });

    state.setCostAvailable(true);
    const recoveredCostRead = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/token-usage$`),
      { predicate: (response) => response.ok() },
    );
    await totals.getByRole("button", { name: "Retry", exact: true }).click();
    await recoveredCostRead;
    await expect(totals).toContainText("$1.23");

    const chart = testPage.getByTestId("stats-completed-chart");
    const chartCanvas = chart.locator('[data-slot="chart"]');
    await expect(chart.getByRole("button", { name: "Week", exact: true })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await chart.getByRole("button", { name: "Week", exact: true }).click();
    await expect(chartCanvas).toHaveAttribute("aria-label", "Completed tasks by Week");
    await chart.getByRole("button", { name: "Month", exact: true }).click();
    await expect(chartCanvas).toHaveAttribute("aria-label", "Completed tasks by Month");

    await testPage.getByRole("radio", { name: "30 days", exact: true }).click();
    await expect(testPage).toHaveURL(/range=month/);
    expect(state.dailyRequests).toBe(1);

    const repositories = testPage.getByTestId("stats-repositories");
    const repoRows = repositories.locator("tbody tr");
    await expect(repoRows.first()).toContainText("zeta-api");
    await repositories.getByRole("button", { name: "Sort by Repository", exact: true }).click();
    await expect(repoRows.first()).toContainText("alpha-core");

    const taskTimes = testPage.getByTestId("stats-tasks-by-time");
    await taskTimes.getByRole("button", { name: "Quickest", exact: true }).click();
    await expect(taskTimes.locator("li").first()).toContainText("Quick agent task");

    const grid = testPage.getByRole("grid", { name: "Activity in the last 16 weeks" });
    const firstWeekday = grid.getByRole("button", { name: /^Monday, January 5, 2026/ });
    await firstWeekday.focus();
    await testPage.keyboard.press("ArrowRight");
    await expect(grid.getByRole("button", { name: /^Monday, January 12, 2026/ })).toBeFocused();
    await expect(testPage.getByTestId("stats-activity-latest-cell")).toBeInViewport({ ratio: 1 });

    await prCapture.screenshot("stats-overview-desktop", {
      caption: "Statistics Overview on desktop with sortable repository and task time sections",
    });
  });

  test("keeps independent cost and code totals available when global stats fail", async ({
    testPage,
    seedData,
  }) => {
    const state = await installOverviewRoutes(testPage, seedData.workspaceId, {
      globalInitiallyAvailable: false,
    });
    const failedGlobalRead = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/global(?:\\?|$)`),
      { predicate: (response) => response.status() === 503 },
    );

    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);
    await failedGlobalRead;

    const totals = testPage.getByTestId("stats-overview-totals");
    await expect(totals).toContainText("Unavailable");
    await expect(totals).toContainText("$1.23");
    await expect(totals).toContainText("+280");
    const retry = testPage.getByRole("button", { name: "Retry", exact: true });
    await expect(retry).toBeVisible();

    state.setGlobalAvailable(true);
    const recoveredGlobalRead = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${seedData.workspaceId}/stats/global(?:\\?|$)`),
      { predicate: (response) => response.ok() },
    );
    await retry.click();
    await recoveredGlobalRead;
    await expect(totals).toContainText("6");
  });

  test("keeps zero completion periods without drawing bars", async ({
    testPage,
    seedData,
    prCapture,
  }) => {
    await installOverviewRoutes(testPage, seedData.workspaceId, { emptyCompletions: true });
    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);

    const chart = testPage.getByTestId("stats-completed-chart");
    await expect(chart).toContainText("No tasks were completed in this period.");
    const visibleBars = await chart
      .locator(".recharts-rectangle")
      .evaluateAll((bars) => bars.filter((bar) => bar.getBoundingClientRect().height > 0).length);
    expect(visibleBars).toBe(0);
    await prCapture.screenshot("stats-overview-empty-period", {
      caption: "Statistics Overview with a completed task period containing only zeroes",
    });
  });

  test("omits cost when usage history is turned off", async ({
    testPage,
    seedData,
    apiClient,
    backend,
  }) => {
    const state = await installOverviewRoutes(testPage, seedData.workspaceId);
    try {
      await setUsageHistoryInSettings(testPage, false, false);
      await backend.restart();
      await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}`);
      await expect(testPage.getByTestId("stats-overview-totals")).toBeVisible();
      await expect(testPage.getByTestId("stats-overview-cost-total")).toHaveCount(0);
      expect(state.costRequests).toBe(0);
    } finally {
      await clearUsageHistoryOverride(apiClient, backend);
      await backend.restart();
    }
  });
});

test.describe("Portuguese Overview cost tile", () => {
  test.use({ locale: "pt-PT", timezoneId: "Europe/Lisbon" });

  test("keeps Unavailable and Retry inside the 1280px cost tile", async ({
    testPage,
    seedData,
    backend,
  }) => {
    await testPage
      .context()
      .addCookies([{ name: "kandev_locale", value: "pt-pt", url: backend.frontendUrl }]);
    await testPage.setViewportSize({ width: 1280, height: 800 });
    await installOverviewRoutes(testPage, seedData.workspaceId, { costInitiallyAvailable: false });
    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);

    await expect(testPage.locator("html")).toHaveAttribute("lang", "pt-pt");
    const cost = testPage.getByTestId("stats-overview-cost-total");
    await expect(cost).toContainText("Indisponível");
    const retry = cost.getByRole("button", { name: "Tentar novamente", exact: true });
    await expect(retry).toBeVisible();
    await expect(retry).toHaveAttribute("aria-describedby", "stats-overview-cost-error");
    await expect(cost.locator("#stats-overview-cost-error > span")).toHaveClass(/sr-only/);
    await expect(cost.getByText("Falha ao carregar a secção", { exact: true })).toBeHidden();

    const tileBounds = await cost.boundingBox();
    const retryBounds = await retry.boundingBox();
    expect(tileBounds).not.toBeNull();
    expect(retryBounds).not.toBeNull();
    expect(retryBounds!.x).toBeGreaterThanOrEqual(tileBounds!.x);
    expect(retryBounds!.x + retryBounds!.width).toBeLessThanOrEqual(
      tileBounds!.x + tileBounds!.width,
    );
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
  });
});
