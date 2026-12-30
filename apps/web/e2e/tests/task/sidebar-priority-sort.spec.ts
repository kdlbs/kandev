import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  chooseSortField,
  expectSidebarRootOrder,
  openSidebarSortEditor,
  readPreviousSidebarViewState,
  restoreSidebarViewState,
  waitForSidebarSortSync,
} from "./sidebar-running-first-activity-sort-helpers";
import {
  changePriority,
  countPriorityQueries,
  expectSavedPriorityRule,
  openPriorityConversation,
  saveSidebarNewestFirstView,
  seedSidebarPriorityScenario,
} from "./sidebar-priority-sort-helpers";

test.describe.configure({ retries: 0 });

for (const source of ["local", "server"] as const) {
  // @covers AC-UI-SIDEBAR-PRIORITY-SORT-001.1, .2, .3, .5, .6
  test(`desktop sorts groups by priority with ${source} data`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const token = prCapture.capturing ? `Demo ${source}` : `Priority ${source} ${Date.now()}`;
    const previousViews = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
    const { ids, allIds, conversationId, conversationText } = await seedSidebarPriorityScenario(
      apiClient,
      seedData,
      token,
    );
    const viewId = `priority-${source}-${Date.now()}`;
    await saveSidebarNewestFirstView(apiClient, seedData, viewId, token, source);
    const ws = watchWs(testPage);
    const priorityQueries = countPriorityQueries(testPage);

    try {
      await openPriorityConversation(testPage, conversationId, source);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const conversation = session.activeChat().getByText(conversationText).last();
      await expect(conversation).toBeVisible();
      await expectSidebarRootOrder(session.sidebar, allIds, [
        ids.secondMediumA,
        ids.secondMediumB,
        ids.secondHigh,
        ids.firstLow,
        ids.firstMedium,
        ids.firstCritical,
      ]);

      const { filters, popover } = await openSidebarSortEditor(testPage, false);
      await filters.openSortSettings();
      await chooseSortField(testPage, popover, "sort-key-select", "Priority");
      await expect(popover.getByTestId("sort-rule-direction-0")).toContainText("Highest first");
      await popover.getByTestId("sort-add-rule-button").click();
      await chooseSortField(testPage, popover, "sort-rule-key-1", "Title");
      await waitForSidebarSortSync(testPage, seedData.workspaceId, ["priority", "title"]);
      const highestFirst = [
        ids.firstCritical,
        ids.firstMedium,
        ids.firstLow,
        ids.secondHigh,
        ids.secondMediumA,
        ids.secondMediumB,
      ];
      await expectSidebarRootOrder(session.sidebar, allIds, highestFirst);
      if (source === "local")
        await prCapture.screenshot("priority-rule", {
          caption: "Desktop view editor with the Priority rule, Highest first",
        });
      const direction = popover.getByTestId("sort-rule-direction-0");
      await direction.click();
      await testPage.getByRole("option", { name: "Lowest first", exact: true }).click();
      await expectSidebarRootOrder(session.sidebar, allIds, [
        ids.firstLow,
        ids.firstMedium,
        ids.firstCritical,
        ids.secondMediumA,
        ids.secondMediumB,
        ids.secondHigh,
      ]);
      await direction.click();
      await testPage.getByRole("option", { name: "Highest first", exact: true }).click();
      await expectSidebarRootOrder(session.sidebar, allIds, highestFirst);

      await filters.saveOverwrite();
      await expectSavedPriorityRule(apiClient, seedData.workspaceId, viewId);
      await filters.close();
      if (source === "local")
        await prCapture.screenshot("priority-highest-first", {
          caption: "Desktop sidebar sorted by Priority, Highest first, inside each step",
        });

      const afterChange = [
        ids.firstCritical,
        ids.firstLow,
        ids.firstMedium,
        ids.secondHigh,
        ids.secondMediumA,
        ids.secondMediumB,
      ];
      await changePriority(apiClient, ws, ids.firstLow, "high");
      await expectSidebarRootOrder(session.sidebar, allIds, afterChange);
      await expect(conversation).toBeVisible();
      if (source === "local") expect(priorityQueries()).toBe(0);
      else expect(priorityQueries()).toBeGreaterThan(0);

      await testPage.reload();
      await session.waitForLoad();
      await expectSidebarRootOrder(session.sidebar, allIds, afterChange);
      const { filters: savedFilters, popover: savedPopover } = await openSidebarSortEditor(
        testPage,
        false,
      );
      await savedFilters.openSortSettings();
      await expect(savedPopover.getByTestId("sort-key-select")).toContainText("Priority");
      await expect(savedPopover.getByTestId("sort-rule-direction-0")).toContainText(
        "Highest first",
      );
    } finally {
      await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
    }
  });
}
