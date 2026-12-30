import { test, expect } from "../../fixtures/test-base";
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
  await saveSidebarNewestFirstView(
    apiClient,
    seedData,
    `phone-priority-${Date.now()}`,
    token,
    "local",
  );

  try {
    await testPage.goto(`/t/${conversationId}`);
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

    await testPage.reload();
    await session.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    await expectSidebarRootOrder(sheet, allIds, highestFirst);

    await apiClient.updateTaskPriority(ids.firstLow, "high");
    await expectSidebarRootOrder(sheet, allIds, [
      ids.firstCritical,
      ids.firstLow,
      ids.firstMedium,
      ids.secondHigh,
      ids.secondMediumA,
      ids.secondMediumB,
    ]);
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
  }
});
