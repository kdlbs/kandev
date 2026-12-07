import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow, requireBox } from "../../helpers/layout-assertions";
import { KanbanPage } from "../../pages/kanban-page";

test.describe("Mobile task listing controls", () => {
  test("keeps search usable and exposes List, Filter, and Display in View options", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const title = "Phone listing search stays usable";
    await apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    await testPage.goto("/tasks?group=workflow_step");
    const search = testPage.getByTestId("tasks-list-search");
    await expect(search).toBeVisible();
    await search.fill("Phone listing search");
    await expect(testPage.getByTestId("tasks-list-row-title")).toContainText(title);

    await testPage.getByTestId("mobile-topbar-page-context").tap();
    const sheet = testPage.getByRole("dialog", { name: "View options" });
    await expect(sheet).toBeVisible();
    const controls = sheet.getByTestId("task-listing-menu-controls");
    await expect(controls).toBeVisible();
    await expect(controls.getByTestId("task-listing-view-board")).toBeVisible();
    await expect(controls.getByTestId("task-listing-view-list")).toHaveAttribute(
      "aria-checked",
      "true",
    );

    await expect(controls.getByRole("heading", { name: "Filter" })).toBeVisible();
    await expect(controls.getByTestId("tasks-list-mobile-toolbar-filters")).toBeVisible();
    await expect(controls.getByTestId("tasks-list-workflow-filter")).toBeVisible();
    await expect(controls.getByTestId("tasks-list-repository-filter")).toBeVisible();
    await expect(controls.getByRole("heading", { name: "Display" })).toBeVisible();
    await expect(controls.getByTestId("mobile-tasks-list-sort")).toBeVisible();
    await expect(controls.getByTestId("mobile-tasks-list-group")).toBeVisible();

    await testPage.keyboard.press("Escape");
    await testPage.setViewportSize({ width: 320, height: 851 });
    const section = testPage.getByTestId("tasks-list-section").filter({ hasText: title });
    const titleGroup = await section
      .getByTestId("tasks-list-group-toggle")
      .getAttribute("aria-label");
    const toggle = testPage.getByRole("button", { name: titleGroup!, exact: true });
    expect((await requireBox(toggle, "phone group toggle")).height).toBeGreaterThanOrEqual(44);
    const rowTitle = testPage.getByTestId("tasks-list-row-title");
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await expect(rowTitle).toBeHidden();
    await toggle.tap();
    await expect(rowTitle).toHaveText(title);
    await assertNoDocumentHorizontalOverflow(
      testPage,
      "mobile task listing controls and grouped rows",
    );
  });

  test("opens Board with the repository from a direct List link", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const title = "Phone task in the linked repository";
    await apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.saveUserSettings({ workspace_id: seedData.workspaceId, repository_ids: [] });

    await testPage.goto(
      `/tasks?workspace=${seedData.workspaceId}&workflow=${seedData.workflowId}&repository=${seedData.repositoryId}`,
    );
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveText([title]);
    await testPage.getByTestId("mobile-topbar-page-context").tap();
    await testPage.getByTestId("task-listing-view-board").tap();

    await expect(new KanbanPage(testPage).taskCardByTitle(title)).toBeVisible();
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.repository_ids)
      .toEqual([seedData.repositoryId]);
  });
});
