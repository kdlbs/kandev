import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";

test.describe("mobile: command panel task navigation", () => {
  test("navigates directly without targeting the hidden desktop sidebar", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const source = await apiClient.seedTask(seedData.workspaceId, "Mobile command source task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const destination = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile command destination task",
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );

    await testPage.goto(`/t/${source.task_id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(testPage.getByTestId("mobile-task-picker-trigger")).toBeVisible();
    await expect(testPage.getByTestId("app-sidebar-layout")).toBeHidden();

    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${modifier}+k`);
    const dialog = testPage.getByRole("dialog");
    await expect(dialog).toBeVisible({ timeout: 5_000 });
    await dialog.getByRole("combobox").fill("Mobile command destination");
    const option = dialog
      .getByRole("option")
      .filter({ hasText: "Mobile command destination task" });
    await expect(option).toBeVisible({ timeout: 10_000 });
    await expect(testPage.getByTestId("palette-task-actions-trigger")).toHaveCount(0);
    await testPage.screenshot({
      path: test.info().outputPath("phone-results.png"),
      animations: "disabled",
    });
    await option.click();

    await expect(testPage).toHaveURL(new RegExp(`/t/${destination.task_id}$`));
    const mobileTopBar = testPage
      .getByTestId("mobile-task-picker-trigger")
      .locator("xpath=ancestor::header");
    await expect(
      mobileTopBar.getByText("Mobile command destination task", { exact: true }),
    ).toBeVisible();
    await expect(testPage.getByTestId("app-sidebar-layout")).toBeHidden();
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.8
test("keeps actions reachable on a desktop layout with a coarse pointer", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  await apiClient.seedTask(seedData.workspaceId, "Coarse pointer task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await page.setViewportSize({ width: 1024, height: 768 });
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: "dark" });
  await page.goto("/");
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("Coarse pointer task");
  await page.keyboard.press("Tab");
  const trigger = page.getByTestId("palette-task-actions-trigger");
  await trigger.tap();
  const menu = page.getByTestId("palette-task-actions");
  const priority = menu.getByRole("option", { name: "Priority" });
  await expect(priority).toBeVisible();
  for (const control of [trigger, priority])
    await expect.poll(async () => (await control.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await page.screenshot({
    path: test.info().outputPath("coarse.png"),
    animations: "disabled",
    scale: "css",
  });
  await priority.tap();
  await expect(menu.getByText("High", { exact: true })).toBeVisible();
});
