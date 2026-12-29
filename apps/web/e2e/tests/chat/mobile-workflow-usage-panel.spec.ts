import { expect, test } from "./native-workflow-usage-fixture";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { addChildUsageAndPause, seedWorkflowUsageTask } from "./workflow-usage-helpers";

test("shows the full breakdown as a full-height phone view with a Back button", async ({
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
    "Phone workflow breakdown",
  );
  addChildUsageAndPause(backend, task);
  await testPage.reload();
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("app-nav-sheet").getByTestId("conversation-usage-trigger").tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await drawer.getByRole("tab", { name: "Workflow" }).tap();
  await prCapture.screenshot("workflow-usage-phone-drawer");
  await drawer.getByRole("button", { name: "Full breakdown" }).tap();
  await expect(drawer).toBeHidden();

  const surface = testPage.getByTestId("workflow-usage-surface");
  await expect(surface).toBeVisible({ timeout: 15_000 });
  await expect(surface).toContainText("Whole task, all time");
  await expect(surface.getByTestId("workflow-usage-totals")).toContainText("$4.75");
  await expect(testPage).not.toHaveURL(/panel=/);
  await waitForFiniteAnimations(surface);
  const viewport = testPage.viewportSize()!;
  expect((await surface.boundingBox())!.height).toBeGreaterThanOrEqual(viewport.height - 1);

  const implement = surface.locator(`[data-step-key="${task.steps.implement}"]`);
  await implement.getByRole("button").first().tap();
  await implement.getByTestId("workflow-usage-visit").first().getByRole("button").tap();
  await expect(surface.getByTestId("workflow-usage-visit-details")).toContainText("$0.25");
  const back = surface.getByRole("button", { name: "Back" });
  for (const target of [
    back,
    surface.getByRole("radio", { name: /Agent time/ }),
    implement.getByRole("button").first(),
  ]) {
    const box = (await target.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(44);
  }
  await expect(surface.getByRole("tab")).toHaveCount(0);
  await expect(surface.getByTestId("workflow-usage-path").getByRole("img")).toHaveCount(3);
  const sideways = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(sideways).toBe(false);
  await prCapture.screenshot("workflow-usage-phone-panel", {
    caption: "Full workflow usage breakdown on a phone",
  });
  await back.tap();
  await expect(surface).toBeHidden();
});

test("offers Usage on an archived phone task with no session", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Empty phone workflow usage", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.steps[0].id,
  });
  await apiClient.archiveTask(task.id);
  await testPage.goto(`/t/${task.id}`);
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("app-nav-sheet").getByTestId("conversation-usage-trigger").tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await drawer.getByRole("tab", { name: "Workflow" }).tap();
  await expect(drawer.getByTestId("workflow-usage-empty")).toBeVisible();
  expect((await apiClient.listTaskSessions(task.id)).sessions).toHaveLength(0);
});
