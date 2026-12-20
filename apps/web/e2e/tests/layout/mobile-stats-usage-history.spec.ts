import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { retainedReport, retainedRow } from "../../../app/stats/token-usage.test-helpers";
import type { Locator, Page } from "@playwright/test";
import {
  exerciseCollectorRetention,
  exerciseProjectionRecovery,
} from "../../helpers/usage-history-browser";
import { exerciseNativeRetention } from "../../helpers/usage-history-native";

async function assertCopyStatsFullyVisible(page: Page, button: Locator) {
  await expect(button).toBeVisible();
  const bounds = await button.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const textRange = document.createRange();
    textRange.selectNodeContents(element);
    const text = textRange.getBoundingClientRect();
    const hit = document.elementFromPoint(
      Math.max(0, text.right - 1),
      (text.top + text.bottom) / 2,
    );
    return {
      buttonLeft: box.left,
      buttonRight: box.right,
      buttonTop: box.top,
      buttonBottom: box.bottom,
      textLeft: text.left,
      textRight: text.right,
      textWidth: text.width,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
      textHit: hit !== null && element.contains(hit),
    };
  });
  expect(bounds.buttonLeft).toBeGreaterThanOrEqual(-1);
  expect(bounds.buttonRight).toBeLessThanOrEqual(bounds.viewportWidth + 1);
  expect(bounds.buttonTop).toBeGreaterThanOrEqual(-1);
  expect(bounds.buttonBottom).toBeLessThanOrEqual(bounds.viewportHeight + 1);
  expect(bounds.textWidth).toBeGreaterThan(20);
  expect(bounds.textLeft).toBeGreaterThanOrEqual(bounds.buttonLeft - 1);
  expect(bounds.textRight).toBeLessThanOrEqual(bounds.buttonRight + 1);
  expect(bounds.textRight).toBeLessThanOrEqual(bounds.viewportWidth + 1);
  expect(bounds.textHit).toBe(true);
  expect(await page.evaluate(() => window.scrollX)).toBe(0);
}

