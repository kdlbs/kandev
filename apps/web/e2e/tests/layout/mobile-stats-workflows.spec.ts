import { expect, test } from "../chat/native-workflow-usage-fixture";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { seedWorkflowUsageTask, setImplementModel } from "../chat/workflow-usage-helpers";

test("offers the same filters, metrics and drill-down on a phone", async ({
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
    "Phone workflow statistics",
  );
  setImplementModel(backend, task, "phone-stats-model");

  await testPage.goto(`/stats/workflows?range=month&workflow=${task.workflowId}`);
  const implement = testPage.locator(`[data-step-key="${task.steps.implement}"]`);
  await expect(implement).toContainText("$3.50", { timeout: 15_000 });
  const noSidewaysScroll = async () =>
    expect(
      await testPage.evaluate(() => {
        const root = document.scrollingElement ?? document.documentElement;
        return root.scrollWidth > root.clientWidth + 1;
      }),
    ).toBe(false);
  await noSidewaysScroll();
  await prCapture.screenshot("stats-workflows-phone", {
    caption: "Stats > Workflows on a phone",
  });

  const filtersButton = testPage.getByRole("button", { name: "Filters" });
  for (const target of [
    testPage.getByRole("tab", { name: "Workflows" }),
    testPage.getByRole("combobox", { name: "Workflow" }),
    filtersButton,
    testPage.getByRole("radio", { name: /Agent time/ }),
    implement.getByRole("button").first(),
  ]) {
    expect((await target.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  await filtersButton.tap();
  const sheet = testPage.getByTestId("workflow-stats-filter-sheet");
  await waitForFiniteAnimations(sheet);
  await sheet.getByRole("combobox", { name: "Model" }).tap();
  await testPage.getByRole("option", { name: "phone-stats-model" }).tap();
  await expect(testPage).toHaveURL(/model=phone-stats-model/);
  await prCapture.screenshot("stats-workflows-phone-filters");
  await testPage.keyboard.press("Escape");
  await expect(sheet).toBeHidden();

  await expect(implement).toContainText("$3.00");
  await implement.getByRole("button").first().tap();
  await expect(implement).toContainText("Slow visit");
  const tasks = implement.getByTestId("workflow-stats-tasks");
  await expect(tasks.getByTestId("workflow-stats-task-value")).toHaveText("$3.00");
  await noSidewaysScroll();
  await tasks.getByRole("link", { name: /Open whole-task breakdown/ }).tap();
  const surface = testPage.getByTestId("workflow-usage-surface");
  await expect(surface).toBeVisible({ timeout: 15_000 });
  await expect(surface).toContainText("Whole task, all time");
  await expect(surface.getByTestId("workflow-usage-totals")).toContainText("$4.50");
});
