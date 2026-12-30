import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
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

// @covers AC-UI-SIDEBAR-PRIORITY-SORT-001.1, .2, .5, .6
test("phone drawer sorts groups by priority and keeps the saved rule", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const token = prCapture.capturing ? "Demo phone" : `Phone priority ${Date.now()}`;
  const previousViews = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const { ids, allIds, conversationId, conversationText } = await seedSidebarPriorityScenario(
    apiClient,
    seedData,
    token,
  );
  const viewId = `phone-priority-${Date.now()}`;
  await saveSidebarNewestFirstView(apiClient, seedData, viewId, token, "local");
  const ws = watchWs(testPage);
  const priorityQueries = countPriorityQueries(testPage);

  try {
    await openPriorityConversation(testPage, conversationId, "local");
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.activeChat().getByText(conversationText).last()).toBeVisible();
    await openPhoneTaskSwitcher(testPage);
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    const { filters, popover } = await openSidebarSortEditor(testPage, false);
    await filters.openSortSettings();
    await chooseSortField(testPage, popover, "sort-key-select", "Priority");
    await popover.getByTestId("sort-add-rule-button").click();
    await chooseSortField(testPage, popover, "sort-rule-key-1", "Title");
    await waitForSidebarSortSync(testPage, seedData.workspaceId, ["priority", "title"]);
    const direction = popover.getByTestId("sort-rule-direction-0");
    await expect(direction).toContainText("Highest first");
    expect((await direction.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await prCapture.screenshot("priority-rule", {
      caption: "Phone view editor with the Priority rule, Highest first",
    });
    await filters.saveOverwrite();
    await expectSavedPriorityRule(apiClient, seedData.workspaceId, viewId);
    await filters.close();

    const highestFirst = [
      ids.firstCritical,
      ids.firstMedium,
      ids.firstLow,
      ids.secondHigh,
      ids.secondMediumA,
      ids.secondMediumB,
    ];
    await expectSidebarRootOrder(sheet, allIds, highestFirst);
    await prCapture.screenshot("priority-highest-first", {
      caption: "Phone task list sorted by Priority, Highest first, inside each step",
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
    await expectSidebarRootOrder(sheet, allIds, afterChange);
    expect(priorityQueries()).toBe(0);

    await testPage.reload();
    await session.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    await expectSidebarRootOrder(sheet, allIds, afterChange);
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
  }
});
