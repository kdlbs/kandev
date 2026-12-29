import { waitForHttp } from "../../helpers/causal-waits";
import { expect, test } from "./native-workflow-usage-fixture";
import {
  addChildUsageAndPause,
  routeHiddenVisits,
  seedWorkflowUsageTask,
} from "./workflow-usage-helpers";

test("opens the full breakdown from the popover, plus menu and a link", async ({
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
  await popover.getByRole("button", { name: "Full breakdown" }).press("Enter");

  const panel = testPage.getByTestId("workflow-usage-panel");
  await expect(panel).toBeVisible();
  await expect(popover).toBeHidden();
  await expect(panel).toContainText("Whole task, all time");
  await expect(panel.getByTestId("workflow-usage-totals")).toContainText("$4.75");
  await expect(testPage).not.toHaveURL(/panel=/);

  const usageTab = testPage.locator(".dv-tab").filter({ hasText: /^Workflow usage$/ });
  await usageTab.hover();
  await usageTab.locator(".dv-default-tab-action").click();
  await expect(panel).toBeHidden();

  const groups = testPage.locator(".dv-groupview");
  const terminalGroup = groups.filter({
    has: testPage.locator(".dv-default-tab").filter({ hasText: /^Terminal$/ }),
  });
  const terminalGroupIndex = await terminalGroup.evaluate((group) =>
    Array.from(document.querySelectorAll(".dv-groupview")).indexOf(group),
  );
  const agentAddPanel = testPage.getByTestId("dockview-add-panel-btn").first();
  const addPanel = terminalGroup.getByTestId("dockview-add-panel-btn");
  await addPanel.press("Enter");
  await testPage.getByRole("menu").press("Escape");
  await expect(addPanel).toBeFocused();
  await addPanel.press("Enter");
  await prCapture.screenshot("workflow-usage-plus-menu");
  await testPage.getByRole("menuitem", { name: "Workflow usage", exact: true }).press("Enter");
  await expect(
    groups
      .nth(terminalGroupIndex)
      .locator(".dv-tab")
      .filter({ hasText: /^Workflow usage$/ }),
  ).toBeVisible();
  await expect(panel).toBeVisible();
  await expect(panel).toHaveCount(1);
  await agentAddPanel.press("Enter");
  await testPage.getByRole("menuitem", { name: "Workflow usage", exact: true }).press("Enter");
  await expect(usageTab).toHaveCount(1);
  await expect(panel).toBeVisible();
  await usageTab.hover();
  await usageTab.locator(".dv-default-tab-action").click();
  await agentAddPanel.press("Enter");
  await testPage.getByRole("menuitem", { name: "Workflow usage", exact: true }).press("Enter");
  await expect(panel).toBeVisible();

  const split = panel.getByTestId("workflow-usage-split").getByTestId("usage-marks");
  const path = panel.getByTestId("workflow-usage-path");
  const pathBar = path.getByTestId("usage-marks");
  expect((await pathBar.boundingBox())!.height).toBe((await split.boundingBox())!.height);
  await expect(pathBar.getByRole("img")).toHaveCount(3);
  await expect(pathBar.getByRole("img").first()).toHaveAccessibleName(/^Analysis, visit 1: 30s/);
  await expect(pathBar.getByRole("img").last()).toHaveAccessibleName(/^Implement, visit 2: 30s/);
  await pathBar.getByRole("img").last().hover();
  await expect(testPage.getByRole("tooltip", { name: "Implement, visit 2 30s" })).toBeVisible();
  await prCapture.screenshot("workflow-usage-path-hover");

  const implement = panel.locator(`[data-step-key="${task.steps.implement}"]`);
  await implement.getByRole("button").press("Enter");
  const visits = panel.getByTestId("workflow-usage-visit");
  await expect(visits).toHaveCount(2);
  await expect(visits.nth(1)).toContainText("returned");
  await visits.first().getByRole("button").press("Enter");
  const details = panel.getByTestId("workflow-usage-visit-details");
  await expect(details).toContainText("mock-model");
  // The 15 second permission pause is not agent time.
  await expect(details).toContainText("Agent time45s");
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
  await expect(pathBar.getByRole("img")).toHaveCount(4);
  await panel.locator(`[data-step-key="${task.steps.analysis}"]`).getByRole("button").click();
  await expect(panel.getByTestId("workflow-usage-visit")).toHaveCount(2);
});

test("opens Workflow usage on an archived task with no session or usage", async ({
  apiClient,
  seedData,
  testPage,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Empty workflow usage", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.steps[0].id,
  });
  await apiClient.archiveTask(task.id);
  await testPage.goto(`/t/${task.id}`);
  const addPanel = testPage.getByTestId("dockview-add-panel-btn").first();
  await addPanel.press("Enter");
  const read = waitForHttp(testPage, "GET", new RegExp(`/api/v1/tasks/${task.id}/usage/workflow$`));
  await testPage.getByRole("menuitem", { name: "Workflow usage", exact: true }).press("Enter");
  await read;
  await expect(testPage.getByTestId("workflow-usage-empty")).toBeVisible();
  await expect(testPage.getByText("Couldn't start a session")).toHaveCount(0);
  expect((await apiClient.listTaskSessions(task.id)).sessions).toHaveLength(0);
  await prCapture.screenshot("workflow-usage-panel-empty");
});
