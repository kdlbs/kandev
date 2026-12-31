import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { KanbanPage } from "../../pages/kanban-page";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { SessionPage } from "../../pages/session-page";

// @covers AC-TASKS-MEDIUM-PRIORITY-ICON-001.2 AC-TASKS-MEDIUM-PRIORITY-ICON-001.4
test("a phone shows the medium icon on the card and in the task switcher", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const title = "Update the guide";
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
    priority: "medium",
  });

  try {
    await testPage.goto("/settings/preferences/task-behavior?tab=conversation");
    const row = testPage.getByTestId("medium-priority-icon-settings-row");
    const toggle = row.getByRole("switch", { name: "Show icon for medium priority" });
    await expect(toggle).not.toBeChecked();
    await toggle.tap();
    const save = testPage.getByTestId("settings-floating-save");
    const stored = waitForHttp(testPage, "PATCH", /\/api\/v1\/user\/settings$/);
    await save.getByRole("button", { name: "Save changes" }).tap();
    await stored;
    await expect(save).not.toBeVisible();

    await new MobileKanbanPage(testPage).goto();
    const card = new KanbanPage(testPage).taskCard(task.id);
    await expect(card.getByTestId("kanban-card-priority-indicator")).toHaveAttribute(
      "aria-label",
      "Priority Medium",
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.openPhoneTaskSwitcher();
    const drawer = testPage.getByRole("dialog", { name: "Tasks" });
    const drawerRow = drawer.getByTestId("sidebar-task-item").filter({ hasText: title });
    await expect(drawerRow.getByTestId("sidebar-task-priority-indicator")).toHaveAttribute(
      "aria-label",
      "Priority Medium",
    );
    await prCapture.screenshot("medium-priority-icon-phone", {
      caption: "Phone task switcher with the setting on",
    });
  } finally {
    await apiClient.saveUserSettings({ show_medium_priority_icon: false });
  }
});
