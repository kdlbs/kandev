import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import { waitForHttp } from "../../helpers/causal-waits";
import { expectTouchControl } from "../../helpers/control-sizing";
import type { PRStats } from "../../../lib/types/github";

const dates = ["2026-01-04", "2026-02-05", "2026-02-17"];
const labels = [
  "PRs Created",
  "PRs Reviewed",
  "Comments",
  "CI Pass Rate",
  "Approval Rate",
  "Avg Time to Merge",
];
const ranges = { week: "7 days", month: "30 days", all: "All time" };
type Range = keyof typeof ranges;

function stats(count: number): PRStats {
  return {
    total_prs_created: count,
    total_prs_reviewed: count,
    total_comments: count * 2,
    ci_pass_rate: count ? 1 / count : 0,
    approval_rate: count ? 1 / count : 0,
    avg_time_to_merge_hours: count * 3,
    prs_by_day: dates.slice(dates.length - count).map((date) => ({ date, count: 1 })),
  };
}

async function checkCards(panel: Locator, count: number) {
  const rate = ["0%", "100%", "50%", "33%"][count];
  const values = [count, count, count * 2, rate, rate, count ? `${count * 3}h` : "< 1h"];
  for (const [index, label] of labels.entries()) {
    const card = panel.locator('[data-slot="card"]').filter({ hasText: label });
    await expect(card.getByText(String(values[index]), { exact: true })).toBeVisible();
  }
  await expect(panel.locator("[title]")).toHaveCount(count);
  if (!count) {
    await expect(panel.getByText("PRs by Day")).toHaveCount(0);
    return;
  }
  for (const date of dates.slice(-count)) {
    await expect(panel.getByTitle(`${date}: 1 PR`, { exact: true })).toBeVisible();
  }
}

export async function checkGitHubRanges(page: Page, workspaceId: string, info: TestInfo) {
  const phone = info.project.name === "mobile-chrome";
  const panel = page.locator("#github + *");
  const capture = async (state: string) => {
    if (phone)
      await page.locator("#github").evaluate((el) => el.scrollIntoView({ block: "start" }));
    else await panel.scrollIntoViewIfNeeded();
    await page.screenshot({
      scale: "css",
      path: info.outputPath(`${phone ? "phone" : "desktop"}-${state}.png`),
    });
  };
  const path = /^\/api\/v1\/github\/stats$/;
  let mode: "normal" | "empty" | "error" = "normal";
  let phoneRangeMenuChecked = false;
  const gate = Promise.withResolvers<void>();
  let hold = false;
  await page.route("**/api/v1/github/stats?*", async (route) => {
    const range = new URL(route.request().url()).searchParams.get("range");
    if (hold) await gate.promise;
    if (mode === "error") return route.fulfill({ status: 500, json: { error: "unavailable" } });
    const count = { week: 1, month: 2, all: 3 }[range as Range] ?? 3;
    await route.fulfill({ json: stats(mode === "empty" ? 0 : count) });
  });

  async function read(range: Range, navigate?: () => Promise<unknown>) {
    const button = page.getByRole("radio", { name: ranges[range], exact: true });
    const rangeTrigger = page.getByTestId("stats-range-menu-trigger");
    const response = waitForHttp(page, "GET", path);
    if (navigate) await navigate();
    else if (phone) {
      await rangeTrigger.tap();
      await expect(rangeTrigger).toHaveAttribute("aria-expanded", "true");
      if (!phoneRangeMenuChecked) {
        for (const label of Object.values(ranges)) {
          const option = page.getByRole("menuitemradio", { name: label, exact: true });
          await expect(option).toBeVisible();
          await expectTouchControl(option, `date range ${label}`);
        }
        await page.screenshot({ path: info.outputPath("phone-period-menu.png") });
        phoneRangeMenuChecked = true;
      }
      await page.getByRole("menuitemradio", { name: ranges[range], exact: true }).tap();
    } else await button.click();
    if (hold) {
      try {
        await expect(panel.getByRole("status")).toBeVisible();
        await expect(panel.getByText(labels[0])).toHaveCount(0);
        await capture("loading");
      } finally {
        hold = false;
        gate.resolve();
      }
    }
    const query = new URL((await response).url()).searchParams;
    expect(query.get("workspace_id")).toBe(workspaceId);
    expect(query.get("range")).toBe(range);
    if (phone) {
      await expect(rangeTrigger).toContainText(ranges[range]);
      await expect(rangeTrigger).toBeInViewport({ ratio: 1 });
    } else {
      await expect(button).toBeChecked();
      await expect(page.getByRole("group", { name: "Date range" })).toBeInViewport({ ratio: 1 });
    }
    if (!phone && !navigate) await expect(button).toBeFocused();
  }

  await read("month", () => page.goto(`/stats?workspaceId=${workspaceId}`));
  await checkCards(panel, 2);
  await capture("month");
  hold = true;
  await read("week");
  await checkCards(panel, 1);
  await capture("week");
  await read("week", () => page.reload());
  await checkCards(panel, 1);
  await read("all");
  await checkCards(panel, 3);
  await capture("all");
  mode = "empty";
  await read("month");
  await checkCards(panel, 0);
  await capture("empty");
  mode = "error";
  await read("week");
  await expect(panel).toHaveText("No stats available yet.");
  await capture("error");
  mode = "normal";
  await read("month");
  await checkCards(panel, 2);
  await capture("recovered");
}
