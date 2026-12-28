import { test, expect } from "../../fixtures/office-fixture";
import { waitForHttp } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow, requireBox } from "../../helpers/layout-assertions";

test.describe("Office task list on mobile", () => {
  test("searches, groups by priority, collapses a group, and opens a task", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const token = `Mobile Group ${Date.now()}`;
    const labelName = `mobile-${Date.now()}`;
    const highTask = await apiClient.createTask(officeSeed.workspaceId, `${token} High`, {
      workflow_id: officeSeed.workflowId,
      priority: "high",
    });
    const lowTask = await apiClient.createTask(officeSeed.workspaceId, `${token} Low`, {
      workflow_id: officeSeed.workflowId,
      priority: "low",
    });
    const addedLabel = (await officeApi.addLabel(
      officeSeed.workspaceId,
      lowTask.id,
      labelName,
    )) as {
      label: { color: string };
    };

    await testPage.setViewportSize({ width: 320, height: 800 });
    await testPage.goto("/office/tasks");
    await testPage.getByTestId("office-task-search").fill(token);
    await expect(testPage.getByTestId(`office-task-row-${highTask.id}`)).toBeVisible({
      timeout: 15_000,
    });
    await expect(testPage.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();

    await testPage.getByTestId("office-task-mobile-view-settings-trigger").tap();
    const settings = testPage.getByTestId("office-task-mobile-view-settings");
    await expect(settings).toBeVisible();
    await settings.getByTestId("office-task-group-select").tap();
    await testPage.getByTestId("office-task-group-option-priority").tap();
    await testPage.keyboard.press("Escape");

    const highGroup = testPage.getByTestId("office-task-group-priority-high");
    const lowGroup = testPage.getByTestId("office-task-group-priority-low");
    const highHeader = highGroup.getByTestId("office-task-group-header-priority-high");
    const chevronHitArea = highGroup.getByTestId(
      "office-task-group-chevron-hit-area-priority-high",
    );
    await expect(highGroup).toBeVisible();
    await expect(highHeader).toHaveClass(/bg-muted\/75/);
    await expect(highHeader).toHaveCSS("border-bottom-width", "0px");
    await expect(highGroup.getByTestId("office-task-group-count-priority-high")).toHaveText("1");
    await expect(lowGroup.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();
    const searchBox = await requireBox(testPage.getByTestId("office-task-search"), "task search");
    const groupHeaderBox = await requireBox(highHeader, "priority group band");
    expect(groupHeaderBox.y - (searchBox.y + searchBox.height)).toBeGreaterThanOrEqual(12);
    const chevronBox = await requireBox(chevronHitArea, "group chevron hit area");
    expect(chevronBox.width).toBeGreaterThanOrEqual(44);
    expect(chevronBox.height).toBeGreaterThanOrEqual(44);

    await highGroup.getByTestId("office-task-group-toggle-priority-high").tap();
    await expect(highGroup.getByTestId(`office-task-row-${highTask.id}`)).toBeHidden();
    await expect(lowGroup.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();

    await testPage.getByTestId("office-task-search").clear();
    const lowRow = lowGroup.getByTestId(`office-task-row-${lowTask.id}`);
    const labelPreview = lowRow.getByTestId(`office-task-label-preview-${lowTask.id}`);
    await expect(labelPreview).toContainText(labelName);
    await expect(labelPreview.locator("[data-label-color]")).toHaveAttribute(
      "data-label-color",
      addedLabel.label.color,
    );
    expect((await requireBox(lowRow, "labeled phone task row")).height).toBeLessThanOrEqual(60);
    await lowRow.locator("[data-office-task-open]").tap();
    await expect(testPage).toHaveURL(new RegExp(`/office/tasks/${lowTask.id}$`));
    await expect(testPage.getByTestId("office-task-title")).toHaveText(`${token} Low`);
    await testPage.getByTestId("office-task-properties-trigger").tap();
    const properties = testPage.getByTestId("office-task-properties-sheet");
    await expect(properties).toBeVisible();
    await expect(properties.getByTestId("labels-picker-trigger")).toContainText(labelName);
  });

  test("keeps narrow phone rows compact with touch-sized property controls", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const workspaceId = officeSeed.workspaceId;
    const workflowId = officeSeed.workflowId;
    const projectIds: string[] = [];
    try {
      for (const project of [
        "Incident portal",
        "Internal tools",
        "Launch readiness",
        "Public documentation",
        "Release management",
        "Status notifications",
      ]) {
        const created = await officeApi.createProject(workspaceId, project);
        projectIds.push(String(created.id));
      }
      const taskTitle = "Ship status updates to customers across different regions";
      const task = await apiClient.createTask(workspaceId, taskTitle, {
        workflow_id: workflowId,
        priority: "high",
      });
      const child = await apiClient.createTask(workspaceId, "Check email copy", {
        workflow_id: workflowId,
        parent_id: task.id,
      });
      const updatePath = `/api/v1/office/tasks/${task.id}`;
      expect(
        (await apiClient.rawRequest("PATCH", updatePath, { status: "in_review" })).status,
      ).toBe(200);

      await testPage.setViewportSize({ width: 320, height: 800 });
      await testPage.goto("/office/tasks");
      const row = testPage.getByTestId(`office-task-row-${task.id}`);
      const childRow = testPage.getByTestId(`office-task-row-${child.id}`);
      const disclosure = row.getByRole("button", { name: "Collapse", exact: true });
      const properties = row.getByTestId(`office-task-row-properties-${task.id}`);
      const settings = testPage.getByTestId("office-task-mobile-view-settings-trigger");
      const title = row.getByText(taskTitle, { exact: true });

      await expect(row.getByText("In Review", { exact: true })).toBeVisible();
      await expect(title).toBeVisible();
      const lineCount = await title.evaluate((element) => {
        const range = document.createRange();
        range.selectNodeContents(element);
        return new Set(Array.from(range.getClientRects(), (rect) => rect.top)).size;
      });
      expect(lineCount).toBe(1);
      await expect(settings).toHaveAccessibleName("View settings");
      await expect(settings).toHaveText("");
      expect((await requireBox(row, "compact phone row")).height).toBeLessThanOrEqual(60);
      for (const target of [disclosure, properties, settings]) {
        const { width, height } = await requireBox(target, "touch target in Office Tasks");
        expect(width).toBeGreaterThanOrEqual(44);
        expect(height).toBeGreaterThanOrEqual(44);
      }
      await assertNoDocumentHorizontalOverflow(testPage);
      await expect(childRow).toBeVisible();
      await disclosure.tap();
      await expect(childRow).toBeHidden();

      await properties.tap();
      const drawer = testPage.getByTestId(`office-task-row-properties-drawer-${task.id}`);
      await expect(drawer).toBeVisible();
      await drawer.getByTestId("priority-picker-trigger").tap();
      const [prioritySaved] = await Promise.all([
        waitForHttp(testPage, "PATCH", new RegExp(`${updatePath}$`)),
        drawer.getByTestId("priority-picker-option-low").tap(),
      ]);
      expect(prioritySaved.ok()).toBe(true);
      await expect(drawer.getByTestId("priority-picker-trigger")).toContainText("Low");

      await drawer.getByTestId("project-picker-trigger").tap();
      const [projectSaved] = await Promise.all([
        waitForHttp(testPage, "PATCH", new RegExp(`${updatePath}$`)),
        drawer.getByRole("option", { name: "Incident portal", exact: true }).tap(),
      ]);
      expect(projectSaved.ok()).toBe(true);
      await expect(drawer.getByTestId("project-picker-trigger")).toContainText("Incident portal");
      await drawer.getByRole("button", { name: "Close", exact: true }).tap();
      await expect(drawer).toBeHidden();
      await expect(properties).toBeFocused();
      await expect(testPage).toHaveURL(/\/office\/tasks$/);
    } finally {
      for (const projectId of projectIds) {
        const response = await apiClient.rawRequest(
          "DELETE",
          `/api/v1/office/projects/${projectId}`,
        );
        expect(response.status).toBe(200);
      }
    }
  });
});
