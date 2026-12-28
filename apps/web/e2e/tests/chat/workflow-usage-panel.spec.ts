import { expect, test } from "../../fixtures/test-base";
import {
  addChildUsageAndPause,
  routeHiddenVisits,
  seedWorkflowUsageTask,
} from "./workflow-usage-helpers";

test("opens the full breakdown from the popover and from a link", async ({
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
    "Workflow breakdown",
  );
  addChildUsageAndPause(backend, task);
  await testPage.reload();

  const trigger = testPage.locator("[data-testid='conversation-usage-trigger']:visible");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.click();
  const popover = testPage.getByTestId("conversation-usage-popover");
  await popover.getByRole("tab", { name: "Workflow" }).click();
  await expect(popover.getByTestId("workflow-usage-totals")).toContainText("$4.75");
  await popover.getByRole("button", { name: "View full breakdown" }).press("Enter");

  const panel = testPage.getByTestId("workflow-usage-panel");
  await expect(panel).toBeVisible();
  await expect(popover).toBeHidden();
  await expect(panel).toContainText("Whole task, all time");
  await expect(panel.getByTestId("workflow-usage-totals")).toContainText("$4.75");
  await expect(panel.getByTestId("workflow-usage-total")).toContainText("$4.75");
  await expect(testPage).not.toHaveURL(/panel=/);

  const timeline = panel.getByTestId("workflow-usage-timeline");
  await expect(
    timeline.getByRole("img", { name: /^Implement, visit 1: .* active, .* waiting$/ }),
  ).toBeAttached();
  await expect(timeline.getByRole("img", { name: /^Implement, visit 2:/ })).toBeAttached();

  const implement = panel.locator(`[data-step-key="${task.steps.implement}"]`);
  await implement.getByRole("button").press("Enter");
  const visits = panel.getByTestId("workflow-usage-visit");
  await expect(visits).toHaveCount(2);
  await expect(visits.nth(1)).toContainText("Return");
  await visits.first().getByRole("button").press("Enter");
  const details = panel.getByTestId("workflow-usage-visit-details");
  await expect(details).toContainText("mock-model");
  await expect(details).toContainText("Waiting for permission");
  await expect(details).toContainText("$0.25");
  await prCapture.screenshot("workflow-usage-panel", {
    caption: "Full workflow usage breakdown panel",
  });

  await routeHiddenVisits(testPage, task);
  await testPage.goto(`/t/${task.taskId}?panel=workflow-usage`);
  await expect(panel).toBeVisible({ timeout: 15_000 });
  await expect(panel).toContainText("40 earlier visits");
  await panel.getByRole("button", { name: "Load earlier visits" }).click();
  await expect(panel).not.toContainText("40 earlier visits");
  await panel.locator(`[data-step-key="${task.steps.analysis}"]`).getByRole("button").click();
  await expect(panel.getByTestId("workflow-usage-visit")).toHaveCount(2);
});
