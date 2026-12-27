import { openTaskListingPanel } from "../../helpers/task-listing-toolbar";
import { test, expect } from "../../fixtures/test-base";

const TASK_VISIBLE_TIMEOUT = 30_000;

test.describe("Tasks list multi-select scope", () => {
  test("two repeated workflow params show both workflows and check both rows", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkflow(seedData.workspaceId, "List Second", "simple");
    const third = await apiClient.createWorkflow(seedData.workspaceId, "List Third", "simple");
    const secondSteps = (await apiClient.listWorkflowSteps(second.id)).steps;
    const thirdSteps = (await apiClient.listWorkflowSteps(third.id)).steps;
    await apiClient.createTask(seedData.workspaceId, "First board task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.createTask(seedData.workspaceId, "Second board task", {
      workflow_id: second.id,
      workflow_step_id: (secondSteps.find((s) => s.is_start_step) ?? secondSteps[0]).id,
    });
    await apiClient.createTask(seedData.workspaceId, "Third board task", {
      workflow_id: third.id,
      workflow_step_id: (thirdSteps.find((s) => s.is_start_step) ?? thirdSteps[0]).id,
    });

    await testPage.goto(`/tasks?workflow=${seedData.workflowId}&workflow=${second.id}`);
    const list = testPage.getByTestId("tasks-list");
    await expect(list.getByText("First board task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(list.getByText("Second board task")).toBeVisible();
    await expect(list.getByText("Third board task")).toHaveCount(0);

    const filters = await openTaskListingPanel(testPage, "filter");
    await filters.getByTestId("tasks-list-workflow-filter").click();
    const menu = "tasks-list-workflow-filter-menu";
    await expect(testPage.getByTestId(`${menu}-option-${seedData.workflowId}`)).toBeChecked();
    await expect(testPage.getByTestId(`${menu}-option-${second.id}`)).toBeChecked();
    await expect(testPage.getByTestId(`${menu}-option-${third.id}`)).not.toBeChecked();
    await expect(testPage.getByTestId(`${menu}-all`)).not.toBeChecked();
  });

  test("an unknown workflow id shows the unavailable state with no rows", async ({ testPage }) => {
    await testPage.goto("/tasks?workflow=does-not-exist");
    await expect(testPage.getByTestId("tasks-list-error")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveCount(0);
  });
});
