import { expect, test } from "../../fixtures/test-base";
import { seedWorkflowUsageTask, setImplementModel } from "../chat/workflow-usage-helpers";

test("filters by workflow and model, opens a step and then the whole task", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const task = await seedWorkflowUsageTask(
    apiClient,
    seedData,
    backend,
    testPage,
    "Workflow statistics",
  );
  setImplementModel(backend, task, "stats-model");

  await testPage.goto(`/stats?range=month`);
  await testPage.getByRole("tab", { name: "Workflows" }).click();
  await expect(testPage).toHaveURL(/\/stats\/workflows\?range=month/);
  const filters = testPage.getByTestId("workflow-stats-filters");
  await filters.getByRole("combobox", { name: "Workflow" }).click();
  await testPage.getByRole("option", { name: "Workflow statistics flow" }).click();
  const table = testPage.getByTestId("workflow-stats-table");
  await expect(testPage.getByTestId("workflow-stats-total")).toContainText("$4.50");
  await expect(testPage.getByTestId("workflow-stats-summary")).toContainText("Return share");
  await prCapture.screenshot("stats-workflows-desktop", {
    caption: "Stats > Workflows filtered to one workflow",
  });

  await filters.getByRole("combobox", { name: "Model" }).click();
  await testPage.getByRole("option", { name: "stats-model" }).click();
  await expect(testPage).toHaveURL(/model=stats-model/);
  await expect(testPage.getByTestId("workflow-stats-filtered")).toContainText("unavailable");
  const implement = table.locator(`[data-step-key="${task.steps.implement}"]`);
  await expect(implement.locator('[data-column="cost"]')).toHaveText("$3.00");
  await expect(implement.locator('[data-column="median"]')).toHaveText("Unknown");

  await implement.getByRole("button").press("Enter");
  const tasks = testPage.getByTestId("workflow-stats-tasks");
  await expect(tasks.getByTestId("workflow-stats-task-cost")).toHaveText("$3.00");
  await prCapture.screenshot("stats-workflows-drilldown");

  await tasks.getByRole("link", { name: "Open whole-task breakdown" }).click();
  const panel = testPage.getByTestId("workflow-usage-panel");
  await expect(panel).toBeVisible({ timeout: 15_000 });
  await expect(panel).toContainText("Whole task, all time");
  await expect(panel.getByTestId("workflow-usage-total")).toContainText("$4.50");
});
