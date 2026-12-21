import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { resizeColumnViaSplitview } from "../../helpers/dockview-resize";
import { checkDownload, checkGeometry, EXPECTED, openDownloadPlan } from "./plan-download-helpers";

test("downloads the current Plan draft on desktop", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await openDownloadPlan(testPage, apiClient, seedData, false);
  await checkGeometry(testPage, false);
  await prCapture.screenshot("plan-download-desktop", {
    caption: "Download the current Plan draft on desktop.",
  });
  await checkDownload(testPage, false);
  await testPage.setViewportSize({ width: 768, height: 900 });
  await checkGeometry(testPage, false);
});

test("keeps the Plan actions contained on a narrow fine-pointer phone", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 375, height: 812 });
  await openDownloadPlan(testPage, apiClient, seedData, true);
  await checkGeometry(testPage, true);
  await prCapture.screenshot("plan-fine-pointer-phone");
});

test("keeps every Plan action reachable at the narrow desktop panel width", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1366, height: 900 });
  const { panel, taskId } = await openDownloadPlan(testPage, apiClient, seedData, false);
  await expect
    .poll(() => apiClient.getTaskPlan(taskId).then((plan) => plan?.content), { timeout: 30_000 })
    .toBe(EXPECTED);
  expect(await resizeColumnViaSplitview(testPage, "right", 180)).toBe(180);
  await expect.poll(async () => Math.round((await panel.boundingBox())?.width ?? 0)).toBe(180);

  const implement = panel.getByTestId("plan-toolbar-implement-button");
  const menu = panel.getByTestId("plan-toolbar-implement-menu-trigger");
  const download = panel.getByRole("button", { name: "Download", exact: true });
  const history = panel.getByTestId("plan-rewind-button");
  const actions = download.locator("xpath=..");
  await expect(actions).toBeInViewport({ ratio: 1 });
  expect(await actions.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(true);
  await actions.hover();
  await testPage.mouse.wheel(200, 0);
  await expect.poll(() => actions.evaluate((element) => element.scrollLeft)).toBeGreaterThan(0);
  await testPage.mouse.wheel(-200, 0);
  await expect.poll(() => actions.evaluate((element) => element.scrollLeft)).toBe(0);
  await expect(implement).toBeEnabled();
  await expect(menu).toBeEnabled();
  await expect(history).toBeEnabled();
  await implement.focus();
  for (const control of [implement, menu, download, history]) {
    await expectFocusedAction(control, actions);
    if (control === menu) {
      await testPage.keyboard.press("Enter");
      const freshMenuItem = testPage.getByTestId("plan-toolbar-implement-fresh-menu-item");
      await expect(freshMenuItem).toBeVisible();
      await expect(freshMenuItem).toBeFocused();
      await testPage.keyboard.press("Escape");
      await expect(menu).toBeFocused();
    }
    if (control !== history) await testPage.keyboard.press("Tab");
  }
  await prCapture.screenshot("plan-download-narrow", {
    caption: "The narrow Plan header scrolls to keep its actions reachable.",
  });
  await testPage.keyboard.press("Enter");
  await expect(testPage.getByTestId("plan-revisions-popover")).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(history).toBeFocused();
  for (const control of [download, menu, implement]) {
    await testPage.keyboard.press("Shift+Tab");
    await expectFocusedAction(control, actions);
  }
  await checkDownload(testPage, false);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
});

async function expectFocusedAction(control: Locator, actions: Locator) {
  await expect(control).toBeFocused();
  await expect(control).toBeInViewport();
  const { clipped, hit } = await actions.evaluate((row) => {
    const button = row.querySelector(":focus")!;
    const rect = button.getBoundingClientRect();
    const bounds = row.getBoundingClientRect();
    const center = document.elementFromPoint(
      rect.left + rect.width / 2,
      rect.top + rect.height / 2,
    );
    return {
      clipped: Math.max(
        bounds.left - rect.left,
        rect.right - bounds.right,
        bounds.top - rect.top,
        rect.bottom - bounds.bottom,
      ),
      hit: button.contains(center),
    };
  });
  // Scroll offsets round to whole pixels even when button widths are fractional.
  expect(clipped).toBeLessThanOrEqual(0.5);
  expect(hit).toBe(true);
}
