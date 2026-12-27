import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";

async function openToolbarPanel(
  page: import("@playwright/test").Page,
  panel: "filter" | "display",
) {
  const trigger = page.getByTestId(`task-listing-${panel}-button`);
  await trigger.focus();
  await page.keyboard.press("Enter");
  const content = page.getByTestId(`task-listing-${panel}-content`);
  await expect(content).toBeVisible();
  return { trigger, content };
}

test.describe("Display settings groups", () => {
  test("starts collapsed, expands independently, and resets after dismiss", async ({
    testPage,
  }) => {
    await testPage.goto("/");
    const { trigger: filterTrigger, content: filterContent } = await openToolbarPanel(
      testPage,
      "filter",
    );

    await expect(filterContent.getByTestId("display-settings-filters-toggle")).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    await expect(filterContent.getByTestId("display-workflow-filter")).toHaveCount(0);

    await expandDisplaySettingsGroup(testPage, "filters");
    await expect(filterContent.getByTestId("display-workflow-filter")).toBeVisible();
    await expect(filterContent.getByTestId("display-settings-sort-toggle")).toHaveCount(0);

    await testPage.keyboard.press("Escape");
    await expect(filterContent).toHaveCount(0);
    await expect(filterTrigger).toBeFocused();

    const { trigger: displayTrigger, content: displayContent } = await openToolbarPanel(
      testPage,
      "display",
    );
    for (const group of ["sort", "preview", "card-details"] as const) {
      await expect(displayContent.getByTestId(`display-settings-${group}-toggle`)).toHaveAttribute(
        "aria-expanded",
        "false",
      );
    }
    await expect(displayContent.getByTestId("display-board-sort")).toHaveCount(0);

    await expandDisplaySettingsGroup(testPage, "sort");
    await expect(displayContent.getByTestId("display-board-sort")).toBeVisible();
    await expect(displayContent.getByTestId("display-settings-preview-toggle")).toHaveAttribute(
      "aria-expanded",
      "false",
    );

    await testPage.keyboard.press("Escape");
    await expect(displayContent).toHaveCount(0);
    await expect(displayTrigger).toBeFocused();

    await displayTrigger.click();
    await expect(displayContent.getByTestId("display-settings-sort-toggle")).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    await expect(displayContent.getByTestId("display-board-sort")).toHaveCount(0);
  });

  test("supports keyboard activation and keeps the compact panel scrollable", async ({
    testPage,
  }) => {
    await testPage.setViewportSize({ width: 820, height: 360 });
    await testPage.goto("/");
    const { trigger, content } = await openToolbarPanel(testPage, "filter");

    const filtersToggle = content.getByTestId("display-settings-filters-toggle");
    await filtersToggle.focus();
    await testPage.keyboard.press("Enter");
    await expect(filtersToggle).toHaveAttribute("aria-expanded", "true");

    const workflowAll = testPage.getByTestId("display-workflow-filter-all");
    const repositoryAll = testPage.getByTestId("display-repository-filter-all");
    const workflowOptions = testPage.locator('[data-testid^="display-workflow-filter-option-"]');
    const repositoryOptions = testPage.locator(
      '[data-testid^="display-repository-filter-option-"]',
    );
    const criticalFilter = testPage.getByTestId("display-priority-filter-option-critical");
    await testPage.keyboard.press("Tab");
    await expect(workflowAll).toBeFocused();
    for (let i = 0; i < (await workflowOptions.count()); i++) {
      await testPage.keyboard.press("Tab");
      await expect(workflowOptions.nth(i)).toBeFocused();
    }
    await testPage.keyboard.press("Tab");
    await expect(repositoryAll).toBeFocused();
    for (let i = 0; i < (await repositoryOptions.count()); i++) {
      await testPage.keyboard.press("Tab");
      await expect(repositoryOptions.nth(i)).toBeFocused();
    }
    await testPage.keyboard.press("Tab");
    await expect(criticalFilter).toBeFocused();
    await testPage.keyboard.press("Space");
    await expect(criticalFilter).toHaveAttribute("data-state", "checked");

    for (const token of ["high", "medium", "low"] as const) {
      await testPage.keyboard.press("Tab");
      await expect(content.getByTestId(`display-priority-filter-option-${token}`)).toBeVisible();
    }
    const panel = content;
    await expect
      .poll(() => panel.evaluate((element) => element.scrollHeight > element.clientHeight))
      .toBe(true);
    await assertNoDocumentHorizontalOverflow(testPage, "compact display settings");
    await testPage.keyboard.press("Escape");
    await expect(trigger).toBeFocused();

    const display = await openToolbarPanel(testPage, "display");
    const sortToggle = display.content.getByTestId("display-settings-sort-toggle");
    await sortToggle.focus();
    await testPage.keyboard.press("Enter");
    await expect(sortToggle).toHaveAttribute("aria-expanded", "true");
    const boardSort = display.content.getByTestId("display-board-sort");
    await expect(boardSort).toBeVisible();
  });

  test("keeps the workflow filter reachable on desktop Threads", async ({ testPage }) => {
    await testPage.goto("/threads");

    const trigger = testPage.getByTestId("display-button");
    await expect(trigger).toBeVisible();
    await trigger.click();
    await expect(testPage.getByTestId("display-settings-content")).toBeVisible();
    await expect(testPage.getByTestId("display-settings-sort-toggle")).toHaveCount(0);
    await expect(testPage.getByTestId("display-settings-preview-toggle")).toHaveCount(0);

    await expandDisplaySettingsGroup(testPage, "filters");
    await expect(testPage.getByTestId("display-workflow-filter")).toBeVisible();
  });
});
