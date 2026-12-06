import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

// @covers AC-OFFICE-TASK-VIEW-001.5
test("filters grouped Office tasks from the phone drawer and restores the project", async ({
  apiClient,
  officeSeed,
  testPage: page,
}) => {
  const { workspaceId, workflowId } = officeSeed;
  const projectResponse = await apiClient.rawRequest(
    "POST",
    `/api/v1/office/workspaces/${workspaceId}/projects`,
    { name: "Phone project" },
  );
  expect(projectResponse.ok).toBeTruthy();
  const project = await projectResponse.json();
  const projectId = project.project?.id ?? project.id;
  for (const [title, project_id] of [
    ["Phone project task", projectId],
    ["Other project task", officeSeed.projectId],
  ]) {
    const response = await apiClient.rawRequest("POST", "/api/v1/tasks", {
      title,
      workspace_id: workspaceId,
      workflow_id: workflowId,
      project_id,
    });
    expect(response.ok).toBeTruthy();
  }

  watchWs(page);
  const taskPath = /\/api\/v1\/office\/workspaces\/[^/]+\/tasks$/;
  const filteredPage = () =>
    waitForHttp(page, "GET", taskPath, {
      predicate: (response) => new URL(response.url()).searchParams.get("project") === projectId,
    });
  const firstPage = waitForHttp(page, "GET", taskPath);
  await page.goto("/office/tasks");
  await firstPage;
  const groupButton = page.getByRole("button", { name: "Group by", exact: true });
  await groupButton.tap();
  await page.getByRole("button", { name: "Project", exact: true }).tap();
  await groupButton.tap();

  const trigger = page.getByRole("button", { name: "Filter", exact: true });
  expect((await trigger.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await trigger.tap();
  const drawer = page.getByRole("dialog", { name: "Filter" });
  await expect(drawer).toBeVisible();
  const select = drawer.getByRole("combobox", { name: "Project", exact: true });
  expect((await select.boundingBox())!.height).toBeGreaterThanOrEqual(44);

  try {
    const filtered = filteredPage();
    const saved = waitForHttp(page, "PATCH", /\/api\/v1\/user\/settings$/, {
      predicate: (response) => Boolean(response.request().postDataJSON().office_task_filters),
    });
    await select.selectOption(projectId);
    await Promise.all([filtered, saved]);
    const restored = filteredPage();
    await page.reload();
    await restored;
    await expect(page.getByRole("heading", { name: "Phone project", exact: true })).toBeVisible();
    await expect(page.getByText("Phone project task", { exact: true })).toBeVisible();
    await expect(page.getByText("Other project task", { exact: true })).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(page);
  } finally {
    await apiClient.saveUserSettings({
      office_task_filters: { workspace_id: workspaceId, project_ids: [] },
    });
  }
});
