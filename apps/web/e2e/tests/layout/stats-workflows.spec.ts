import { expect, test } from "../chat/native-workflow-usage-fixture";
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
  const totals = testPage.getByTestId("workflow-stats-summary");
  await expect(totals).toContainText("$4.50");
  await expect(testPage.getByTestId("workflow-stats-completed")).toContainText(
    "No completed tasks yet",
  );
  await expect(testPage.getByTestId("workflow-stats-rework")).toContainText("$0.50");
  await prCapture.screenshot("stats-workflows-desktop", {
    caption: "Stats > Workflows filtered to one workflow",
  });

  await filters.getByRole("combobox", { name: "Model" }).click();
  await testPage.getByRole("option", { name: "stats-model" }).click();
  await expect(testPage).toHaveURL(/model=stats-model/);
  const implement = table.locator(`[data-step-key="${task.steps.implement}"]`);
  await expect(implement.locator('[data-column="value"]')).toHaveText("$3.00");
  await expect(implement.locator('[data-column="typical"]')).toHaveText("1m");
  await implement.getByRole("img", { name: /^stats-model/ }).hover();
  await expect(testPage.getByRole("tooltip", { name: "stats-model $3.00, 100%" })).toBeVisible();

  await implement.getByRole("button").press("Enter");
  const tasks = testPage.getByTestId("workflow-stats-tasks");
  await expect(tasks.getByTestId("workflow-stats-task-value")).toHaveText("$3.00");
  await prCapture.screenshot("stats-workflows-drilldown");

  await totals.getByRole("radio", { name: /Turns/ }).click();
  await expect(implement.locator('[data-column="value"]')).toHaveText("2");
  await expect(tasks.getByTestId("workflow-stats-task-value")).toHaveText("2");

  await tasks.getByRole("link", { name: /Open whole-task breakdown/ }).click();
  const panel = testPage.getByTestId("workflow-usage-panel");
  await expect(panel).toBeVisible({ timeout: 15_000 });
  await expect(panel).toContainText("Whole task, all time");
  await expect(panel.getByTestId("workflow-usage-totals")).toContainText("$4.50");
});
