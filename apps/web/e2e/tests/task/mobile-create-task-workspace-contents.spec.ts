import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { expectTouchControl, expectTouchSquareControl } from "../../helpers/control-sizing";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { SessionPage } from "../../pages/session-page";
import {
  selectExecutorProfile,
  selectLocalExecutorProfile,
} from "./create-task-workspace-contents-helpers";

useRegularMode();

test("mobile task creation adds a folder through one contents sheet", async ({
  testPage,
  apiClient,
  backend,
  prCapture,
}) => {
  const folderPath = path.join(backend.tmpDir, "mobile-task-assets");
  fs.mkdirSync(folderPath, { recursive: true });

  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();
  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  const { executors } = await apiClient.listExecutors();
  const localExecutor = executors.find((executor) => ["local", "local_pc"].includes(executor.type));
  const localProfile = localExecutor?.profiles?.[0];
  expect(localProfile, "a direct local executor profile is required by the fixture").toBeDefined();
  await dialog.getByTestId("executor-profile-selector").tap();
  await testPage.getByRole("option", { name: new RegExp(localProfile!.name) }).tap();

  const manager = testPage.getByTestId("mobile-repository-manager");
  await manager.tap();
  const sheet = testPage.getByTestId("mobile-repository-sheet-content");
  await expect(sheet).toBeVisible();
  const management = sheet.getByTestId("mobile-repository-management");
  if (await management.isVisible().catch(() => false)) {
    await sheet.getByTestId("mobile-repository-add").tap();
  }

  const options = sheet.getByTestId("workspace-source-menu-options");
  await expect(options.getByRole("tab")).toHaveText(["Repositories", "Folders", "Sets"]);
  const search = sheet.getByTestId("task-repository-picker-input");
  await expectTouchControl(search);
  const height = (await sheet.boundingBox())!.height;
  expect(height).toBeGreaterThan(testPage.viewportSize()!.height * 0.6);
  await expect(options).toHaveCSS("border-bottom-width", "0px");
  expect((await search.boundingBox())!.width).toBeGreaterThan(
    (await options.boundingBox())!.width * 0.9,
  );
  await expect(search).toHaveCSS("font-size", "16px");
  expect(
    await search.evaluate((el) => parseFloat(getComputedStyle(el, "::placeholder").fontSize)),
  ).toBeLessThan(16);
  await prCapture.screenshot("picker-add-repositories");
  await expectTouchControl(sheet.getByTestId("task-repository-source-filter"));
  await expectTouchSquareControl(sheet.getByTestId("task-repository-picker-refresh"));
  for (const option of await options.locator("button").all()) {
    await expect(option).toBeVisible();
    expect((await option.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
  }
  await options.getByTestId("workspace-source-menu-folder").tap();

  const picker = sheet.getByTestId("folder-picker-inline");
  await expect(picker).toBeVisible();
  const pathInput = picker.getByTestId("folder-picker-path-input");
  await expectTouchControl(pathInput);
  expect((await sheet.boundingBox())!.height).toBeCloseTo(height, 0);
  await expect(pathInput).toHaveCSS("font-size", "16px");
  expect(
    await pathInput.evaluate((el) => parseFloat(getComputedStyle(el, "::placeholder").fontSize)),
  ).toBeLessThan(16);
  await prCapture.screenshot("picker-add-folders");
  const portrait = testPage.viewportSize()!;
  await testPage.setViewportSize({ width: 568, height: 320 });
  const firstFolder = picker.getByTestId("folder-picker-entry").first();
  await firstFolder.scrollIntoViewIfNeeded();
  await expect(firstFolder).toBeInViewport({ ratio: 0.98 });
  await expect(pathInput).toBeInViewport({ ratio: 0.98 });
  await testPage.setViewportSize(portrait);
  await expectTouchSquareControl(picker.getByTestId("folder-picker-path-go"));
  await picker.getByTestId("folder-picker-path-input").fill(folderPath);
  await picker.getByTestId("folder-picker-path-go").tap();
  await expect(picker.getByTestId("folder-picker-choose")).toBeEnabled({ timeout: 15_000 });
  await picker.getByTestId("folder-picker-choose").tap();

  await expect(sheet).not.toBeVisible();
  await expect(manager).toContainText("+1");
  await manager.tap();
  await expect(sheet.getByTestId("workspace-folder-selection")).toContainText("mobile-task-assets");
  await expect(sheet.getByTestId("repo-chip")).toHaveCount(1);
  await expect(testPage.getByRole("heading", { name: "Workspace contents (2)" })).toBeVisible();
  await prCapture.screenshot("picker-folder");
  await testPage.getByTestId("mobile-repository-done").tap();
  await assertNoDocumentHorizontalOverflow(testPage, "mobile task workspace contents");

  await dialog.getByTestId("task-title-input").fill("Mobile task with a local folder");
  await dialog.getByTestId("task-description-input").fill("Keep mobile workspace contents ordered");
  const responsePromise = testPage.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
  );
  await (await phoneTaskCreationAction(dialog)).tap();
  const response = await responsePromise;
  expect(response.ok()).toBe(true);
  const created = (await response.json()) as { id: string };
  await expect(dialog).not.toBeVisible({ timeout: 10_000 });

  const task = await apiClient.getTask(created.id);
  expect(task.repositories).toEqual([expect.objectContaining({ position: 0 })]);
  expect(task.workspace_folders).toEqual([
    expect.objectContaining({
      local_path: folderPath,
      display_name: "mobile-task-assets",
      position: 1,
    }),
  ]);
});

test("mobile task creation restores local and remote chips after dismissing", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const remoteUrl = "https://github.com/acme/remote-repo";
  await apiClient.saveUserSettings({
    workspace_id: seedData.workspaceId,
    task_create_last_used: {
      repository_id: "",
      branch: "",
      workspace_sources_by_workspace: {
        [seedData.workspaceId]: [
          { kind: "repository", github_url: remoteUrl, base_branch: "main" },
        ],
      },
    },
  });

  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();
  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  const manager = dialog.getByTestId("mobile-repository-manager");
  await manager.tap();
  const sheet = testPage.getByTestId("mobile-repository-sheet-content");
  await expect(sheet).toBeVisible();
  await sheet.getByTestId("mobile-repository-add").tap();
  const localRepository = testPage
    .getByTestId("task-repository-local-option")
    .and(testPage.locator(`[data-repository-id="${seedData.repositoryId}"]`));
  await expect(localRepository).toBeVisible({ timeout: 15_000 });
  await localRepository.tap();

  await expect(sheet).not.toBeVisible();
  await manager.tap();
  await expect(sheet.getByTestId("repo-chip-trigger")).toContainText("E2E Repo");
  await expect(sheet.getByTestId("remote-repo-chip-trigger")).toHaveText("acme/remote-repo");
  await waitForFiniteAnimations(sheet);
  await testPage.getByTestId("mobile-repository-done").tap();
  await expect(sheet).not.toBeVisible();
  await dialog.getByTestId("submit-cancel").tap();
  await expect(dialog).not.toBeVisible();

  await mobile.mobileFab.tap();
  await expect(dialog).toBeVisible();
  await manager.tap();
  await expect(sheet.getByTestId("repo-chip-trigger")).toContainText("E2E Repo");
  const localTrigger = sheet.getByTestId("repo-chip-trigger");
  const remoteTrigger = sheet.getByTestId("remote-repo-chip-trigger");
  await expect(localTrigger.locator(".tabler-icon-device-desktop")).toBeVisible();
  await expect(remoteTrigger).toHaveText("acme/remote-repo");
  await expect(remoteTrigger.locator(".tabler-icon-brand-github")).toBeVisible();
  if (prCapture.capturing) {
    await prCapture.screenshot("local-chip-restored-phone", {
      caption: "Local repository chip uses the device icon on phone",
      locator: localTrigger,
    });
    await prCapture.screenshot("github-chip-restored-phone", {
      caption: "GitHub repository chip keeps its owner and repository name on phone",
      locator: remoteTrigger,
    });
  }
});

