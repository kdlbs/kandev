import { expect, test } from "../../fixtures/test-base";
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
  await testPage.goto(`/t/${task.taskId}?panel=workflow-usage`);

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
  await expect(surface.getByTestId("workflow-usage-visit-details")).toContainText(
    "Waiting for permission",
  );
  const back = surface.getByRole("button", { name: "Back" });
  for (const target of [
    back,
    surface.getByRole("tab", { name: "Timeline" }),
    implement.getByRole("button").first(),
  ]) {
    const box = (await target.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(44);
  }
  await surface.getByRole("tab", { name: "Timeline" }).tap();
  const timeline = surface.getByTestId("workflow-usage-visit-timeline");
  await expect(timeline.getByRole("listitem")).toHaveCount(4);
  await expect(timeline).toContainText("Implement, visit 2:");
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
