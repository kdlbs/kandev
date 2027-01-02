import { expect, test } from "../../fixtures/test-base";
import {
  expectPhoneAction,
  expectTouchControl,
  expectTouchSquareControl,
} from "../../helpers/control-sizing";
import { checkGitHubRanges } from "./stats-github-range-helpers";

async function topbarScrollChain(page: import("@playwright/test").Page) {
  return page.getByTestId("stats-topbar").evaluate((topbar) => {
    const chain = [];
    let node: HTMLElement | null = topbar;
    while (node) {
      const style = window.getComputedStyle(node);
      chain.push({
        tag: node.tagName.toLowerCase(),
        testId: node.dataset.testid ?? "",
        scrollTop: node.scrollTop,
        scrollHeight: node.scrollHeight,
        clientHeight: node.clientHeight,
        overflowY: style.overflowY,
      });
      node = node.parentElement;
    }
    const bounds = topbar.getBoundingClientRect();
    return {
      chain,
      topbar: { x: bounds.x, y: bounds.y, width: bounds.width, height: bounds.height },
    };
  });
}

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1 through .3
test("GitHub cards and chart follow the Stats range", async ({ testPage, seedData }, info) => {
  await checkGitHubRanges(testPage, seedData.workspaceId, info);

  const afterAnchorScroll = await topbarScrollChain(testPage);
  try {
    for (const width of [320, 360, 390, 768, 820, 1024]) {
      await testPage.setViewportSize({ width, height: 740 });
      if (width < 1024) {
        const actions = testPage.getByTestId("stats-actions-menu-trigger");
        const range = testPage.getByTestId("stats-range-menu-trigger");
        if (width < 768) {
          await expectPhoneAction(actions);
          await expectPhoneAction(range);
        } else {
          await expectTouchSquareControl(actions);
          await expectTouchSquareControl(range);
        }
        await expect(range).toContainText("30 days");
        await expect(actions).toBeInViewport({ ratio: 1 });
        await expect(range).toBeInViewport({ ratio: 1 });
      } else {
        const copy = testPage.getByRole("button", { name: "Copy Stats", exact: true });
        const range = testPage.getByRole("group", { name: "Date range", exact: true });
        await expectTouchControl(copy, "copy stats");
        await expectTouchControl(range, "date range");
        await expect(testPage.getByRole("radio", { name: "30 days", exact: true })).toBeChecked();
        await expect(copy).toBeInViewport({ ratio: 1 });
        await expect(range).toBeInViewport({ ratio: 1 });
      }
      const documentWidth = await testPage.evaluate(() => ({
        client: document.documentElement.clientWidth,
        scroll: document.documentElement.scrollWidth,
      }));
      expect(documentWidth.scroll).toBeLessThanOrEqual(documentWidth.client);
    }
  } catch (error) {
    console.error(
      "Stats topbar scroll diagnostics",
      JSON.stringify({ afterAnchorScroll, atFailure: await topbarScrollChain(testPage) }),
    );
    throw error;
  }
});