test("mobile delete preflight shows repository and folder consequences after reload", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(60_000);
  const title = "Mobile reloaded Worktree folder task";
  const folderPath = path.join(backend.tmpDir, "mobile-reloaded-worktree-assets");
  fs.mkdirSync(folderPath, { recursive: true });

  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();
  const createDialog = testPage.getByTestId("create-task-dialog");
  await expect(createDialog).toBeVisible();
  await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId, true);

  const manager = testPage.getByTestId("mobile-repository-manager");
  await manager.tap();
  const sheet = testPage.getByTestId("mobile-repository-sheet-content");
  await expect(sheet).toBeVisible();
  const management = sheet.getByTestId("mobile-repository-management");
  if (await management.isVisible().catch(() => false)) {
    await sheet.getByTestId("mobile-repository-add").tap();
  }
  await sheet
    .getByTestId("workspace-source-menu-options")
    .getByTestId("workspace-source-menu-folder")
    .tap();
  const picker = sheet.getByTestId("folder-picker-inline");
  await expect(picker).toBeVisible();
  await picker.getByTestId("folder-picker-path-input").fill(folderPath);
  await picker.getByTestId("folder-picker-path-go").tap();
  await expect(picker.getByTestId("folder-picker-choose")).toBeEnabled({ timeout: 15_000 });
  await picker.getByTestId("folder-picker-choose").tap();
  await expect(sheet).not.toBeVisible();
  await manager.tap();
  await expect(sheet.getByTestId("workspace-folder-selection")).toContainText(
    "mobile-reloaded-worktree-assets",
  );
  await expect(sheet.getByTestId("repo-chip")).toHaveCount(1);
  await testPage.getByTestId("mobile-repository-done").tap();

  await createDialog.getByTestId("task-title-input").fill(title);
  await createDialog
    .getByTestId("task-description-input")
    .fill("Keep this folder after task cleanup");
  const responsePromise = testPage.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
  );
  await (await phoneTaskCreationAction(createDialog)).tap();
  const response = await responsePromise;
  expect(response.ok()).toBe(true);
  const created = (await response.json()) as { id: string };
  await expect(createDialog).not.toBeVisible({ timeout: 10_000 });

  const task = await apiClient.getTask(created.id);
  expect(task.repositories).toHaveLength(1);
  expect(task.workspace_folders).toEqual([
    expect.objectContaining({
      local_path: folderPath,
      display_name: "mobile-reloaded-worktree-assets",
    }),
  ]);

  await testPage.goto(`/t/${created.id}`);
  await testPage.reload();
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await openPhoneTaskSwitcher(testPage);
  const taskSheet = testPage.getByRole("dialog", { name: "Tasks" });
  const taskRow = taskSheet.getByTestId("sidebar-task-item").filter({ hasText: title });
  await expect(taskRow).toHaveCount(1);
  await taskRow.getByRole("button", { name: "Task actions" }).tap();
  const actions = testPage.getByTestId("sidebar-task-action-sheet");
  const deleteAction = actions.getByRole("button", { name: "Delete", exact: true });
  await deleteAction.scrollIntoViewIfNeeded();
  await expectTouchControl(deleteAction);
  await deleteAction.tap();

  const deleteDialog = testPage.getByRole("alertdialog");
  await expect(deleteDialog).toBeVisible();
  await expect(
    deleteDialog
      .getByTestId("task-cleanup-effect")
      .filter({ hasText: "The task's git worktree and its branch will be deleted." }),
  ).toBeVisible();
  await expect(
    deleteDialog.getByTestId("task-cleanup-note").filter({
      hasText: "Folders used by this task are not deleted. Their files stay where they are.",
    }),
  ).toBeVisible();
  await assertNoDocumentHorizontalOverflow(testPage, "mobile delete preflight");
  await testPage.screenshot({ path: testInfo.outputPath("delete-worktree-folder-phone.png") });
  await prCapture.screenshot("delete-worktree-folder-phone", {
    caption: "Repository and host-folder cleanup consequences on phone",
  });
  await deleteDialog.getByRole("button", { name: "Cancel", exact: true }).tap();
  expect((await apiClient.getTask(created.id)).id).toBe(created.id);
});

