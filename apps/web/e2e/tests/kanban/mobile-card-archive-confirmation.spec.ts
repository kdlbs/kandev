import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { waitForHttp } from "../../helpers/causal-waits";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

const INLINE_CONFIRMATION_TEST_ID = "task-archive-inline-confirmation";
const TASK_TITLE = "Mobile Kanban archive confirmation";
type Rgb = readonly [number, number, number];

function parseRgb(value: string): Rgb {
  const match = value.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)(?:,\s*[\d.]+)?\)$/);
  if (!match) throw new Error(`Expected an RGB color, received ${value}`);
  return [Number(match[1]), Number(match[2]), Number(match[3])];
}

function relativeLuminance([red, green, blue]: Rgb): number {
  const linearize = (channel: number) => {
    const normalized = channel / 255;
    return normalized <= 0.03928 ? normalized / 12.92 : ((normalized + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linearize(red) + 0.7152 * linearize(green) + 0.0722 * linearize(blue);
}

function contrastRatio(foreground: Rgb, background: Rgb): number {
  const foregroundLuminance = relativeLuminance(foreground);
  const backgroundLuminance = relativeLuminance(background);
  const lighter = Math.max(foregroundLuminance, backgroundLuminance);
  const darker = Math.min(foregroundLuminance, backgroundLuminance);
  return (lighter + 0.05) / (darker + 0.05);
}

async function openArchiveMenu(testPage: Page, taskId: string): Promise<Locator> {
  const mobile = new MobileKanbanPage(testPage);
  const card = mobile.taskCard(taskId);
  const archiveTrigger = card.getByRole("button", { name: "More options" });
  await archiveTrigger.tap();

  const menu = testPage.locator('[data-slot="dropdown-menu-content"]:visible').last();
  await expect(menu).toBeVisible();
  const archiveItem = menu.getByRole("menuitem", { name: "Archive", exact: true });
  await expect(archiveItem).toBeVisible();
  await archiveItem.tap();
  return archiveTrigger;
}

test.describe("Mobile Kanban card archive confirmation", () => {
  test("uses a compact dark bottom sheet and archives the card after confirmation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    const task = await apiClient.createTask(seedData.workspaceId, TASK_TITLE, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      prepare_session: true,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    });
    await apiClient.createTask(seedData.workspaceId, "Mobile Kanban archive neighbor", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await expect(testPage.locator("html")).toHaveClass(/(^|\s)dark(\s|$)/);

    const card = mobile.taskCard(task.id);
    await expect(card).toBeVisible();
    const startUrl = testPage.url();
    const beforeBox = await card.boundingBox();
    if (!beforeBox) throw new Error("mobile archive task card has no layout box");

    const archiveTrigger = await openArchiveMenu(testPage, task.id);

    const dialog = testPage.getByRole("dialog", { name: /^Archive “/ });
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText(TASK_TITLE);
    await expect(dialog.getByRole("heading", { name: `Archive “${TASK_TITLE}”?` })).toBeVisible();
    await expect(dialog).toContainText(
      "Archiving deletes Git worktrees and local changes and stops running agent sessions.",
    );
    const details = dialog.getByRole("button", { name: "What happens to branches?" });
    const note = dialog.getByTestId("task-cleanup-notes");
    await expect(note).toBeHidden();
    await details.tap();
    await expect(note).toBeVisible();
    await waitForFiniteAnimations(dialog);
    await prCapture.screenshot("phone-branches", { caption: "Branch details on a phone." });
    await expect(note).toContainText("Unpublished local branches remain available.");
    await expect(note).toContainText("Integrated managed branches may be removed.");
    await details.tap();
    await expect(note).toBeHidden();
    await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Archive task", exact: true })).toBeVisible();
    await expect(testPage.getByTestId(INLINE_CONFIRMATION_TEST_ID)).toHaveCount(0);

    await waitForFiniteAnimations(dialog);
    await expect(testPage.getByText("Kandev update available", { exact: true })).toBeHidden();
    await prCapture.screenshot("after-dark", {
      caption: "Mobile Kanban uses a compact archive bottom sheet without changing card layout.",
    });
    const [dialogBox, viewport, surfaceColors] = await Promise.all([
      dialog.boundingBox(),
      testPage.evaluate(() => ({ width: window.innerWidth, height: window.innerHeight })),
      dialog.evaluate((element) => {
        const styles = getComputedStyle(element);
        const surface = getComputedStyle(element, "::before");
        return {
          backgroundColor: surface.backgroundColor,
          foregroundColor: styles.color,
          inset: Number.parseFloat(surface.left),
        };
      }),
    ]);
    if (!dialogBox) throw new Error("mobile archive dialog has no layout box");
    expect(dialogBox.x + surfaceColors.inset).toBeGreaterThanOrEqual(8);
    expect(
      viewport.width - (dialogBox.x + dialogBox.width) + surfaceColors.inset,
    ).toBeGreaterThanOrEqual(8);
    expect(dialogBox.y).toBeGreaterThanOrEqual(0);
    expect(dialogBox.y + dialogBox.height).toBeLessThanOrEqual(viewport.height);
    expect(Math.abs(dialogBox.y + dialogBox.height - viewport.height)).toBeLessThanOrEqual(1);
    expect(dialogBox.height).toBeLessThan(viewport.height * 0.8);
    expect(surfaceColors.backgroundColor).not.toBe("rgba(0, 0, 0, 0)");
    expect(surfaceColors.backgroundColor).toMatch(/^rgb/);
    expect(surfaceColors.foregroundColor).toMatch(/^rgb/);
    expect(relativeLuminance(parseRgb(surfaceColors.backgroundColor))).toBeLessThan(0.1);
    expect(
      contrastRatio(
        parseRgb(surfaceColors.foregroundColor),
        parseRgb(surfaceColors.backgroundColor),
      ),
    ).toBeGreaterThanOrEqual(4.5);

    for (const actionName of ["Cancel", "Archive task"]) {
      const actionBox = await dialog
        .getByRole("button", { name: actionName, exact: true })
        .boundingBox();
      if (!actionBox) throw new Error(`${actionName} action has no layout box`);
      expect(actionBox.height).toBeGreaterThanOrEqual(44);
    }
    const afterOpenBox = await card.boundingBox();
    if (!afterOpenBox)
      throw new Error("mobile archive task card disappeared while dialog was open");
    expect(afterOpenBox.height).toBeCloseTo(beforeBox.height, 1);
    expect(testPage.url()).toBe(startUrl);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile Kanban archive dialog");

    await dialog.getByRole("button", { name: "Cancel", exact: true }).tap();
    await expect(dialog).not.toBeVisible();
    await expect(archiveTrigger).toBeFocused();
    await expect(card).toBeVisible();
    expect(testPage.url()).toBe(startUrl);

    await openArchiveMenu(testPage, task.id);
    const reopenedDialog = testPage.getByRole("dialog", { name: /^Archive “/ });
    await expect(reopenedDialog).toBeVisible();
    const archiveResponse = waitForHttp(
      testPage,
      "POST",
      new RegExp(`/api/v1/tasks/${task.id}/archive$`),
    );
    await reopenedDialog.getByRole("button", { name: "Archive task", exact: true }).tap();
    await archiveResponse;
    await expect(card).not.toBeVisible();
  });

  test("bypasses the dialog when archive confirmation is disabled", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Mobile archive bypass", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.saveUserSettings({ confirm_task_archive: false });

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    const card = mobile.taskCard(task.id);
    await expect(card).toBeVisible();

    const archiveResponse = waitForHttp(
      testPage,
      "POST",
      new RegExp(`/api/v1/tasks/${task.id}/archive$`),
    );
    await openArchiveMenu(testPage, task.id);
    await archiveResponse;
    await expect(card).not.toBeVisible();
    await expect(testPage.getByRole("alertdialog")).toHaveCount(0);
    await expect(testPage.getByTestId("mobile-action-confirmation")).toHaveCount(0);
    await expect(testPage.getByTestId(INLINE_CONFIRMATION_TEST_ID)).toHaveCount(0);
  });
});
