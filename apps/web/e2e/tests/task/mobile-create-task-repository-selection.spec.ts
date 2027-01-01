import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import fs from "node:fs";
import path from "node:path";
import type { TaskCreateLastUsedApi } from "../../../lib/types/http";
import { expectPhoneAction, expectTouchControl } from "../../helpers/control-sizing";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { tabTo } from "../../helpers/keyboard-focus";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { dwell } from "../../helpers/causal-waits";

useRegularMode();

test.describe("Create task workspace repository picker on mobile", () => {
  test("opens parent workspace help and persists the selected layout", async ({
    testPage,
    apiClient,
  }) => {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();

    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Options", exact: true }).tap();
    const options = testPage.getByTestId("task-create-mobile-options");
    const layoutSetting = options.getByTestId("task-create-initial-workspace-layout-setting");
    await expect(layoutSetting).toBeVisible();
    const info = layoutSetting.getByTestId("task-create-initial-workspace-layout-info");
    await info.tap();
    await expect(
      testPage.getByTestId("task-create-initial-workspace-layout-help-drawer"),
    ).toBeVisible();
    await testPage.keyboard.press("Escape");

    const checkbox = layoutSetting.getByTestId("task-create-initial-workspace-layout-checkbox");
    await checkbox.tap();
    await expect(checkbox).toHaveAttribute("data-state", "checked");
    await options.getByRole("button", { name: "Done", exact: true }).tap();
    await dialog.getByTestId("task-title-input").fill("Mobile parent workspace task");
    await dialog.getByTestId("task-description-input").fill("Create beside the repository");
    await (await phoneTaskCreationAction(dialog)).tap();
    await expect(dialog).toHaveCount(0);

    const card = new KanbanPage(testPage).taskCardByTitle("Mobile parent workspace task");
    await expect(card).toBeVisible({ timeout: 20_000 });
    const cardTestId = await card.getAttribute("data-testid");
    const taskId = cardTestId?.replace(/^task-card-/, "");
    if (!taskId || taskId === cardTestId) throw new Error(`unexpected task card: ${cardTestId}`);
    await expect
      .poll(() => apiClient.getTask(taskId), { timeout: 15_000 })
      .toMatchObject({ initial_workspace_layout: "task_root" });
  });

  // @covers AC-TASKS-MIXED-REPOSITORIES-004.4, AC-TASKS-MIXED-REPOSITORIES-004.7, AC-TASKS-MIXED-REPOSITORIES-004.10
  test("marks an existing repository and ignores a duplicate selection", async ({
    testPage,
    prCapture,
  }) => {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.click();

    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const manager = testPage.getByTestId("mobile-repository-manager");
    const sheet = testPage.getByTestId("mobile-repository-sheet-content");
    const management = testPage.getByTestId("mobile-repository-management");
    const repositoryChips = management.getByTestId("repo-chip-trigger");

    const prompt = dialog.getByTestId("task-description-input");
    await prompt.fill("Preserve my draft");
    await expect(manager).toContainText("E2E Repo");
    await expect(manager).toContainText("main");
    await waitForFiniteAnimations(dialog);
    await expectPhoneAction(manager);
    await prCapture.screenshot("picker-selected");
    await manager.tap();
    await expect(management).toBeVisible();
    await expect(repositoryChips.first()).toContainText("E2E Repo");
    const add = management.getByTestId("mobile-repository-add");
    await expect(add).toHaveAccessibleName("Add repository or folder");
    await waitForFiniteAnimations(sheet);
    await expectTouchControl(add);
    const rowBox = await management.getByTestId("repo-chip").boundingBox();
    const addBox = await add.boundingBox();
    expect(rowBox!.x).toBeCloseTo(addBox!.x, 0);
    expect(rowBox!.width).toBeCloseTo(addBox!.width, 0);
    await prCapture.screenshot("picker-manage");
    await add.tap();
    await expect(sheet).toHaveCount(1);
    await sheet.getByTestId("task-repository-picker-input").fill("missing-repo-name");
    await expect(sheet.getByTestId("task-repository-local-option")).toHaveCount(0);
    await prCapture.screenshot("picker-no-matches");
    await testPage.getByTestId("mobile-repository-back").tap();
    await expect(repositoryChips).toHaveCount(1);
    await add.tap();
    const sourceOptions = testPage.getByTestId("workspace-source-menu-options");
    await expect(sourceOptions).toBeVisible();
    const selectedElsewhere = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "E2E Repo" });
    await expect(selectedElsewhere).toBeVisible();
    await expect(selectedElsewhere.getByTestId("already-added-repository-marker")).toBeVisible();
    await selectedElsewhere.tap();
    await expect(sheet).toBeHidden();
    await manager.tap();
    await expect(management).toBeVisible();
    await expect(repositoryChips).toHaveCount(1);
    await expect(repositoryChips.first()).toContainText("E2E Repo");
    await waitForFiniteAnimations(sheet);
    await testPage.getByTestId("mobile-repository-done").tap();
    await expect(manager).toContainText("E2E Repo");
    await dwell(
      testPage,
      300,
      "negative-assertion",
      "a tap must not leave a hover tooltip behind on touch; nothing is rendered to wait for, so the check has to outlast Radix's open delay first",
    );
    await expect(testPage.getByRole("tooltip")).toBeHidden();
    await assertNoDocumentHorizontalOverflow(testPage, "repository picker selection");
    await prCapture.screenshot("mobile-repository-chip-selection", {
      caption:
        "After mobile repository selection, the chip stays contained and no tooltip is shown.",
    });

    await manager.tap();
    await management.getByTestId("remove-repo-chip").tap();
    const done = testPage.getByTestId("mobile-repository-done");
    await done.tap();
    await expect(manager).toBeFocused();
    await expect(manager).toHaveText("Add repository or folder");
    await expect(dialog.getByText("An empty scratch workspace will be created.")).toBeVisible();
    await prCapture.screenshot("picker-empty");
    await manager.tap();
    await expect(sourceOptions).toBeVisible();
    await expect(management).toBeHidden();
    await waitForFiniteAnimations(sheet);
    await prCapture.screenshot("picker-empty-add");
    await done.tap();
    await expect(prompt).toContainText("Preserve my draft");
  });

  // @covers AC-TASKS-MIXED-REPOSITORIES-004.7, AC-TASKS-MIXED-REPOSITORIES-004.10
  test("keeps the last action reachable with long names on short phones", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    const { settings } = await apiClient.getUserSettings();
    const previous = settings.task_create_last_used as TaskCreateLastUsedApi | undefined;
    const root = fs.mkdtempSync(path.join(backend.tmpDir, "picker-"));
    const folders = Array.from({ length: 8 }, (_, index) => {
      const name = "long-workspace-folder-name-for-a-small-screen-" + index;
      const folder = path.join(root, name);
      fs.mkdirSync(folder);
      return { kind: "folder" as const, local_path: folder, display_name: name };
    });
    try {
      await apiClient.saveUserSettings({
        task_create_last_used: {
          workspace_sources_by_workspace: { [seedData.workspaceId]: folders },
        },
      });
      await testPage.setViewportSize({ width: 568, height: 320 });
      const mobile = new MobileKanbanPage(testPage);
      await mobile.goto();
      await mobile.mobileFab.tap();
      const manager = testPage.getByTestId("mobile-repository-manager");
      await expect(manager).toContainText("+7");
      await manager.tap();
      const sheet = testPage.getByTestId("mobile-repository-sheet-content");
      const add = sheet.getByTestId("mobile-repository-add");
      await expect(add).toBeVisible();
      await waitForFiniteAnimations(sheet);
      expect(await sheet.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
      await add.scrollIntoViewIfNeeded();
      await expect(add).toBeInViewport({ ratio: 0.99 });
      await prCapture.screenshot("picker-landscape");
      await add.tap({ position: { x: (await add.boundingBox())!.width - 4, y: 22 } });
      const back = testPage.getByTestId("mobile-repository-back");
      await expect(back).toBeVisible();
      await testPage.setViewportSize({ width: 568, height: 450 });
      await expect(sheet.getByTestId("task-repository-picker-input")).toBeInViewport();
      await prCapture.screenshot("picker-resized");
      await tabTo(back, "Shift+Tab");
      await expect(back).toBeFocused();
      await testPage.keyboard.press("Enter");
      const done = testPage.getByTestId("mobile-repository-done");
      await tabTo(done);
      await expect(done).toBeFocused();
      await testPage.keyboard.press("Enter");
      await expect(manager).toBeFocused();
      await expect(manager).toHaveCSS("outline-style", "solid");
      await testPage.keyboard.press("Tab");
      await tabTo(manager, "Shift+Tab");
      await expect(manager).toBeFocused();
      await testPage.keyboard.press("Enter");
      await expect(add).toBeVisible();
      await tabTo(add);
      await expect(add).toBeFocused();
      await testPage.keyboard.press("Enter");
      await back.tap();
      await done.tap();
      await expect(sheet).toBeHidden();
      for (const width of [320, 360, 390, 768]) {
        await testPage.setViewportSize({ width, height: 800 });
        await expect(manager).toBeVisible();
        if (width < 768) await expectPhoneAction(manager);
        await assertNoDocumentHorizontalOverflow(testPage, "long picker label");
        await expect(manager.getByText("+7")).toBeInViewport();
        if (width === 320) await prCapture.screenshot("picker-narrow");
        await manager.tap();
        await expect(sheet.getByTestId("workspace-folder-selection")).toHaveCount(8);
        await waitForFiniteAnimations(sheet);
        expect(await sheet.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
        if (width === 320) await prCapture.screenshot("picker-long");
        await testPage.getByTestId("mobile-repository-done").tap();
        await expect(sheet).toBeHidden();
      }
    } finally {
      await apiClient.saveUserSettings({
        task_create_last_used: previous ?? { workspace_sources_by_workspace: {} },
      });
      fs.rmSync(root, { recursive: true, force: true });
    }
  });
});

