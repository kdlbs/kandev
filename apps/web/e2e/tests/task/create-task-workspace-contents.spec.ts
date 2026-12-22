import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import {
  clearWorkspaceSources,
  selectLocalExecutorProfile,
  selectExecutorProfile,
} from "./create-task-workspace-contents-helpers";
import type { Page } from "@playwright/test";

useRegularMode();

async function addFolderFromMenu(page: Page, folderPath: string) {
  const menu = page.getByTestId("workspace-source-menu");
  await menu.getByTestId("workspace-source-menu-folder").click();
  const picker = menu.getByTestId("folder-picker-inline");
  await expect(picker).toBeVisible();
  await picker.getByTestId("folder-picker-path-input").fill(folderPath);
  await picker.getByTestId("folder-picker-path-go").click();
  await expect(picker.getByTestId("folder-picker-choose")).toBeEnabled({ timeout: 15_000 });
  await picker.getByTestId("folder-picker-choose").click();
}

test.describe("Task creation workspace contents", () => {
  test("leaves a first-open empty workspace without a repository chip", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workspaceName = "First-open empty workspace";
    const workspace = await apiClient.createWorkspace(workspaceName);

    try {
      const workflow = await apiClient.createWorkflow(
        workspace.id,
        "First-open workflow",
        "simple",
      );
      await apiClient.saveUserSettings({
        workspace_id: workspace.id,
        workflow_filter_id: workflow.id,
        task_create_last_used: {
          repository_id: "",
          branch: "",
          agent_profile_id: seedData.agentProfileId,
          executor_profile_id: seedData.worktreeExecutorProfileId,
          workflow_ids_by_workspace: { [workspace.id]: workflow.id },
          workspace_sources_by_workspace: {},
        },
      });

      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("repo-chip")).toHaveCount(0);
      await expect(dialog.getByTestId("add-repository")).toHaveAttribute(
        "aria-label",
        "Add Repository/Folder",
      );

      const scratchHint = "An empty scratch workspace will be created.";
      const footer = dialog.getByTestId("task-create-dialog-footer");
      await expect(footer.getByText(scratchHint, { exact: true })).toHaveCount(1);
      await expect(dialog.getByText(scratchHint, { exact: true })).toHaveCount(1);
    } finally {
      await testPage
        .getByTestId("submit-cancel")
        .click()
        .catch(() => undefined);
      await apiClient.deleteWorkspace(workspace.id, workspaceName).catch(() => undefined);
    }
  });

  test("restores the complete last-used source order", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const folderPath = path.join(backend.tmpDir, "restored-task-assets");
    fs.mkdirSync(folderPath, { recursive: true });
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      task_create_last_used: {
        workspace_sources_by_workspace: {
          [seedData.workspaceId]: [
            { kind: "folder", local_path: folderPath, display_name: "restored-assets" },
            {
              kind: "repository",
              repository_id: seedData.repositoryId,
              base_branch: "main",
              checkout_branch: "main",
            },
          ],
        },
      },
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("workspace-folder-selection")).toContainText("restored-assets");
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);

    const sourceIds = await dialog
      .locator('[data-testid="workspace-folder-selection"], [data-testid="repo-chip"]')
      .evaluateAll((elements) => elements.map((element) => element.getAttribute("data-testid")));
    expect(sourceIds).toEqual(["workspace-folder-selection", "repo-chip"]);
    await dialog.getByTestId("submit-cancel").click();
    await expect(dialog).not.toBeVisible();
  });

  test("keeps local and remote repository chips after dismissing and reopening", async ({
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

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("remote-repo-chip-trigger")).toHaveText("acme/remote-repo");

    await dialog.getByTestId("add-repository").click();
    const localRepository = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "E2E Repo" });
    await expect(localRepository).toBeVisible({ timeout: 15_000 });
    await localRepository.click();
    await expect(dialog.getByTestId("repo-chip-trigger")).toContainText("E2E Repo");
    await dialog.getByTestId("submit-cancel").click();
    await expect(dialog).not.toBeVisible();

    await kanban.createTaskButton.first().click();
    await expect(dialog).toBeVisible();
    const localTrigger = dialog.getByTestId("repo-chip-trigger");
    const remoteTrigger = dialog.getByTestId("remote-repo-chip-trigger");
    await expect(localTrigger).toContainText("E2E Repo");
    await expect(localTrigger.locator(".tabler-icon-device-desktop")).toBeVisible();
    await expect(remoteTrigger).toHaveText("acme/remote-repo");
    await expect(remoteTrigger.locator(".tabler-icon-brand-github")).toBeVisible();
    if (prCapture.capturing) {
      await prCapture.screenshot("local-chip-restored-desktop", {
        caption: "Local repository chip uses the device icon on desktop",
        locator: localTrigger,
      });
      await prCapture.screenshot("github-chip-restored-desktop", {
        caption: "GitHub repository chip keeps its owner and repository name on desktop",
        locator: remoteTrigger,
      });
    }
  });

  // @covers AC-TASKS-MIXED-REPOSITORIES-004.3
  test("adds a folder and repository, then returns to scratch when both are removed", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    const folderPath = path.join(backend.tmpDir, "task-assets");
    fs.mkdirSync(folderPath, { recursive: true });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const { executors } = await apiClient.listExecutors();
    const localExecutor = executors.find((executor) =>
      ["local", "local_pc"].includes(executor.type),
    );
    const localProfile = localExecutor?.profiles?.[0];
    expect(
      localProfile,
      "a direct local executor profile is required by the fixture",
    ).toBeDefined();
    await dialog.getByTestId("executor-profile-selector").click();
    await testPage.getByRole("option", { name: new RegExp(localProfile!.name) }).click();
    const removeRepository = dialog.getByTestId("remove-repo-chip");
    const removeFolder = dialog.getByTestId("remove-workspace-folder");
    while ((await removeRepository.count()) > 0) await removeRepository.first().click();
    while ((await removeFolder.count()) > 0) await removeFolder.first().click();
    const add = dialog.getByTestId("add-repository");
    await expect(add).toHaveAttribute("aria-label", "Add Repository/Folder");
    await add.click();

    const options = testPage.getByTestId("workspace-source-menu-options");
    await expect(options.getByRole("tab")).toHaveText(["Repositories", "Folders", "Sets"]);
    await expect(testPage.getByTestId("task-repository-picker-input")).toBeVisible();
    const repositoryOption = options.getByTestId("workspace-source-menu-repository");
    await expect(repositoryOption).toHaveCSS("font-size", "12px");
    await expect(repositoryOption).toHaveCSS("min-height", "28px");
    await addFolderFromMenu(testPage, folderPath);
    await expect(dialog.getByTestId("workspace-folder-selection")).toContainText("task-assets");

    await expect(add).toHaveAccessibleName("Add");
    await add.click();
    const localRepository = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "E2E Repo" });
    await expect(localRepository).toBeVisible({ timeout: 15_000 });
    await localRepository.click();
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);

    await dialog.getByTestId("task-title-input").fill("Task with a local folder");
    await dialog
      .getByTestId("task-description-input")
      .fill("Keep the folder beside the repository");
    const responsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await dialog.getByTestId("submit-start-agent-chevron").click();
    await testPage.getByTestId("submit-create-without-agent").click();
    const response = await responsePromise;
    expect(response.ok()).toBe(true);
    const created = (await response.json()) as { id: string };
    await expect(dialog).not.toBeVisible({ timeout: 10_000 });

    const task = await apiClient.getTask(created.id);
    expect(task.repositories).toEqual([expect.objectContaining({ position: 1 })]);
    expect(task.workspace_folders).toEqual([
      expect.objectContaining({
        local_path: folderPath,
        display_name: "task-assets",
        position: 0,
      }),
    ]);

    await kanban.createTaskButton.first().click();
    await expect(dialog).toBeVisible();
    await expect(add).toHaveAccessibleName("Add");
    await removeRepository.click();
    await removeFolder.click();
    await expect(add).toHaveAccessibleName("Add Repository/Folder");
    await expect(dialog.getByText("An empty scratch workspace will be created.")).toBeVisible();
  });

  test("shows repository and folder cleanup consequences after reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(60_000);
    const title = "Reloaded Worktree folder task";
    const folderPath = path.join(backend.tmpDir, "reloaded-worktree-assets");
    fs.mkdirSync(folderPath, { recursive: true });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible();
    await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId);
    await clearWorkspaceSources(createDialog);

    const addSource = createDialog.getByTestId("add-repository");
    await addSource.click();
    await addFolderFromMenu(testPage, folderPath);
    await addSource.click();
    const repository = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "E2E Repo" });
    await expect(repository).toBeVisible({ timeout: 15_000 });
    await repository.click();

    await createDialog.getByTestId("task-title-input").fill(title);
    await createDialog
      .getByTestId("task-description-input")
      .fill("Keep this folder after task cleanup");
    const responsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await createDialog.getByTestId("submit-start-agent-chevron").click();
    await testPage.getByTestId("submit-create-without-agent").click();
    const response = await responsePromise;
    expect(response.ok()).toBe(true);
    const created = (await response.json()) as { id: string };
    await expect(createDialog).not.toBeVisible({ timeout: 10_000 });

    const task = await apiClient.getTask(created.id);
    expect(task.repositories).toHaveLength(1);
    expect(task.workspace_folders).toEqual([
      expect.objectContaining({ local_path: folderPath, display_name: "reloaded-worktree-assets" }),
    ]);

    await testPage.goto(`/t/${created.id}`);
    await testPage.reload();
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.openSidebarMenuAndClick(title, "Delete");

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
    await testPage.screenshot({ path: testInfo.outputPath("delete-worktree-folder-desktop.png") });
    await prCapture.screenshot("delete-worktree-folder-desktop", {
      caption: "Repository and host-folder cleanup consequences after reload",
    });
    await deleteDialog.getByRole("button", { name: "Cancel", exact: true }).click();
    expect((await apiClient.getTask(created.id)).id).toBe(created.id);
  });

  // @covers AC-TASKS-DELETE-RECOVERY-003.1-.5
  test("explains folder-only deletion and keep-files after reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const folderTitle = "Host folder only task";
    const folderPath = path.join(backend.tmpDir, "delete-dialog-folder-only");
    const seededFile = path.join(folderPath, "keep-this-file.txt");
    fs.mkdirSync(folderPath, { recursive: true });
    fs.writeFileSync(seededFile, "folder contents survive task deletion");
    let folderTaskId: string | undefined;
    let repositoryTaskId: string | undefined;
    let scratchTaskId: string | undefined;

    try {
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const folderCreateDialog = testPage.getByTestId("create-task-dialog");
      await expect(folderCreateDialog).toBeVisible();
      await selectLocalExecutorProfile(testPage, apiClient);
      await clearWorkspaceSources(folderCreateDialog);
      const addSource = folderCreateDialog.getByTestId("add-repository");
      await addSource.click();
      await addFolderFromMenu(testPage, folderPath);
      await folderCreateDialog.getByTestId("task-title-input").fill(folderTitle);
      await folderCreateDialog
        .getByTestId("task-description-input")
        .fill("Keep the selected folder after deleting this task");
      const folderCreateResponsePromise = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
      );
      await folderCreateDialog.getByTestId("submit-start-agent-chevron").click();
      await testPage.getByTestId("submit-create-without-agent").click();
      const folderCreateResponse = await folderCreateResponsePromise;
      expect(folderCreateResponse.ok()).toBe(true);
      folderTaskId = ((await folderCreateResponse.json()) as { id: string }).id;
      await expect(folderCreateDialog).not.toBeVisible({ timeout: 10_000 });
      const folderTask = await apiClient.getTask(folderTaskId);
      expect(folderTask.repositories ?? []).toHaveLength(0);
      expect(folderTask.workspace_folders).toEqual([
        expect.objectContaining({
          local_path: folderPath,
          display_name: "delete-dialog-folder-only",
        }),
      ]);

      await testPage.goto(`/t/${folderTaskId}`);
      await testPage.reload();
      const folderSession = new SessionPage(testPage);
      await folderSession.waitForLoad();
      await folderSession.openSidebarMenuAndClick(folderTitle, "Delete");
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
      await expect(folderNotice).toContainText("Only the task and its conversation are removed.");
      await expect(folderDeleteDialog.getByTestId("delete-keep-files-checkbox")).toHaveCount(0);
      await prCapture.screenshot("delete-folder-only-desktop", {
        caption: "Folder-only task deletion states that the selected folder survives",
      });

      const folderDeleteResponsePromise = testPage.waitForResponse(
        (response) =>
          response.url().includes(`/api/v1/tasks/${folderTaskId}`) &&
          response.request().method() === "DELETE",
      );
      await folderDeleteDialog.getByRole("button", { name: "Delete", exact: true }).click();
      expect((await folderDeleteResponsePromise).ok()).toBe(true);
      await expect(folderSession.taskInSidebar(folderTitle)).not.toBeVisible({ timeout: 15_000 });
      expect(fs.readFileSync(seededFile, "utf8")).toBe("folder contents survive task deletion");
      folderTaskId = undefined;

      const repositoryTitle = "Repository context task title verifies accessible truncation";
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const repositoryCreateDialog = testPage.getByTestId("create-task-dialog");
      await expect(repositoryCreateDialog).toBeVisible();
      await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId);
      await clearWorkspaceSources(repositoryCreateDialog);
      const addRepository = repositoryCreateDialog.getByTestId("add-repository");
      await addRepository.click();
      const repositoryOption = testPage
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "E2E Repo" });
      await expect(repositoryOption).toBeVisible({ timeout: 15_000 });
      await repositoryOption.click();
      await repositoryCreateDialog.getByTestId("task-title-input").fill(repositoryTitle);
      await repositoryCreateDialog
        .getByTestId("task-description-input")
        .fill("Explain where this workspace is kept");
      const repositoryCreateResponsePromise = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
      );
      await repositoryCreateDialog.getByTestId("submit-start-agent-chevron").click();
      await testPage.getByTestId("submit-create-without-agent").click();
      const repositoryCreateResponse = await repositoryCreateResponsePromise;
      expect(repositoryCreateResponse.ok()).toBe(true);
      repositoryTaskId = ((await repositoryCreateResponse.json()) as { id: string }).id;
      await expect(repositoryCreateDialog).not.toBeVisible({ timeout: 10_000 });

      await testPage.goto(`/t/${repositoryTaskId}`);
      await testPage.reload();
      const repositorySession = new SessionPage(testPage);
      await repositorySession.waitForLoad();
      const taskActionsMenu = testPage.getByTestId("task-topbar-actions-menu");
      await expect(taskActionsMenu).toBeVisible();
      await taskActionsMenu.click();
      await testPage.getByRole("menuitem", { name: "Delete", exact: true }).click();
      const repositoryDeleteDialog = testPage.getByRole("alertdialog");
      const heading = repositoryDeleteDialog.getByTestId("task-delete-heading");
      await expect(heading).toHaveAttribute("title", repositoryTitle);
      const repositoryContext = repositoryDeleteDialog.getByTestId("task-delete-context-panel");
      await expect(repositoryContext).toContainText("E2E Repo");
      await expect(repositoryContext).toContainText("main");
      const keepFilesCheckbox = repositoryDeleteDialog.getByTestId("delete-keep-files-checkbox");
      const keepFilesRow = await keepFilesCheckbox.locator("..").boundingBox();
      expect(keepFilesRow).not.toBeNull();
      expect(keepFilesRow!.height).toBeLessThanOrEqual(28);
      const info = repositoryDeleteDialog.getByTestId("delete-keep-files-info");
      await expect(info).toBeVisible();
      await info.hover();
      await expect(testPage.getByRole("tooltip")).toContainText(
        "Keeps the task's workspace folder and branches on this machine.",
      );
      await testPage.mouse.move(0, 0);
      const cancel = repositoryDeleteDialog.getByRole("button", { name: "Cancel", exact: true });
      await expect(cancel).toBeFocused();
      await testPage.keyboard.press("Tab");
      await testPage.keyboard.press("Tab");
      await testPage.keyboard.press("Tab");
      await expect(info).toBeFocused();
      await expect(testPage.getByRole("tooltip")).toContainText(
        "Kandev will not remove them later.",
      );
      await prCapture.screenshot("delete-repository-keep-files-info-desktop", {
        caption: "Desktop keep-files explanation opens on pointer hover and keyboard focus",
      });
      await cancel.click();
      expect((await apiClient.getTask(repositoryTaskId)).id).toBe(repositoryTaskId);

      const scratchTitle = "Scratch Worktree task";
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const scratchCreateDialog = testPage.getByTestId("create-task-dialog");
      await expect(scratchCreateDialog).toBeVisible();
      await selectExecutorProfile(testPage, apiClient, seedData.worktreeExecutorProfileId);
      await clearWorkspaceSources(scratchCreateDialog);
      await scratchCreateDialog.getByTestId("task-title-input").fill(scratchTitle);
      await scratchCreateDialog
        .getByTestId("task-description-input")
        .fill("Check cleanup copy for an empty scratch workspace");
      const scratchCreateResponsePromise = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
      );
      await scratchCreateDialog.getByTestId("submit-start-agent-chevron").click();
      await testPage.getByTestId("submit-create-without-agent").click();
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
      await scratchSession.openSidebarMenuAndClick(scratchTitle, "Delete");
      const scratchDeleteDialog = testPage.getByRole("alertdialog");
      await expect(scratchDeleteDialog).toBeVisible();
      await expect(
        scratchDeleteDialog
          .getByTestId("task-cleanup-effect")
          .filter({ hasText: "The task's git worktree and its branch will be deleted." }),
      ).toBeVisible();
      const scratchKeepFilesInfo = scratchDeleteDialog.getByTestId("delete-keep-files-info");
      await expect(scratchKeepFilesInfo).toBeVisible();
      await scratchKeepFilesInfo.hover();
      await expect(testPage.getByRole("tooltip")).toContainText(
        "Keeps the task's workspace folder and branches on this machine.",
      );
      await prCapture.screenshot("delete-scratch-worktree-desktop", {
        caption: "Desktop scratch Worktree deletion consequences and keep-files help",
      });
      await scratchDeleteDialog.getByRole("button", { name: "Cancel", exact: true }).click();
      expect((await apiClient.getTask(scratchTaskId)).id).toBe(scratchTaskId);
    } finally {
      if (folderTaskId) await apiClient.deleteTask(folderTaskId).catch(() => undefined);
      if (repositoryTaskId) await apiClient.deleteTask(repositoryTaskId).catch(() => undefined);
      if (scratchTaskId) await apiClient.deleteTask(scratchTaskId).catch(() => undefined);
    }
  });
});
