import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

test.describe("Workflow task completion on mobile", () => {
  test("keeps the final-step control and help disclosure touch accessible", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      `Mobile completion editor ${Date.now()}`,
    );
    await apiClient.createWorkflowStep(workflow.id, "Draft", 0, {
      is_start_step: true,
    });
    const final = await apiClient.createWorkflowStep(workflow.id, "Done", 1, {
      complete_task_on_enter: true,
    });

    const settings = new WorkflowSettingsPage(testPage);
    await settings.goto(seedData.workspaceId);
    const card = await settings.findWorkflowCard(workflow.name, { waitForName: true });
    await settings.openStepOptionMenu(card, "Draft", true);
    await expect(settings.stepOptionChoice("task-limit")).toBeVisible();
    await expect(settings.stepOptionChoice("complete-task")).toHaveCount(0);
    await testPage.keyboard.press("Escape");

    await settings.selectStep(card, "Done", true);
    const option = settings.stepOption(card, final.id, "complete-task");
    await expect(option).toContainText("Marks the task complete when it enters this step.");
    const remove = option.getByRole("button", { name: "Remove Complete the task" });
    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const box = await remove.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);

    await remove.tap();
    await expect(option).toHaveCount(0);
    await settings.addStepOption(card, "Done", "complete-task", true);
    await expect(option).toBeVisible();
    await remove.tap();
    await settings.saveChanges(true);
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    expect(steps.find((step) => step.id === final.id)?.complete_task_on_enter).toBe(false);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile workflow task completion");
  });
});
