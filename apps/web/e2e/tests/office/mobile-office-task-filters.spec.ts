import { expect, test } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow, requireBox } from "../../helpers/layout-assertions";

type SavedOfficeTaskFilters = {
  statuses?: string[];
  priorities?: string[];
  assignee_ids?: string[];
  project_ids?: string[];
};

async function updateOfficeTaskFilters(
  apiClient: ApiClient,
  workspaceId: string,
  filters: SavedOfficeTaskFilters,
) {
  const response = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
    office_task_filters: { workspace_id: workspaceId, ...filters },
  });
  expect(response.ok).toBeTruthy();
}

// @covers AC-OFFICE-TASK-VIEW-001.5
test("filters grouped Office tasks from the phone drawer and restores the project", async ({
  apiClient,
  officeSeed,
  testPage: page,
}, testInfo) => {
  const { workspaceId, workflowId } = officeSeed;
  const projectResponse = await apiClient.rawRequest(
    "POST",
    `/api/v1/office/workspaces/${workspaceId}/projects`,
    { name: "Phone project" },
  );
  expect(projectResponse.ok).toBeTruthy();
  const project = await projectResponse.json();
  const projectId = project.project?.id ?? project.id;
  for (const [title, project_id, priority] of [
    ["Phone project task", projectId, "medium"],
    ["Other project task", officeSeed.projectId, "low"],
  ]) {
    const response = await apiClient.rawRequest("POST", "/api/v1/tasks", {
      title,
      workspace_id: workspaceId,
      workflow_id: workflowId,
      project_id,
      priority,
    });
    expect(response.ok).toBeTruthy();
  }

  const { settings } = await apiClient.getUserSettings();
  const savedFilters = (
    settings.office_task_filters_by_workspace as Record<string, SavedOfficeTaskFilters> | undefined
  )?.[workspaceId];
  await updateOfficeTaskFilters(apiClient, workspaceId, {
    statuses: [],
    priorities: [],
    assignee_ids: [],
    project_ids: [],
  });

  try {
    watchWs(page);
    const taskPath = /\/api\/v1\/office\/workspaces\/[^/]+\/tasks$/;
    const filteredPage = () =>
      waitForHttp(page, "GET", taskPath, {
        predicate: (response) => new URL(response.url()).searchParams.get("project") === projectId,
      });
    const firstPage = waitForHttp(page, "GET", taskPath);
    await page.goto("/office/tasks");
    await firstPage;

    const settingsTrigger = page.getByTestId("office-task-mobile-view-settings-trigger");
    const settingsDrawer = page.getByTestId("office-task-mobile-view-settings");
    const groupBy = async (value: "priority" | "project") => {
      await settingsTrigger.tap();
      await expect(settingsDrawer).toBeVisible();
      await settingsDrawer.getByTestId("office-task-group-select").tap();
      await page.getByTestId(`office-task-group-option-${value}`).tap();
      await page.keyboard.press("Escape");
      await expect(settingsDrawer).toBeHidden();
    };

    const settingsBox = await requireBox(settingsTrigger, "Office task view settings trigger");
    expect(settingsBox.height).toBeGreaterThanOrEqual(44);
    await expect(settingsTrigger).toHaveAccessibleName("View settings");
    await expect(settingsTrigger).toHaveText("");
    await groupBy("priority");
    await expect(page.getByTestId("office-task-group-priority-medium")).toBeVisible();
    await expect(page.getByTestId("office-task-group-priority-low")).toBeVisible();
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("priority-groups-phone.png"),
    });
    await groupBy("project");

    await settingsTrigger.tap();
    await expect(settingsDrawer).toBeVisible();
    const select = settingsDrawer.getByTestId("office-task-project-select");
    expect(
      (await requireBox(select, "Project filter in Office view settings")).height,
    ).toBeGreaterThanOrEqual(44);

    const filtered = filteredPage();
    const saved = waitForHttp(page, "PATCH", /\/api\/v1\/user\/settings$/, {
      predicate: (response) => Boolean(response.request().postDataJSON().office_task_filters),
    });
    await select.selectOption(projectId);
    await Promise.all([filtered, saved]);
    await page.keyboard.press("Escape");
    await expect(settingsDrawer).toBeHidden();

    const restored = filteredPage();
    await page.reload();
    await restored;
    await expect(page.getByTestId(`office-task-group-project-${projectId}`)).toBeVisible();
    await expect(page.getByText("Phone project task", { exact: true })).toBeVisible();
    await expect(page.getByText("Other project task", { exact: true })).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(page);
  } finally {
    await updateOfficeTaskFilters(apiClient, workspaceId, {
      statuses: savedFilters?.statuses ?? [],
      priorities: savedFilters?.priorities ?? [],
      assignee_ids: savedFilters?.assignee_ids ?? [],
      project_ids: savedFilters?.project_ids ?? [],
    });
    const deleted = await apiClient.rawRequest("DELETE", `/api/v1/office/projects/${projectId}`);
    expect(deleted.ok).toBe(true);
  }
});
