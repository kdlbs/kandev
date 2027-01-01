import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { test, expect } from "../../fixtures/test-base";
import {
  seedInboxPRAttention,
  seedManySnoozedPRAttention,
  captureInboxThemes,
} from "../../helpers/inbox-pr-attention";
// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.1, .7, .8, .16
test("opens grouped PR task on phone without horizontal overflow", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await seedInboxPRAttention(apiClient, seedData);
  await testPage.goto("/needs-you-inbox");
  const row = testPage.getByTestId("pr-attention-row").filter({ hasText: task.title });
  await expect(row).toBeVisible();
  const capture = new PrAssetCapture(testPage, `${__dirname}/mobile-inbox-pr-attention.spec.ts`, {
    captureKey: "scenario-1",
  });
  await captureInboxThemes(testPage, capture, "mobile-pr-rows");
  const open = row.getByRole("link", { name: "Open task" });
  const box = await open.boundingBox();
  expect(box?.height).toBeGreaterThanOrEqual(44);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  await open.tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}`));
});
// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.11, .13, .16
test("keeps recovery controls reachable when PR reads fail on phone", async ({ testPage }) => {
  await testPage.route("**/api/v1/github/inbox-attention?*", (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/json",
      body: JSON.stringify({ error: "unavailable" }),
    }),
  );
  await testPage.goto("/needs-you-inbox");
  const notice = testPage.getByTestId("pr-attention-status");
  await expect(notice).toHaveAttribute("data-read-status", "error");
  const capture = new PrAssetCapture(testPage, `${__dirname}/mobile-inbox-pr-attention.spec.ts`, {
    captureKey: "scenario-2",
  });
  await captureInboxThemes(testPage, capture, "mobile-pr-status-unavailable");
  await notice.getByRole("button", { name: "Hide" }).tap();
  const details = notice.getByRole("button", { name: "Details" });
  await expect(details).toBeFocused();
  await details.tap();
  const retry = notice.getByRole("button", { name: "Retry" });
  await expect(retry).toBeVisible();
  expect((await retry.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
});

// UI response fixture; canonical earlier-head persistence is covered by the backend regression.
test("wraps qualified earlier-head context on phone", async ({ testPage, apiClient, seedData }) => {
  await seedInboxPRAttention(apiClient, seedData);
  await testPage.route("**/api/v1/github/inbox-attention?*", async (route) => {
    const response = await route.fetch();
    const body =
      (await response.json()) as import("../../../lib/types/pr-attention").PRAttentionPage;
    body.complete = false;
    for (const task of body.tasks)
      for (const pr of task.prs)
        for (const reason of pr.reasons) {
          reason.stale = true;
          reason.previous_head_sha = "123456789abcdef";
        }
    await route.fulfill({ response, json: body });
  });
  await testPage.setViewportSize({ width: 320, height: 640 });
  await testPage.goto("/needs-you-inbox");
  const qualification = testPage.getByText("Commit 1234567; current status unknown").first();
  await expect(qualification).toBeVisible();
  expect(
    await qualification.evaluate((label) => {
      const text = label.closest('[data-testid="inbox-row-text"]')!;
      const content = label.getBoundingClientRect();
      const bounds = text.getBoundingClientRect();
      return (
        content.top >= bounds.top &&
        content.bottom <= bounds.bottom &&
        content.left >= bounds.left &&
        content.right <= bounds.right
      );
    }),
  ).toBe(true);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  const capture = new PrAssetCapture(testPage, `${__dirname}/mobile-inbox-pr-attention.spec.ts`, {
    captureKey: "previous-head",
  });
  await captureInboxThemes(testPage, capture, "mobile-pr-previous-head");
});

test("loads and restores a later Snoozed PR page on phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedManySnoozedPRAttention(apiClient, seedData);
  await testPage.goto("/needs-you-inbox?tab=snoozed");
  const rows = testPage.getByTestId("pr-attention-row");
  await expect(testPage.getByTestId("inbox-tab-snoozed-badge")).toHaveText("51");
  await expect(rows).toHaveCount(50, { timeout: 30_000 });
  const loadMore = testPage.getByTestId("pr-attention-hidden-load-more");
  await expect(loadMore).toBeVisible();
  expect((await loadMore.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await loadMore.tap();

  const laterRow = rows.filter({
    has: testPage.getByText(fixture.targetTitle, { exact: true }),
  });
  await expect(laterRow).toBeVisible({ timeout: 30_000 });
  await expect(rows).toHaveCount(51);
  await laterRow.getByTestId("inbox-restore").tap();
  await expect(laterRow).toHaveCount(0, { timeout: 30_000 });
  await expect(rows).toHaveCount(50);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
});
