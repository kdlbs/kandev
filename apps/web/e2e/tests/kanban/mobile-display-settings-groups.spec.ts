import { expect, test } from "../../fixtures/test-base";
import {
  assertNoDocumentHorizontalOverflow,
  assertNoDescendantOverflowsRight,
} from "../../helpers/layout-assertions";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";
import { expectTouchControl } from "../../helpers/control-sizing";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

const PRIORITY_TOKENS = ["critical", "high", "medium", "low"] as const;

async function openMobileMenu(page: import("@playwright/test").Page) {
  await page.getByTestId("mobile-topbar-page-context").tap();
  const card = page.getByTestId("mobile-home-menu-card");
  await card.waitFor({ state: "visible" });
  return card;
}

async function closeMobileMenu(page: import("@playwright/test").Page) {
  const card = page.getByTestId("mobile-home-menu-card");
  await expect(async () => {
    if ((await card.count()) > 0) await page.keyboard.press("Escape");
    await expect(card).toHaveCount(0, { timeout: 1_000 });
  }).toPass({ timeout: 15_000 });
}

test.describe("Mobile display settings groups", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      kanban_sort: "created_desc",
      kanban_priority_filter_tokens: [],
    });
  });

  test("uses independent collapsed groups with touch sized controls and one drawer scroll owner", async ({
    testPage,
  }) => {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    const card = await openMobileMenu(testPage);

    for (const group of ["filters", "sort", "preview", "card-details"] as const) {
      await expect(card.getByTestId(`mobile-display-settings-${group}-toggle`)).toHaveAttribute(
        "aria-expanded",
        "false",
      );
    }
    await expect(card.getByTestId("mobile-board-sort")).toHaveCount(0);

    await expandDisplaySettingsGroup(testPage, "filters", "mobile");
    await expandDisplaySettingsGroup(testPage, "sort", "mobile");
    await expandDisplaySettingsGroup(testPage, "preview", "mobile");
    await expandDisplaySettingsGroup(testPage, "card-details", "mobile");

    await expect(card.getByTestId("mobile-board-sort")).toBeVisible();
    await expect(card.getByTestId("mobile-display-preview-toggle")).toBeVisible();
    const cardDetails = card.getByTestId("mobile-kanban-card-details-toggle");
    await expect(cardDetails).toBeVisible();
    for (const token of PRIORITY_TOKENS) {
      const option = card.getByTestId(`mobile-priority-filter-option-${token}`);
      await expect(option).toBeVisible();
      await expectTouchControl(option.locator("xpath=.."));
    }
    await expectTouchControl(card.getByTestId("mobile-display-settings-filters-toggle"));
    await expectTouchControl(card.getByTestId("mobile-display-settings-sort-toggle"));
    await expectTouchControl(card.getByTestId("mobile-display-settings-preview-toggle"));
    await expectTouchControl(card.getByTestId("mobile-board-sort"));
    await expectTouchControl(card.getByTestId("mobile-display-preview-toggle").locator("xpath=.."));
    await expectTouchControl(cardDetails.locator("xpath=.."));

    const scroll = testPage.getByTestId("mobile-home-menu-scroll");
    await expect(scroll).toHaveCSS("overflow-y", "auto");
    await expect
      .poll(() => scroll.evaluate((element) => element.scrollHeight >= element.clientHeight))
      .toBe(true);
    await assertNoDescendantOverflowsRight(card, "mobile display settings drawer");
    await assertNoDocumentHorizontalOverflow(testPage, "mobile display settings");

    await closeMobileMenu(testPage);
    const reopened = await openMobileMenu(testPage);
    await expect(reopened.getByTestId("mobile-display-settings-filters-toggle")).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    await expect(reopened.getByTestId("mobile-board-sort")).toHaveCount(0);
    await expect(
      reopened.getByTestId("mobile-display-settings-card-details-toggle"),
    ).toHaveAttribute("aria-expanded", "false");
  });

  test("remembers the Board card details choice after reload", async ({ testPage }) => {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    let card = await openMobileMenu(testPage);
    await expandDisplaySettingsGroup(testPage, "card-details", "mobile");
    const checkbox = card.getByTestId("mobile-kanban-card-details-toggle");
    await expect(checkbox).toHaveAttribute("data-state", "checked");
    await checkbox.tap();
    await expect(checkbox).toHaveAttribute("data-state", "unchecked");
    await testPage.reload();

    card = await openMobileMenu(testPage);
    await expandDisplaySettingsGroup(testPage, "card-details", "mobile");
    await expect(card.getByTestId("mobile-kanban-card-details-toggle")).toHaveAttribute(
      "data-state",
      "unchecked",
    );
  });

  // @covers AC-TASKS-LIST-ARCHIVE-FILTERS-003.2 AC-TASKS-LIST-ARCHIVE-FILTERS-003.5
  test("names the List workflow and repository controls in the Filters drawer", async ({
    testPage,
  }) => {
    await testPage.goto("/tasks");
    const card = await openMobileMenu(testPage);
    await expect(card.getByTestId("mobile-display-settings-filters-toggle")).toHaveCount(0);
    await closeMobileMenu(testPage);

    const opener = testPage.getByTestId("tasks-list-filters-trigger");
    await expectTouchControl(opener);
    await opener.tap();
    const drawer = testPage.getByTestId("tasks-list-filters-drawer");
    await expect(drawer).toBeVisible();

    await expect(drawer.getByTestId("tasks-list-workflow-filter")).toHaveAccessibleName("Workflow");
    await expect(drawer.getByTestId("tasks-list-repository-filter")).toHaveAccessibleName(
      "Repository",
    );
    await expectTouchControl(drawer.getByTestId("tasks-list-workflow-filter"));
    await expectTouchControl(drawer.getByTestId("tasks-list-repository-filter"));
    await drawer.getByTestId("tasks-list-filters-done").tap();
    await expect(drawer).toBeHidden();
    await expect(opener).toBeFocused();
  });

  test("keeps persisted board values visible after closing and reopening the drawer", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      kanban_sort: "priority_desc",
      kanban_priority_filter_tokens: ["critical"],
    });
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await openMobileMenu(testPage);
    await expect(testPage.getByTestId("mobile-display-settings-filters")).toContainText("Critical");
    await expect(testPage.getByTestId("mobile-display-settings-sort")).toContainText("Priority");
    await expandDisplaySettingsGroup(testPage, "filters", "mobile");
    await expect(testPage.getByTestId("mobile-priority-filter-option-critical")).toHaveAttribute(
      "data-state",
      "checked",
    );
    await closeMobileMenu(testPage);

    await openMobileMenu(testPage);
    await expect(testPage.getByTestId("mobile-display-settings-filters-toggle")).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    await expandDisplaySettingsGroup(testPage, "filters", "mobile");
    await expect(testPage.getByTestId("mobile-priority-filter-option-critical")).toHaveAttribute(
      "data-state",
      "checked",
    );
  });

  test("switches from the phone drawer to the tablet sheet at the 768px boundary", async ({
    testPage,
  }) => {
    await testPage.setViewportSize({ width: 767, height: 700 });
    await testPage.goto("/");
    await testPage.getByTestId("kanban-board").waitFor({ state: "visible" });
    await openMobileMenu(testPage);
    await closeMobileMenu(testPage);

    await testPage.setViewportSize({ width: 768, height: 700 });
    await testPage.goto("/");
    await testPage.getByTestId("kanban-board").waitFor({ state: "visible" });
    await testPage.getByRole("button", { name: "Open menu" }).tap();
    await expect(testPage.getByRole("dialog", { name: "Menu" })).toBeVisible();
    await expect(testPage.getByTestId("mobile-home-menu-card")).toHaveCount(0);
    await testPage.keyboard.press("Escape");
  });
});