// @covers AC-TASKS-DELETE-RECOVERY-003.1-.5
test("mobile delete explains folder survival and keep-files after reload", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const folderTitle = "Mobile host folder only task";
  const folderPath = path.join(backend.tmpDir, "mobile-delete-dialog-folder-only");
  const seededFile = path.join(folderPath, "keep-this-file.txt");
  fs.mkdirSync(folderPath, { recursive: true });
  fs.writeFileSync(seededFile, "folder contents survive task deletion");
  let folderTaskId: string | undefined;
  let repositoryTaskId: string | undefined;
  let scratchTaskId: string | undefined;

  try {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();
    const folderCreateDialog = testPage.getByTestId("create-task-dialog");
    await expect(folderCreateDialog).toBeVisible();
    await selectLocalExecutorProfile(testPage, apiClient, true);
    const folderManager = folderCreateDialog.getByTestId("mobile-repository-manager");
    await folderManager.tap();
    const folderSheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(folderSheet).toBeVisible();
    const folderManagement = folderSheet.getByTestId("mobile-repository-management");
    if (await folderManagement.isVisible().catch(() => false)) {
      const removeRepositories = folderManagement.getByTestId("remove-repo-chip");
      while ((await removeRepositories.count()) > 0) await removeRepositories.first().tap();
      const removeFolders = folderManagement.getByTestId("remove-workspace-folder");
      while ((await removeFolders.count()) > 0) await removeFolders.first().tap();
      await folderSheet.getByTestId("mobile-repository-add").tap();
    }
    await folderSheet
      .getByTestId("workspace-source-menu-options")
      .getByTestId("workspace-source-menu-folder")
      .tap();
    const folderPicker = folderSheet.getByTestId("folder-picker-inline");
    await expect(folderPicker).toBeVisible();
    await folderPicker.getByTestId("folder-picker-path-input").fill(folderPath);
    await folderPicker.getByTestId("folder-picker-path-go").tap();
    await expect(folderPicker.getByTestId("folder-picker-choose")).toBeEnabled({ timeout: 15_000 });
    await folderPicker.getByTestId("folder-picker-choose").tap();
    await expect(folderSheet).not.toBeVisible();
    await folderManager.tap();
    await expect(folderSheet.getByTestId("workspace-folder-selection")).toContainText(
      "mobile-delete-dialog-folder-only",
    );
    await expect(folderSheet.getByTestId("repo-chip")).toHaveCount(0);
    await testPage.getByTestId("mobile-repository-done").tap();
    await folderCreateDialog.getByTestId("task-title-input").fill(folderTitle);
    await folderCreateDialog
      .getByTestId("task-description-input")
      .fill("Keep the selected folder after deleting this task");
    const folderCreateResponsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await (await phoneTaskCreationAction(folderCreateDialog)).tap();
    const folderCreateResponse = await folderCreateResponsePromise;
    expect(folderCreateResponse.ok()).toBe(true);
    folderTaskId = ((await folderCreateResponse.json()) as { id: string }).id;
    await expect(folderCreateDialog).not.toBeVisible({ timeout: 10_000 });
    const folderTask = await apiClient.getTask(folderTaskId);
    expect(folderTask.repositories ?? []).toHaveLength(0);
    expect(folderTask.workspace_folders).toEqual([
      expect.objectContaining({
        local_path: folderPath,
        display_name: "mobile-delete-dialog-folder-only",
      }),
    ]);

    await testPage.goto(`/t/${folderTaskId}`);
    await testPage.reload();
    const folderSession = new SessionPage(testPage);
    await folderSession.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    const folderTaskSheet = testPage.getByRole("dialog", { name: "Tasks" });
    const folderTaskRow = folderTaskSheet
      .getByTestId("sidebar-task-item")
      .filter({ hasText: folderTitle });
    await expect(folderTaskRow).toHaveCount(1);
    await folderTaskRow.getByRole("button", { name: "Task actions" }).tap();
    const folderActions = testPage.getByTestId("sidebar-task-action-sheet");
    const folderDeleteMenuItem = folderActions.getByRole("button", { name: "Delete", exact: true });
    await folderDeleteMenuItem.scrollIntoViewIfNeeded();
    await expectTouchControl(folderDeleteMenuItem);
    await folderDeleteMenuItem.tap();

    const folderDeleteDialog = testPage.getByRole("alertdialog");
    await expect(folderDeleteDialog.getByTestId("task-delete-heading")).toHaveText(
      `Delete "${folderTitle}"`,
    );
    const folderContext = folderDeleteDialog.getByTestId("task-delete-context-panel");
    await expect(folderContext).toContainText("Runs on");
    await expect(folderContext).toContainText("Local");
    await expect(folderContext).toContainText("this machine");
    await expect(folderContext).toContainText(/Local\s*·\s*this machine/);
    await expect(folderContext).toContainText(folderPath);
    const folderNotice = folderDeleteDialog.getByTestId("folder-only-delete-notice");
    await expect(folderNotice).toContainText("Your folder is not deleted");
    await expect(folderDeleteDialog.getByTestId("delete-keep-files-checkbox")).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile folder-only delete dialog");
    await testPage.screenshot({ path: testInfo.outputPath("delete-folder-only-phone.png") });
    await prCapture.screenshot("delete-folder-only-phone", {
      caption: "Phone folder-only deletion shows that the folder and files survive",
    });
    const folderDeleteResponsePromise = testPage.waitForResponse(
      (response) =>
        response.url().includes(`/api/v1/tasks/${folderTaskId}`) &&
        response.request().method() === "DELETE",
    );
    await folderDeleteDialog.getByRole("button", { name: "Delete", exact: true }).tap();
    expect((await folderDeleteResponsePromise).ok()).toBe(true);
    expect(fs.readFileSync(seededFile, "utf8")).toBe("folder contents survive task deletion");
    folderTaskId = undefined;

    const repositoryTitle = "Mobile repository task title verifies accessible truncation";
    await mobile.goto();
    await mobile.mobileFab.tap();
    const repositoryCreateDialog = testPage.getByTestId("create-task-dialog");
    await expect(repositoryCreateDialog).toBeVisible();
    await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId, true);
    const repositoryManager = repositoryCreateDialog.getByTestId("mobile-repository-manager");
    await repositoryManager.tap();
    const repositorySheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(repositorySheet).toBeVisible();
    const repositoryManagement = repositorySheet.getByTestId("mobile-repository-management");
    if (await repositoryManagement.isVisible().catch(() => false)) {
      const removeFolders = repositoryManagement.getByTestId("remove-workspace-folder");
      while ((await removeFolders.count()) > 0) await removeFolders.first().tap();
      await repositorySheet.getByTestId("mobile-repository-add").tap();
    }
    const repositoryOption = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "E2E Repo" });
    await expect(repositoryOption).toBeVisible({ timeout: 15_000 });
    await repositoryOption.tap();
    await expect(repositorySheet).not.toBeVisible();
    await repositoryManager.tap();
    await expect(repositorySheet.getByTestId("repo-chip")).toHaveCount(1);
    await testPage.getByTestId("mobile-repository-done").tap();
    await repositoryCreateDialog.getByTestId("task-title-input").fill(repositoryTitle);
    await repositoryCreateDialog
      .getByTestId("task-description-input")
      .fill("Explain where this workspace is kept");
    const repositoryCreateResponsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await (await phoneTaskCreationAction(repositoryCreateDialog)).tap();
    const repositoryCreateResponse = await repositoryCreateResponsePromise;
    expect(repositoryCreateResponse.ok()).toBe(true);
    repositoryTaskId = ((await repositoryCreateResponse.json()) as { id: string }).id;
    await expect(repositoryCreateDialog).not.toBeVisible({ timeout: 10_000 });

    await testPage.goto(`/t/${repositoryTaskId}`);
    await testPage.reload();
    const repositorySession = new SessionPage(testPage);
    await repositorySession.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    const repositoryTaskSheet = testPage.getByRole("dialog", { name: "Tasks" });
    const repositoryTaskRow = repositoryTaskSheet
      .getByTestId("sidebar-task-item")
      .filter({ hasText: repositoryTitle });
    await expect(repositoryTaskRow).toHaveCount(1);
    await repositoryTaskRow.getByRole("button", { name: "Task actions" }).tap();
    const repositoryActions = testPage.getByTestId("sidebar-task-action-sheet");
    const repositoryDeleteMenuItem = repositoryActions.getByRole("button", {
      name: "Delete",
      exact: true,
    });
    await repositoryDeleteMenuItem.scrollIntoViewIfNeeded();
    await expectTouchControl(repositoryDeleteMenuItem);
    await repositoryDeleteMenuItem.tap();

    const repositoryDeleteDialog = testPage.getByRole("alertdialog");
    const heading = repositoryDeleteDialog.getByTestId("task-delete-heading");
    await expect(heading).toHaveAttribute("title", repositoryTitle);
    const headingText = heading.locator("span");
    await expect(headingText).toHaveText(`Delete "${repositoryTitle}"`);
    const headingMetrics = await headingText.evaluate((element) => {
      const style = window.getComputedStyle(element);
      return {
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
        textOverflow: style.textOverflow,
        whiteSpace: style.whiteSpace,
      };
    });
    expect(headingMetrics.textOverflow).toBe("ellipsis");
    expect(headingMetrics.whiteSpace).toBe("nowrap");
    expect(headingMetrics.scrollWidth).toBeGreaterThan(headingMetrics.clientWidth);
    const repositoryContext = repositoryDeleteDialog.getByTestId("task-delete-context-panel");
    await expect(repositoryContext).toContainText("E2E Repo");
    await expect(repositoryContext).toContainText("main");
    const info = repositoryDeleteDialog.getByTestId("delete-keep-files-info");
    await expectTouchControl(info, "keep-files information control");
    await info.tap();
    const disclosure = repositoryDeleteDialog.getByTestId("delete-keep-files-info-disclosure");
    await expect(disclosure).toContainText(
      "Keeps the task's workspace folder and branches on this machine.",
    );
    const keepFilesCheckbox = repositoryDeleteDialog.getByTestId("delete-keep-files-checkbox");
    const keepFilesRowBounds = await keepFilesCheckbox.locator("..").boundingBox();
    const disclosureBounds = await disclosure.boundingBox();
    expect(keepFilesRowBounds).not.toBeNull();
    expect(disclosureBounds).not.toBeNull();
    expect(disclosureBounds!.y).toBeGreaterThanOrEqual(
      keepFilesRowBounds!.y + keepFilesRowBounds!.height,
    );
    await expectTouchControl(keepFilesCheckbox.locator(".."), "keep-files option");
    await expect(keepFilesCheckbox).toHaveAttribute("aria-checked", "false");
    await repositoryDeleteDialog.getByText("This action cannot be undone.").tap();
    await expect(disclosure).not.toBeVisible();
    await expect(repositoryDeleteDialog).toBeVisible();
    await info.tap();
    await expect(disclosure).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "mobile keep-files explanation");
    await testPage.screenshot({
      path: testInfo.outputPath("delete-repository-keep-files-info-phone.png"),
    });
    await prCapture.screenshot("delete-repository-keep-files-info-phone", {
      caption: "Phone keep-files explanation opens inline with a touch-sized control",
    });
    await repositoryDeleteDialog.getByRole("button", { name: "Cancel", exact: true }).tap();
    expect((await apiClient.getTask(repositoryTaskId)).id).toBe(repositoryTaskId);

    const scratchTitle = "Mobile scratch Worktree task";
    await mobile.goto();
    await mobile.mobileFab.tap();
    const scratchCreateDialog = testPage.getByTestId("create-task-dialog");
    await expect(scratchCreateDialog).toBeVisible();
    await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId, true);
    const scratchManager = scratchCreateDialog.getByTestId("mobile-repository-manager");
    await scratchManager.tap();
    const scratchSheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(scratchSheet).toBeVisible();
    const scratchManagement = scratchSheet.getByTestId("mobile-repository-management");
    if (await scratchManagement.isVisible().catch(() => false)) {
      const removeRepositories = scratchManagement.getByTestId("remove-repo-chip");
      while ((await removeRepositories.count()) > 0) await removeRepositories.first().tap();
      const removeFolders = scratchManagement.getByTestId("remove-workspace-folder");
      while ((await removeFolders.count()) > 0) await removeFolders.first().tap();
    }
    await testPage.getByTestId("mobile-repository-done").tap();
    await scratchCreateDialog.getByTestId("task-title-input").fill(scratchTitle);
    await scratchCreateDialog
      .getByTestId("task-description-input")
      .fill("Check cleanup copy for an empty scratch workspace");
    const scratchCreateResponsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await (await phoneTaskCreationAction(scratchCreateDialog)).tap();
    const scratchCreateResponse = await scratchCreateResponsePromise;
    expect(scratchCreateResponse.ok()).toBe(true);
    scratchTaskId = ((await scratchCreateResponse.json()) as { id: string }).id;
    await expect(scratchCreateDialog).not.toBeVisible({ timeout: 10_000 });
    const scratchTask = await apiClient.getTask(scratchTaskId);
    expect(scratchTask.repositories ?? []).toHaveLength(0);
    expect(scratchTask.workspace_folders ?? []).toHaveLength(0);

    await testPage.goto(`/t/${scratchTaskId}`);
    await testPage.reload();
    const scratchSession = new SessionPage(testPage);
    await scratchSession.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    const scratchTaskSheet = testPage.getByRole("dialog", { name: "Tasks" });
    const scratchTaskRow = scratchTaskSheet
      .getByTestId("sidebar-task-item")
      .filter({ hasText: scratchTitle });
    await expect(scratchTaskRow).toHaveCount(1);
    await scratchTaskRow.getByRole("button", { name: "Task actions" }).tap();
    const scratchActions = testPage.getByTestId("sidebar-task-action-sheet");
    const scratchDeleteMenuItem = scratchActions.getByRole("button", {
      name: "Delete",
      exact: true,
    });
    await scratchDeleteMenuItem.scrollIntoViewIfNeeded();
    await expectTouchControl(scratchDeleteMenuItem);
    await scratchDeleteMenuItem.tap();
    const scratchDeleteDialog = testPage.getByRole("alertdialog");
    await expect(scratchDeleteDialog).toBeVisible();
    await expect(
      scratchDeleteDialog
        .getByTestId("task-cleanup-effect")
        .filter({ hasText: "The task's git worktree and its branch will be deleted." }),
    ).toBeVisible();
    const scratchKeepFilesInfo = scratchDeleteDialog.getByTestId("delete-keep-files-info");
    await expectTouchControl(scratchKeepFilesInfo, "scratch keep-files information control");
    await scratchKeepFilesInfo.tap();
    await expect(
      scratchDeleteDialog.getByTestId("delete-keep-files-info-disclosure"),
    ).toContainText("Keeps the task's workspace folder and branches on this machine.");
    await assertNoDocumentHorizontalOverflow(testPage, "mobile scratch delete dialog");
    await prCapture.screenshot("delete-scratch-worktree-phone", {
      caption: "Phone scratch Worktree deletion consequences and keep-files disclosure",
    });
    await scratchDeleteDialog.getByRole("button", { name: "Cancel", exact: true }).tap();
    expect((await apiClient.getTask(scratchTaskId)).id).toBe(scratchTaskId);
  } finally {
    if (folderTaskId) await apiClient.deleteTask(folderTaskId).catch(() => undefined);
    if (repositoryTaskId) await apiClient.deleteTask(repositoryTaskId).catch(() => undefined);
    if (scratchTaskId) await apiClient.deleteTask(scratchTaskId).catch(() => undefined);
  }
});
