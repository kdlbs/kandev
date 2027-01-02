import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { retainedReport, retainedRow } from "../../../app/stats/token-usage.test-helpers";
import type { Locator, Page } from "@playwright/test";
import {
  exerciseCollectorRetention,
  exerciseProjectionRecovery,
} from "../../helpers/usage-history-browser";
import { exerciseNativeRetention } from "../../helpers/usage-history-native";

async function assertToolbarControlFullyVisible(page: Page, button: Locator) {
  await expect(button).toBeVisible();
  const bounds = await button.evaluate((element) => {
    const box = element.getBoundingClientRect();
    return {
      buttonLeft: box.left,
      buttonRight: box.right,
      buttonTop: box.top,
      buttonBottom: box.bottom,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
    };
  });
  expect(bounds.buttonLeft).toBeGreaterThanOrEqual(-1);
  expect(bounds.buttonRight).toBeLessThanOrEqual(bounds.viewportWidth + 1);
  expect(bounds.buttonTop).toBeGreaterThanOrEqual(-1);
  expect(bounds.buttonBottom).toBeLessThanOrEqual(bounds.viewportHeight + 1);
  expect(await page.evaluate(() => window.scrollX)).toBe(0);
}

test.describe("Phone retained usage presentation", () => {
  test.describe.configure({ retries: 0 });

  test("keeps the overview period and actions available at 393 px", async ({
    testPage,
    seedData,
  }, testInfo) => {
    await testPage.setViewportSize({ width: 393, height: 844 });
    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);

    const rangeButton = testPage.getByTestId("stats-range-menu-trigger");
    const actionsButton = testPage.getByTestId("stats-actions-menu-trigger");
    await assertToolbarControlFullyVisible(testPage, rangeButton);
    await assertToolbarControlFullyVisible(testPage, actionsButton);
    await actionsButton.tap();
    await expect(testPage.getByRole("menuitem", { name: "Copy Stats" })).toBeVisible();
    await testPage.keyboard.press("Escape");
    await testPage.screenshot({
      path: testInfo.outputPath("phone-stats-overview-copy-button.png"),
    });
    await testPage.setViewportSize({ width: 1280, height: 800 });
    await expect(testPage.getByTestId("stats-mobile-navigation")).toBeHidden();
    await expect(actionsButton).toBeHidden();
    await expect(testPage.getByRole("button", { name: "Copy Stats", exact: true })).toBeVisible();
    await testPage.screenshot({
      path: testInfo.outputPath("desktop-stats-overview-copy-button.png"),
    });
  });

  // @covers AC-COSTS-TOKEN-USAGE-004.13
  test("reconciles chart amounts across pages, metrics, and table views", async ({
    testPage,
    seedData,
  }, testInfo) => {
    const datedRows = [
      retainedRow({
        key: "phone-chart-model-a-dec-15",
        period: "2026-12-15",
        model: "model-a",
        calendar: "UTC",
        cost_subcents: 9_945,
        total_tokens: 89_436_836,
        amounts_decimal: { cost_subcents: "9945", total_tokens: "89436836" },
      }),
      retainedRow({
        key: "phone-chart-model-b-dec-15",
        period: "2026-12-15",
        model: "model-a",
        calendar: "Asia/Tokyo",
        cost_subcents: 306_467,
        total_tokens: 56_050_930,
        amounts_decimal: { cost_subcents: "306467", total_tokens: "56050930" },
      }),
      retainedRow({
        key: "phone-chart-model-c-dec-16",
        period: "2026-12-15",
        model: "model-a",
        calendar: "America/New_York",
        cost_subcents: 100,
        total_tokens: 100,
        amounts_decimal: { cost_subcents: "100", total_tokens: "100" },
      }),
    ];
    const totals = retainedRow({ cost_subcents: 316_512, total_tokens: 145_487_866 });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", async (route) => {
      const query = new URL(route.request().url()).searchParams;
      const offset = Number(query.get("offset") ?? 0);
      if (query.get("group") === "day" && query.get("limit") === "1000") {
        const rows = offset === 0 ? datedRows.slice(0, 2) : datedRows.slice(2);
        await route.fulfill({
          json: retainedReport({
            rows,
            totals,
            total_rows: datedRows.length,
            has_more: offset === 0,
          }),
        });
        return;
      }
      await route.fulfill({
        json: retainedReport({ rows: datedRows, totals, total_rows: datedRows.length }),
      });
    });
    const firstTrendPage = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return (
          query.get("group") === "day" &&
          query.get("limit") === "1000" &&
          query.get("offset") === "0"
        );
      },
    });
    const secondTrendPage = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return (
          query.get("group") === "day" &&
          query.get("limit") === "1000" &&
          query.get("offset") === "2"
        );
      },
    });

    await testPage.setViewportSize({ width: 393, height: 844 });
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=all`);
    await Promise.all([firstTrendPage, secondTrendPage]);

    await assertToolbarControlFullyVisible(
      testPage,
      testPage.getByTestId("stats-actions-menu-trigger"),
    );
    const trend = testPage.getByTestId("token-usage-trend");
    const chartRows = trend.getByTestId("token-usage-chart-table").locator("tbody tr");
    await expect(chartRows).toHaveCount(1);
    await expect(chartRows).toContainText("$31.6512");
    await trend.getByRole("button", { name: "Tokens", exact: true }).tap();
    await expect(chartRows).toContainText("145,487,866");
    await trend.getByRole("button", { name: "Weekly", exact: true }).tap();
    await expect(chartRows).toContainText("145,487,866");
    await trend.getByRole("button", { name: "Monthly", exact: true }).tap();
    await expect(chartRows).toContainText("145,487,866");
    await testPage.screenshot({ path: testInfo.outputPath("phone-token-usage-models.png") });
    await testPage.screenshot({ path: testInfo.outputPath("phone-usage-chart.png") });

    const breakdown = testPage.getByTestId("token-usage-breakdown");
    await breakdown.getByRole("combobox", { name: "View", exact: true }).tap();
    await testPage.getByRole("option", { name: "Days", exact: true }).tap();
    await trend.getByRole("button", { name: "Tokens", exact: true }).tap();
    await expect(chartRows).toContainText("145,487,866");

    await testPage.setViewportSize({ width: 1280, height: 800 });
    await expect(testPage.getByTestId("stats-actions-menu-trigger")).toBeHidden();
    await expect(testPage.getByRole("button", { name: "Copy Stats", exact: true })).toBeVisible();
    await assertToolbarControlFullyVisible(testPage, testPage.getByTestId("token-usage-topbar"));
    await testPage.screenshot({ path: testInfo.outputPath("desktop-usage-chart-copy-button.png") });
  });

  // @covers AC-COSTS-TOKEN-USAGE-004.14
  test("fits date ranges at 393 px and supports keyboard and touch with a coverage gap", async ({
    testPage,
    seedData,
  }, testInfo) => {
    await testPage.setViewportSize({ width: 393, height: 844 });
    const smallRate = retainedRow({ effective_cost_per_million: 0.000001 });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", (route) =>
      route.fulfill({
        json: retainedReport({
          rows: [smallRate],
          totals: smallRate,
          dated_coverage: true,
          undated_coverage: true,
        }),
      }),
    );
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=week`);

    const range = testPage.getByTestId("stats-range-menu-trigger");
    await expect(range).toBeVisible();
    await expect(range).toContainText("7 days");
    await range.tap();
    for (const label of ["7 days", "30 days", "All time"]) {
      const option = testPage.getByRole("menuitemradio", { name: label, exact: true });
      await expect(option).toBeVisible();
      await expect
        .poll(async () => (await option.boundingBox())?.height ?? 0)
        .toBeGreaterThanOrEqual(44);
      const box = await option.boundingBox();
      if (!box) throw new Error("Phone date range option is not rendered");
      expect(box.x + box.width).toBeLessThanOrEqual(393);
    }
    await testPage.keyboard.press("Escape");
    const rangeBox = await range.boundingBox();
    if (!rangeBox) throw new Error("Phone date range control is not rendered");
    expect(rangeBox.x).toBeGreaterThanOrEqual(0);
    expect(rangeBox.x + rangeBox.width).toBeLessThanOrEqual(393);
    await expect(testPage.getByTestId("token-usage-summary")).toContainText("$1.2345");
    const partialData = testPage.getByTestId("token-usage-partial-data");
    await expect(partialData).toHaveCount(1);
    await partialData.getByRole("button").tap();
    const partialSheet = testPage.getByTestId("token-usage-details-sheet");
    await expect(partialSheet).toContainText(
      "Some usage has no date coverage, so daily and monthly views may be incomplete.",
    );
    await assertToolbarControlFullyVisible(
      testPage,
      testPage.getByTestId("stats-actions-menu-trigger"),
    );
    await testPage.screenshot({ path: testInfo.outputPath("phone-usage-range.png") });
    await partialSheet.getByRole("button", { name: "Close", exact: true }).tap();

    await range.focus();
    await testPage.keyboard.press("Enter");
    const lastWeek = testPage.getByRole("menuitemradio", { name: "7 days", exact: true });
    await expect(lastWeek).toBeFocused();
    await testPage.keyboard.press("ArrowDown");
    const lastMonth = testPage.getByRole("menuitemradio", { name: "30 days", exact: true });
    await expect(lastMonth).toBeFocused();
    await testPage.keyboard.press("ArrowDown");
    const allTime = testPage.getByRole("menuitemradio", { name: "All time", exact: true });
    await expect(allTime).toBeFocused();
    await testPage.keyboard.press("Space");
    await expect.poll(() => new URL(testPage.url()).searchParams.get("range")).toBe("all");
    await testPage.evaluate(() =>
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) => {
            (window as Window & { usageCopy?: string }).usageCopy = text;
          },
        },
      }),
    );
    const actionsButton = testPage.getByTestId("stats-actions-menu-trigger");
    await actionsButton.focus();
    await testPage.keyboard.press("Enter");
    const mobileCopyButton = testPage.getByRole("menuitem", { name: "Copy Stats", exact: true });
    await expect(mobileCopyButton).toBeEnabled();
    await mobileCopyButton.focus();
    await expect(mobileCopyButton).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain("Total tokens:");

    await range.tap();
    await testPage.getByRole("menuitemradio", { name: "30 days", exact: true }).tap();
    await expect.poll(() => new URL(testPage.url()).searchParams.get("range")).toBe("month");
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  test("exposes exact retained amounts and actor details with touch controls, focus and contained scrolling", async ({
    testPage,
    seedData,
  }) => {
    const deleted = retainedRow({
      total_tokens: null,
      input_tokens: null,
      amounts_decimal: { total_tokens: "9007199254740993", input_tokens: "9007199254740961" },
    });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", (route) =>
      route.fulfill({ json: retainedReport({ rows: [deleted], totals: deleted }) }),
    );
    await testPage.setViewportSize({ width: 393, height: 844 });
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}`);
    await assertToolbarControlFullyVisible(
      testPage,
      testPage.getByTestId("stats-actions-menu-trigger"),
    );
    const breakdown = testPage.getByTestId("token-usage-breakdown");
    await breakdown.getByRole("combobox", { name: "View", exact: true }).tap();
    await testPage.getByRole("option", { name: "Tasks", exact: true }).tap();
    const row = breakdown.getByTestId("token-usage-mobile-row").filter({ hasText: "Deleted task" });
    await expect(row).toContainText("9,007,199,254,740,993");
    await row.tap();
    const details = testPage.getByTestId("token-usage-details-sheet");
    await expect(details).toBeVisible();
    await details.getByText("Sources and coverage", { exact: true }).tap();
    for (const text of [
      "Mixed users",
      "Unknown",
      "exact-model-id",
      "agent-client-a",
      "Asia/Kathmandu",
      "Source calendar. Exact rebucketing is unavailable.",
    ]) {
      await expect(
        details.getByTestId("token-usage-details").getByText(text, { exact: true }).first(),
      ).toBeVisible();
    }
    await expect(row.locator("a")).toHaveCount(0);
    await testPage.keyboard.press("Escape");
    await expect(details).toBeHidden();
    await expect(row).toBeFocused();
    for (const control of [
      row,
      breakdown.getByRole("combobox", { name: "Sort", exact: true }),
      breakdown.getByRole("button", { name: "Next page", exact: true }),
    ]) {
      const box = await control.boundingBox();
      if (!box) throw new Error("Retained usage touch control is not rendered");
      expect(box.height).toBeGreaterThanOrEqual(44);
    }
    await testPage.evaluate(() =>
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) => {
            (window as Window & { usageCopy?: string }).usageCopy = text;
          },
        },
      }),
    );
    const actionsButton = testPage.getByTestId("stats-actions-menu-trigger");
    await actionsButton.tap();
    const copyButton = testPage.getByRole("menuitem", { name: "Copy Stats", exact: true });
    await expect(copyButton).toBeEnabled();
    await copyButton.tap();
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain("Total tokens: 9,007,199,254,740,993");
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
    await expect(testPage.getByTestId("token-usage-scroll-body")).toHaveCSS("overflow-y", "auto");
  });
});

test("phone: real collector retention and correction keep totals and details usable", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await exerciseCollectorRetention(testPage, apiClient, seedData, true);
});

test("phone: real preparing history and a later rebuild keep complete values", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await exerciseProjectionRecovery(testPage, apiClient, seedData, false);
});

test("phone: native retained totals survive pruning and unavailable sessions have no broken link", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  await exerciseNativeRetention(testPage, apiClient, seedData, backend, true);
});
