import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";

// @covers AC-TASKS-MEDIUM-PRIORITY-ICON-001.1 AC-TASKS-MEDIUM-PRIORITY-ICON-001.2
// @covers AC-TASKS-MEDIUM-PRIORITY-ICON-001.3 AC-TASKS-MEDIUM-PRIORITY-ICON-001.4
test("medium tasks show an icon everywhere once the user turns it on", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const create = (title: string, priority: "critical" | "high" | "medium" | "low") =>
    apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      priority,
    });
  await create("Fix the payment outage", "critical");
  await create("Speed up the search", "high");
  const medium = await create("Update the guide", "medium");
  await create("Rename a label", "low");

  const kanban = new KanbanPage(testPage);
  const cardIcon = kanban.taskCard(medium.id).getByTestId("kanban-card-priority-indicator");
  await kanban.goto();
  await expect(kanban.taskCard(medium.id)).toBeVisible();
  await expect(cardIcon).toHaveCount(0);

  try {
    await testPage.goto("/settings/preferences/task-behavior?tab=conversation");
    const row = testPage.getByTestId("medium-priority-icon-settings-row");
    const toggle = row.getByRole("switch", { name: "Show icon for medium priority" });
    await expect(toggle).not.toBeChecked();
    await toggle.click();
    await prCapture.screenshot("medium-priority-icon-setting", {
      caption: "The setting in Task Behavior, off by default",
    });
    const save = testPage.getByTestId("settings-floating-save");
    const stored = waitForHttp(testPage, "PATCH", /\/api\/v1\/user\/settings$/);
    await save.getByRole("button", { name: "Save changes" }).click();
    await stored;
    await expect(save).not.toBeVisible();

    await kanban.goto();
    await expect(cardIcon).toHaveAttribute("aria-label", "Priority Medium");
    await expect(cardIcon.locator("svg")).toHaveClass(/tabler-icon-equal/);
    await prCapture.screenshot("medium-priority-icon-board", {
      caption: "Board and sidebar with the setting on",
    });

    await testPage.goto("/tasks");
    const listRow = testPage.getByTestId("tasks-list-row").filter({ hasText: "Update the guide" });
    await expect(listRow.getByTestId("tasks-list-row-priority")).toHaveAttribute(
      "aria-label",
      "Priority Medium",
    );

    await testPage.goto(`/t/${medium.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sidebarRow = session.sidebar
      .getByTestId("sidebar-task-item")
      .filter({ hasText: "Update the guide" });
    await expect(sidebarRow.getByTestId("sidebar-task-priority-indicator")).toHaveAttribute(
      "aria-label",
      "Priority Medium",
    );
  } finally {
    await apiClient.saveUserSettings({ show_medium_priority_icon: false });
  }
});
