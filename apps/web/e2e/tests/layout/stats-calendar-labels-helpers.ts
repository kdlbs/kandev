import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { waitForHttp } from "../../helpers/causal-waits";
import type { CompletedTaskActivityDTO, DailyActivityDTO } from "../../../lib/types/http";

const completedActivity: CompletedTaskActivityDTO[] = [
  { date: "2025-12-31", completed_tasks: 2 },
  { date: "2026-01-01", completed_tasks: 3 },
  { date: "2026-01-05", completed_tasks: 4 },
];
const dailyActivity: DailyActivityDTO[] = [
  { date: "2026-01-01", turn_count: 2, message_count: 3, task_count: 1 },
  ...["2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05"].map((date) => ({
    date,
    turn_count: 0,
    message_count: 0,
    task_count: 0,
  })),
];

// Literal oracles describe the API calendar keys, independently of Date formatting.
const buckets = [
  { name: "Day", labels: ["Dec 31"], counts: [2], visibleBars: 3 },
  { name: "Week", labels: ["Dec 29"], counts: [5], points: 2, visibleBars: 2 },
  { name: "Month", labels: ["Dec 2025"], counts: [2], points: 2, visibleBars: 2 },
];

export async function openCalendarStats(
  page: Page,
  backend: BackendContext,
  workspaceId: string,
  timezoneId: string,
): Promise<Locator> {
  await page.addInitScript((port) => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    window.__KANDEV_API_PORT = port;
  }, String(backend.port));
  const prefix = `/api/v1/workspaces/${workspaceId}/stats`;
  await page.route("**/api/v1/**", async (route) => {
    const pathname = new URL(route.request().url()).pathname;
    if (pathname === `${prefix}/completed-activity`) {
      await route.fulfill({ json: completedActivity });
    } else if (pathname === `${prefix}/daily-activity`) {
      await route.fulfill({ json: dailyActivity });
    } else {
      await route.continue();
    }
  });
  const completedRead = waitForHttp(page, "GET", new RegExp(`^${prefix}/completed-activity$`));
  const dailyRead = waitForHttp(page, "GET", new RegExp(`^${prefix}/daily-activity$`));
  await page.goto(`${backend.frontendUrl}/stats?workspaceId=${workspaceId}`);
  const [completedResponse, dailyResponse] = await Promise.all([completedRead, dailyRead]);
  expect(completedResponse.ok()).toBe(true);
  expect(await completedResponse.json()).toEqual(completedActivity);
  expect(dailyResponse.ok()).toBe(true);
  expect(await dailyResponse.json()).toEqual(dailyActivity);
  expect(await page.evaluate(() => navigator.language)).toBe("en-US");
  expect(await page.evaluate(() => Intl.DateTimeFormat().resolvedOptions().timeZone)).toBe(
    timezoneId,
  );
  const chart = page.getByTestId("stats-completed-chart");
  await expect(chart).toBeVisible();
  return chart;
}

export async function assertCalendarBuckets(page: Page, card: Locator, touch = false) {
  const chart = card.locator('[data-slot="chart"]');
  for (const bucket of buckets) {
    const control = card.getByRole("button", { name: bucket.name, exact: true });
    await expect(control).toHaveCount(1);
    if (touch) await control.tap();
    else await control.click();
    await expect(chart).toHaveAttribute("aria-label", `Completed tasks by ${bucket.name}`);
    const bars = chart.locator(".recharts-rectangle");
    await expect(bars).toHaveCount(bucket.visibleBars);
    const positiveBars = await bars.evaluateAll(
      (elements) => elements.filter((element) => element.getBoundingClientRect().height > 0).length,
    );
    expect(positiveBars).toBe(bucket.visibleBars);
    if (!touch) {
      await page.mouse.move(0, 0);
      await bars.first().hover();
      const tooltip = chart.locator(".recharts-tooltip-wrapper");
      await expect(tooltip).toContainText(bucket.labels[0]!);
      await expect(tooltip).toContainText(`${bucket.counts[0]} completed`);
    }
  }
}

export async function assertActivityCalendarDate(page: Page) {
  const activity = page.getByTestId("stats-activity-grid");
  await expect(activity).toBeVisible();
  const days = activity.getByRole("button", {
    name: "Thursday, January 1, 2026: 2 turns, 3 messages, 1 task",
  });
  await expect(days).toHaveCount(1);
  await expect(activity.getByRole("grid", { name: "Activity in the last 16 weeks" })).toBeVisible();
  await days.click();
  await expect(activity.locator("[aria-live=polite]")).toContainText("January 1, 2026");
  await expect(activity.locator("[aria-live=polite]")).toContainText("2 turns, 3 messages, 1 task");
}
