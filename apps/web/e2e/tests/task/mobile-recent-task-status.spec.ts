import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { openTaskWithStaleRecentStatus } from "./recent-task-status-fixture";

// @covers AC-TASKS-RECENT-STATUS-001.1 AC-TASKS-RECENT-STATUS-001.3
test("opens recent tasks with current status from the phone command panel", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  watchWs(testPage);
  const { previousId } = await openTaskWithStaleRecentStatus(testPage, apiClient, seedData);
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByRole("button", { name: "Search tasks", exact: true }).tap();
  const panel = testPage.getByRole("dialog").last();
  await panel.getByRole("tab", { name: "Commands", exact: true }).tap();
  await panel.getByRole("combobox").fill("recent tasks");
  await panel.getByRole("option", { name: /Open Recent Task Switcher/ }).tap();

  const row = testPage.getByTestId(`recent-task-switcher-item-${previousId}`);
  await expect(row.getByTestId("recent-task-switcher-badge-status")).toHaveText("Done");
  await row.tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${previousId}$`));
});
