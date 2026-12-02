import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { test, expect } from "../../fixtures/test-base";
import { seedInboxPRAttention, captureInboxThemes } from "../../helpers/inbox-pr-attention";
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
  const capture = new PrAssetCapture(testPage, `${__dirname}/mobile-inbox-pr-attention.spec.ts`);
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
  const capture = new PrAssetCapture(testPage, `${__dirname}/mobile-inbox-pr-attention.spec.ts`);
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