test("keeps the translated action usable with larger text in dark mode", async ({
  testPage,
  backend,
  prCapture,
}) => {
  await testPage
    .context()
    .addCookies([{ name: "kandev_locale", value: "fr", url: backend.frontendUrl }]);
  await testPage.emulateMedia({ colorScheme: "dark" });
  await testPage.setViewportSize({ width: 320, height: 800 });
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await testPage.addStyleTag({ content: "html { font-size: 125% !important }" });
  await mobile.mobileFab.tap();
  const manager = testPage.getByTestId("mobile-repository-manager");
  await expect(manager).toContainText("E2E Repo");
  await expect(testPage.locator("html")).toHaveClass(/dark/);
  await manager.press("Enter");
  const sheet = testPage.getByTestId("mobile-repository-sheet-content");
  const add = sheet.getByTestId("mobile-repository-add");
  await expect(add).toHaveText("Ajouter un dépôt ou un dossier");
  await waitForFiniteAnimations(sheet);
  await expectTouchControl(add);
  await expect(add).toBeInViewport({ ratio: 0.99 });
  expect(await sheet.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  for (const id of ["repo-chip-trigger", "branch-chip-trigger"]) {
    const label = sheet.getByTestId(id).locator("span").first();
    expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth), id).toBe(true);
  }
  await prCapture.screenshot("picker-translated");
  await add.press("Enter");
  await expect(sheet.getByTestId("workspace-source-menu-options")).toBeVisible();
});
