import { clearWorkspaceSources } from "./create-task-workspace-contents-helpers";
import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { openCreateTaskDialog } from "../../helpers/create-task-dialog";
import { KanbanPage } from "../../pages/kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";
import {
  createRecoveryEstimateProfiles,
  selectExecutorProfile,
} from "./remote-01-estimates-helpers";

useRegularMode();
test.use({ viewport: { width: 1440, height: 900 } });

test("recovery estimates follow the selected profile without moving task controls", async ({
  testPage,
  apiClient,
}, testInfo) => {
  const profiles = await createRecoveryEstimateProfiles(apiClient, `${Date.now()}`);
  try {
    await new KanbanPage(testPage).goto();
    await openCreateTaskDialog(testPage);
    const dialog = testPage.getByTestId("create-task-dialog");
    await clearWorkspaceSources(dialog);
    const title = testPage.getByTestId("task-title-input");
    const description = testPage.getByTestId("task-description-input");
    await title.fill("Recovery estimate draft");
    await description.fill("Keep this prompt while executor profiles change.");
    const workflowRows = await dialog.getByTestId("workflow-selector-row").count();

    await selectExecutorProfile(testPage, profiles.sprites.name);
    await expect(testPage.getByTestId("submit-start-agent")).toBeEnabled();
    const selector = testPage.getByTestId("executor-profile-selector");
    const estimateTrigger = testPage.getByRole("button", { name: "View recovery estimates" });
    await expect(estimateTrigger).toHaveCount(1);
    await estimateTrigger.hover();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]');
    const estimate = tooltip.locator(':scope > [data-testid="executor-recovery-estimate"]');
    await expect(estimate).toBeVisible();
    await expect(estimate).toHaveCount(1);
    await expect(estimate).toContainText("Files stay until the workspace is removed");
    await expect(estimate).toContainText("Missed messages can be restored");
    await expect(testPage.getByRole("listbox")).toHaveCount(0);
    await expect(selector).toContainText(profiles.sprites.name);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-sprites-estimates.png"),
    });

    await selector.click();
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(selector).toBeFocused();
    await testPage.keyboard.press("Tab");
    await expect(estimateTrigger).toBeFocused();
    await expect(estimate).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);
    await expect(estimateTrigger).toBeFocused();

    await selectExecutorProfile(testPage, profiles.limited.name);
    await expect(estimateTrigger).toHaveCount(1);
    await estimateTrigger.hover();
    await expect(estimate).toContainText("Files may be lost if the machine is replaced");
    await expect(estimate).toContainText("Some messages may be lost if the connection drops");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-limited-estimates.png"),
    });

    await selectExecutorProfile(testPage, profiles.local.name);
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(0);
    await expect(testPage.locator('[data-slot="tooltip-content"]')).toHaveCount(0);
    await expect(title).toHaveValue("Recovery estimate draft");
    await expectTaskDescription(description, "Keep this prompt while executor profiles change.");
    await expect(dialog.getByTestId("workflow-selector-row")).toHaveCount(workflowRows);
    await expect(testPage.getByTestId("submit-start-agent")).toBeEnabled();
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-local-estimates.png"),
    });

    // A 720×450 CSS viewport matches the layout viewport of a 1440×900
    // screen at 200% browser zoom.
    await testPage.setViewportSize({ width: 720, height: 450 });
    await selectExecutorProfile(testPage, profiles.sprites.name);
    await estimateTrigger.hover();
    await expect(estimate).toBeVisible();
    const start = testPage.getByTestId("submit-start-agent");
    await expect(start).toBeVisible();
    const startBox = await start.boundingBox();
    const viewport = testPage.viewportSize();
    expect(startBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(startBox!.x).toBeGreaterThanOrEqual(0);
    expect(startBox!.y).toBeGreaterThanOrEqual(0);
    expect(startBox!.x + startBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(startBox!.y + startBox!.height).toBeLessThanOrEqual(viewport!.height);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-sprites-estimates-200-percent.png"),
    });
  } finally {
    await profiles.cleanup();
  }
});