test.describe("Phone retained usage presentation", () => {
  test.describe.configure({ retries: 0 });

  test("keeps overview Copy Stats fully visible at 393 px", async ({
    testPage,
    seedData,
  }, testInfo) => {
    await testPage.setViewportSize({ width: 393, height: 844 });
    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}&range=week`);

    const copyButton = testPage.getByRole("button", { name: "Copy Stats", exact: true });
    await assertCopyStatsFullyVisible(testPage, copyButton);
    await testPage.screenshot({
      path: testInfo.outputPath("phone-stats-overview-copy-button.png"),
    });
    await testPage.setViewportSize({ width: 1280, height: 800 });
    await expect(testPage.getByTestId("stats-mobile-actions")).toBeHidden();
    await assertCopyStatsFullyVisible(testPage, copyButton);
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
        cost_subcents: 9_945,
        total_tokens: 89_436_836,
        amounts_decimal: { cost_subcents: "9945", total_tokens: "89436836" },
      }),
      retainedRow({
        key: "phone-chart-model-b-dec-15",
        period: "2026-12-15",
        model: "model-b",
        cost_subcents: 306_467,
        total_tokens: 56_050_930,
        amounts_decimal: { cost_subcents: "306467", total_tokens: "56050930" },
      }),
      retainedRow({
        key: "phone-chart-model-c-dec-16",
        period: "2026-12-16",
        model: "model-c",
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

    await assertCopyStatsFullyVisible(
      testPage,
      testPage.getByRole("button", { name: "Copy Stats", exact: true }),
    );
    const trend = testPage.getByTestId("token-usage-trend");
    await expect(trend.locator('[title="$31.6412"]')).toHaveCount(1);
    await trend.getByRole("tab", { name: "Tokens", exact: true }).tap();
    await expect(trend.locator('[title="145,487,766"]')).toHaveCount(1);
    await trend.getByRole("tab", { name: "Weekly", exact: true }).tap();
    await expect(trend.locator('[title="145,487,866"]')).toHaveCount(1);
    await trend.getByRole("tab", { name: "Monthly", exact: true }).tap();
    await expect(trend.locator('[title="145,487,866"]')).toHaveCount(1);
    await testPage.screenshot({ path: testInfo.outputPath("phone-usage-chart.png") });

    const breakdown = testPage.getByTestId("token-usage-breakdown");
    await breakdown.getByRole("combobox", { name: "View", exact: true }).tap();
    await testPage.getByRole("option", { name: "Daily", exact: true }).tap();
    await trend.getByRole("tab", { name: "Tokens", exact: true }).tap();
    await expect(trend.locator('[title="145,487,766"]')).toHaveCount(1);

    await testPage.setViewportSize({ width: 1280, height: 800 });
    await expect(testPage.getByTestId("token-usage-mobile-actions")).toBeHidden();
    await assertCopyStatsFullyVisible(
      testPage,
      testPage.getByTestId("token-usage-topbar-actions").getByRole("button", {
        name: "Copy Stats",
        exact: true,
      }),
    );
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

    const range = testPage.getByRole("group", { name: "Date range", exact: true });
    await expect(range).toBeVisible();
    await expect(range.getByRole("radio", { name: "Last Week", exact: true })).toBeVisible();
    await expect(range.getByRole("radio", { name: "Last Month", exact: true })).toBeVisible();
    await expect(range.getByRole("radio", { name: "All Time", exact: true })).toBeVisible();
    await expect(
      testPage.getByText(
        "Some usage has no date coverage, so daily and monthly views may be incomplete.",
      ),
    ).toBeVisible();
    const rangeBox = await range.boundingBox();
    if (!rangeBox) throw new Error("Phone date range control is not rendered");
    expect(rangeBox.x).toBeGreaterThanOrEqual(0);
    expect(rangeBox.x + rangeBox.width).toBeLessThanOrEqual(393);
    for (const control of await range.getByRole("radio").all()) {
      const box = await control.boundingBox();
      if (!box) throw new Error("Phone date range option is not rendered");
      expect(box.height).toBeGreaterThanOrEqual(44);
      expect(box.x + box.width).toBeLessThanOrEqual(393);
    }
    await expect(testPage.getByTestId("token-usage-summary")).toContainText("Less than $0.0001");
    await assertCopyStatsFullyVisible(
      testPage,
      testPage.getByRole("button", { name: "Copy Stats", exact: true }),
    );
    await testPage.screenshot({ path: testInfo.outputPath("phone-usage-range.png") });

    let keyboardReachedRange = false;
    for (let index = 0; index < 24; index += 1) {
      await testPage.keyboard.press("Tab");
      const activeLabel = await testPage.evaluate(() => {
        const active = document.activeElement as HTMLElement | null;
        return active?.closest('[data-testid="token-usage-mobile-range"]')
          ? (active.textContent?.trim() ?? "")
          : "";
      });
      if (activeLabel === "Last Week") {
        keyboardReachedRange = true;
        break;
      }
    }
    expect(keyboardReachedRange).toBe(true);
    await testPage.keyboard.press("ArrowRight");
    const activeRangeLabel = () =>
      testPage.evaluate(() => {
        const active = document.activeElement as HTMLElement | null;
        return active?.closest('[data-testid="token-usage-mobile-range"]')
          ? (active.textContent?.trim() ?? "")
          : "";
      });
    await expect.poll(activeRangeLabel).toBe("Last Month");
    await testPage.keyboard.press("ArrowRight");
    await expect.poll(activeRangeLabel).toBe("All Time");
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
    const mobileCopyButton = testPage.getByTestId("token-usage-mobile-copy-button");
    await expect(mobileCopyButton).toBeEnabled();
    await mobileCopyButton.focus();
    await expect(mobileCopyButton).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain("Total tokens:");

    await range.getByRole("radio", { name: "Last Month", exact: true }).tap();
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
    await assertCopyStatsFullyVisible(
      testPage,
      testPage.getByRole("button", { name: "Copy Stats", exact: true }),
    );
    const breakdown = testPage.getByTestId("token-usage-breakdown");
    await breakdown.getByRole("combobox", { name: "View", exact: true }).tap();
    await testPage.getByRole("option", { name: "Tasks", exact: true }).tap();
    const row = breakdown.getByTestId("token-usage-mobile-row");
    const summary = row.locator("summary");
    await expect(summary).toContainText("Deleted task");
    await expect(summary).toContainText("9,007,199,254,740,993");
    await summary.tap();
    await expect(row).toHaveAttribute("open");
    const details = row.getByTestId("token-usage-details");
    for (const text of [
      "Mixed users",
      "Unknown",
      "exact-model-id",
      "agent-client-a",
      "Asia/Kathmandu",
      "Source calendar. Exact rebucketing is unavailable.",
    ]) {
      await expect(details.getByText(text, { exact: true }).first()).toBeVisible();
    }
    await expect(row.locator("a")).toHaveCount(0);
    for (const control of [
      summary,
      breakdown.getByRole("combobox", { name: "Sort", exact: true }),
      breakdown.getByRole("button", { name: "Next page", exact: true }),
    ]) {
      const box = await control.boundingBox();
      if (!box) throw new Error("Retained usage touch control is not rendered");
      expect(box.height).toBeGreaterThanOrEqual(44);
    }
    await summary.focus();
    await testPage.keyboard.press("Enter");
    await expect(row).not.toHaveAttribute("open");
    await expect(summary).toBeFocused();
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
    const copyButton = testPage.getByRole("button", { name: "Copy Stats", exact: true });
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
