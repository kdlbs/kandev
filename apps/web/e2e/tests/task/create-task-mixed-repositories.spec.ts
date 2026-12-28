import { test, checkRepositoryOrder, choosePickerOrder } from "../../helpers/repository-order";
import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect } from "../../fixtures/test-base";
import { expectControlHeight, expectPhoneAction } from "../../helpers/control-sizing";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { makeGitEnv } from "../../helpers/git-helper";
import { openTaskRepositoryPicker } from "../../helpers/task-repository-picker";
import { expectPromptKeepsFocusAfterOutsideDismissal } from "../../helpers/popover-prompt-dismissal";
import { useRegularMode } from "../../helpers/regular-mode";
import {
  getWorkspaceRepositoryRecentUse,
  registerManagedProviderRepository,
  registerTaskWorktreeRepository,
} from "../../helpers/repository-picker-recency";
import { KanbanPage } from "../../pages/kanban-page";

useRegularMode();

type TaskRepositoryRow = {
  repository_id: string;
  base_branch?: string;
  position: number;
};

type RepositoryRecord = {
  id: string;
  provider?: string;
  provider_owner?: string;
  provider_name?: string;
};

async function seedRemoteRepository(apiClient: ApiClient): Promise<void> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubAddRepos("mock-user", [
    { full_name: "mock-user/mixed-alpha", owner: "mock-user", name: "mixed-alpha", private: false },
    { full_name: "mock-user/kandev", owner: "mock-user", name: "kandev", private: false },
    {
      full_name: "mock-user/kandev-plugin-voice",
      owner: "mock-user",
      name: "kandev-plugin-voice",
      private: false,
    },
  ]);
  await apiClient.mockGitHubAddBranches("mock-user", "mixed-alpha", [
    { name: "main" },
    { name: "develop" },
  ]);
}

async function createLocalTarget(
  apiClient: ApiClient,
  backendTmpDir: string,
  workspaceId: string,
  name = "Mixed Local Target",
  directory = "mixed-local-target",
): Promise<{ id: string }> {
  const repositoryPath = path.join(backendTmpDir, "repos", directory);
  fs.mkdirSync(repositoryPath, { recursive: true });
  const gitEnv = makeGitEnv(backendTmpDir);
  execSync("git init -b main", { cwd: repositoryPath, env: gitEnv });
  execSync('git commit --allow-empty -m "init"', { cwd: repositoryPath, env: gitEnv });
  execSync("git checkout -b develop", { cwd: repositoryPath, env: gitEnv });
  return apiClient.createRepository(workspaceId, repositoryPath, "main", {
    name,
  });
}

async function getTaskRepositories(
  apiClient: ApiClient,
  taskId: string,
): Promise<TaskRepositoryRow[]> {
  const response = await apiClient.rawRequest("GET", `/api/v1/tasks/${taskId}`);
  expect(response.ok).toBe(true);
  const body = (await response.json()) as { repositories?: TaskRepositoryRow[] };
  return body.repositories ?? [];
}

async function getRepository(
  apiClient: ApiClient,
  repositoryId: string,
): Promise<RepositoryRecord> {
  const response = await apiClient.rawRequest("GET", `/api/v1/repositories/${repositoryId}`);
  expect(response.ok).toBe(true);
  return (await response.json()) as RepositoryRecord;
}

test.describe("Create task mixed repository selection", () => {
  test.describe.configure({ retries: 1 });

  // @covers AC-TASKS-REPO-PICKER-RANKING-001.1, AC-TASKS-REPO-PICKER-RANKING-001.2, AC-TASKS-REPO-PICKER-RANKING-002.1, AC-TASKS-REPO-PICKER-RANKING-002.2, AC-TASKS-REPO-PICKER-RANKING-003.1, AC-TASKS-REPO-PICKER-RANKING-003.2, AC-TASKS-REPO-PICKER-RANKING-004.3, AC-TASKS-REPO-PICKER-RANKING-004.4
  test("submits local, remote, and local rows in insertion order", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    await seedRemoteRepository(apiClient);
    const secondLocal = await createLocalTarget(apiClient, backend.tmpDir, seedData.workspaceId);
    const pathOnlyLocal = await createLocalTarget(
      apiClient,
      backend.tmpDir,
      seedData.workspaceId,
      "Path Only Local",
      path.join("kandev", "path-only-local"),
    );
    const managedClone = await registerManagedProviderRepository(apiClient, backend.tmpDir, {
      workspaceId: seedData.workspaceId,
      provider: "github",
      providerHost: "github.com",
      owner: "mock-user",
      name: "mixed-alpha",
    });
    const taskWorktree = await registerTaskWorktreeRepository(
      apiClient,
      backend.tmpDir,
      seedData.workspaceId,
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("repo-chip").first()).toContainText("E2E Repo");

    await openTaskRepositoryPicker(testPage);
    const remoteOption = testPage
      .getByTestId("task-repository-remote-option")
      .filter({ hasText: "mock-user/mixed-alpha" });
    await expect(remoteOption).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("task-repository-source-filter")).toHaveValue("");
    await expect(
      testPage
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "Mixed Local Target" }),
    ).toBeVisible();
    await waitForFiniteAnimations(testPage.getByTestId("workspace-source-menu"));
    await prCapture.screenshot("desktop-repository-picker", {
      caption: "Desktop repository picker with local and remote results in one list.",
    });
    await remoteOption.click();

    await openTaskRepositoryPicker(testPage, { provider: "local" });
    await testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "Mixed Local Target" })
      .click();

    await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
    await expect(dialog.getByTestId("remote-repo-chip")).toHaveCount(1);
    await expect(dialog.getByTestId("repo-chip").nth(0)).toContainText("E2E Repo");
    await expect(dialog.getByTestId("remote-repo-chip")).toContainText("mixed-alpha");
    await expect(dialog.getByTestId("repo-chip").nth(1)).toContainText("Mixed Local Target");
    await expect(testPage.getByTestId("workspace-source-menu")).toBeHidden();
    await dialog.getByTestId("repo-chip-trigger").first().click();
    const option = testPage.getByRole("option").filter({ hasText: "Mixed Local Target" }).first();
    await expect(option).toBeVisible();
    await testPage.locator("[cmdk-input]:visible").last().fill("mixed");
    await choosePickerOrder(testPage, false, "Alphabetical");
    await expect(option).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(option).toBeHidden();
    await testPage.getByTestId("remote-repo-chip-trigger").click();
    await testPage.getByTestId("remote-repo-input").fill("mixed");
    await choosePickerOrder(testPage, false, "Alphabetical");
    await expect(testPage.getByTestId("remote-repo-option").first()).toBeVisible();
    await testPage.keyboard.press("Escape");
    await waitForFiniteAnimations(dialog);
    await prCapture.screenshot("desktop-mixed-repository-task", {
      caption: "A desktop task draft can show local and remote repositories in one ordered list.",
    });

    await dialog.getByTestId("task-title-input").fill("Mixed repository task");
    await dialog.getByTestId("task-description-input").fill("Create a task from mixed sources");
    const submit = dialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 15_000 });
    const responsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await submit.click();
    const response = await responsePromise;
    expect(response.ok()).toBe(true);
    const created = (await response.json()) as { id: string };
    await expect(dialog).not.toBeVisible({ timeout: 10_000 });

    const rows = [...(await getTaskRepositories(apiClient, created.id))].sort(
      (first, second) => first.position - second.position,
    );
    expect(rows).toHaveLength(3);
    expect(rows[0].repository_id).toBe(seedData.repositoryId);
    expect(rows[2].repository_id).toBe(secondLocal.id);
    expect(rows[2].base_branch).toBe("main");
    const remote = await getRepository(apiClient, rows[1].repository_id);
    expect(rows[1].repository_id).toBe(managedClone.id);
    expect(remote).toMatchObject({
      provider: "github",
      provider_owner: "mock-user",
      provider_name: "mixed-alpha",
    });

    const listedRepositories = (await apiClient.listRepositories(seedData.workspaceId))
      .repositories;
    expect(
      listedRepositories.find((repository) => repository.id === managedClone.id),
    ).toMatchObject({
      local_path: managedClone.localPath,
      managed_clone: true,
    });
    expect(
      listedRepositories.find((repository) => repository.id === taskWorktree.id),
    ).toMatchObject({
      local_path: taskWorktree.localPath,
      task_worktree: true,
    });

    await expect
      .poll(
        async () =>
          (await getWorkspaceRepositoryRecentUse(apiClient, seedData.workspaceId))?.repository_ids,
      )
      .toContain(managedClone.id);
    const recentBeforeCancelledDraft = await getWorkspaceRepositoryRecentUse(
      apiClient,
      seedData.workspaceId,
    );

    await testPage.reload();
    await expect(kanban.createTaskButton.first()).toBeVisible();
    await kanban.createTaskButton.first().click();
    const reopenedDialog = testPage.getByTestId("create-task-dialog");
    await expect(reopenedDialog).toBeVisible();
    await openTaskRepositoryPicker(testPage);
    const results = testPage.getByTestId("task-repository-picker-results");
    const resultButtons = results.locator("button");
    const initialChoices = await resultButtons.evaluateAll((buttons) =>
      buttons.map((button) => ({
        testId: button.getAttribute("data-testid"),
        text: button.textContent ?? "",
      })),
    );
    const recentRemoteIndex = initialChoices.findIndex(
      (choice) =>
        choice.testId === "task-repository-remote-option" &&
        choice.text.includes("mock-user/mixed-alpha"),
    );
    const unusedLocalIndex = initialChoices.findIndex(
      (choice) =>
        choice.testId === "task-repository-local-option" && choice.text.includes("Path Only Local"),
    );
    expect(recentRemoteIndex).toBeGreaterThanOrEqual(0);
    expect(unusedLocalIndex).toBeGreaterThan(recentRemoteIndex);
    await expect(
      results
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "mock-user/mixed-alpha" }),
    ).toHaveCount(0);
    const managedFlags = listedRepositories.find((repository) => repository.id === managedClone.id);
    expect(
      initialChoices.some((choice) => choice.text.includes(managedFlags?.local_path ?? "")),
    ).toBe(false);
    await waitForFiniteAnimations(testPage.getByTestId("workspace-source-menu"));
    await prCapture.screenshot("desktop-repository-picker-ranked-after-reload", {
      caption: "Recent remote and local repository choices after reloading the workspace.",
    });

    const searchInput = testPage.getByTestId("task-repository-picker-input");
    await searchInput.fill("kandev");
    const searchChoices = await resultButtons.allTextContents();
    const exactNameIndex = searchChoices.findIndex((text) => text.includes("mock-user/kandev"));
    const prefixNameIndex = searchChoices.findIndex((text) =>
      text.includes("mock-user/kandev-plugin-voice"),
    );
    const pathOnlyIndex = searchChoices.findIndex((text) => text.includes("Path Only Local"));
    expect(exactNameIndex).toBe(0);
    expect(prefixNameIndex).toBeGreaterThan(exactNameIndex);
    expect(pathOnlyIndex).toBeGreaterThan(prefixNameIndex);
    const searchText = (await results.innerText()).toLowerCase();
    expect(searchText).not.toContain(managedClone.localPath.toLowerCase());
    expect(searchText).not.toContain(taskWorktree.localPath.toLowerCase());
    await prCapture.screenshot("desktop-repository-picker-kandev-search", {
      caption: "Repository name matches precede path-only results in the picker search.",
    });

    await testPage.getByTestId("task-repository-source-filter").selectOption("local");
    await expect(
      results.getByTestId("task-repository-local-option").filter({ hasText: "Path Only Local" }),
    ).toBeVisible();
    await expect(results.getByTestId("task-repository-remote-option")).toHaveCount(0);
    await searchInput.fill("");
    await testPage.getByTestId("task-repository-source-filter").selectOption("github");
    await expect(results.getByTestId("task-repository-remote-option").first()).toContainText(
      "mock-user/mixed-alpha",
    );
    expect(await resultButtons.first().getAttribute("data-testid")).toBe(
      "task-repository-remote-option",
    );

    const pathOnlyChoice = results
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "Path Only Local" });
    await testPage.getByTestId("task-repository-source-filter").selectOption("local");
    await pathOnlyChoice.click();
    await reopenedDialog.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(reopenedDialog).not.toBeVisible();
    await expect
      .poll(async () => getWorkspaceRepositoryRecentUse(apiClient, seedData.workspaceId))
      .toEqual(recentBeforeCancelledDraft);
    expect(
      (await getWorkspaceRepositoryRecentUse(apiClient, seedData.workspaceId))?.repository_ids,
    ).not.toContain(pathOnlyLocal.id);
  });

  // @covers AC-TASKS-MIXED-REPOSITORIES-004.2, AC-TASKS-MIXED-REPOSITORIES-004.4, AC-TASKS-MIXED-REPOSITORIES-004.10
  test("removing the last row leaves an explicit empty draft", async ({ testPage, prCapture }) => {
    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const prompt = dialog.getByTestId("task-description-input");
    await prompt.fill("Retain on resize");
    await expect(dialog.getByTestId("repo-chip").first()).toBeVisible();
    await prCapture.screenshot("picker-desktop");
    await testPage.setViewportSize({ width: 767, height: 850 });
    const manager = dialog.getByTestId("mobile-repository-manager");
    await expect(manager).toBeVisible();
    await expectPhoneAction(manager);
    await prCapture.screenshot("picker-fine");
    await manager.click();
    const sheet = testPage.getByTestId("mobile-repository-sheet-content");
    await sheet.getByTestId("repo-chip-trigger").click();
    const repo = testPage.getByRole("option").filter({ hasText: "E2E Repo" }).first();
    await expect(repo).toBeVisible();
    await prCapture.screenshot("picker-fine-repository");
    await repo.click();
    await sheet.getByTestId("branch-chip-trigger").click();
    const branch = testPage.getByRole("option").filter({ hasText: "main" }).first();
    await expect(branch).toBeVisible();
    await prCapture.screenshot("picker-fine-branch");
    await branch.click();
    await testPage.getByTestId("mobile-repository-done").click();
    await expect(manager).toContainText("main");
    await testPage.setViewportSize({ width: 768, height: 850 });
    await expect(dialog.getByTestId("add-repository")).toHaveText("Add");
    await expect(prompt).toContainText("Retain on resize");
    const remoteRemove = dialog.getByTestId("remote-chip-remove");
    while ((await remoteRemove.count()) > 0) {
      await remoteRemove.first().click();
    }
    const localRemove = dialog.getByTestId("remove-repo-chip");
    while ((await localRemove.count()) > 0) {
      await localRemove.first().click();
    }

    await expect(dialog.getByTestId("repo-chip")).toHaveCount(0);
    await expect(dialog.getByTestId("remote-repo-chip")).toHaveCount(0);
    const outsideDismissalDraft = "Keep this draft while closing the source picker";
    await prompt.fill(outsideDismissalDraft);
    const add = dialog.getByTestId("add-repository");
    await expect(add).toBeVisible();
    await expect(add).toContainText("Add Repository/Folder");
    await expectControlHeight(add, 28);
    await prCapture.screenshot("new-task-source-label-desktop", {
      caption: "New Task keeps the labeled Add Repository/Folder source action inline",
    });
    await add.click();
    const sourceOptions = testPage.getByTestId("workspace-source-menu-options");
    await expect(sourceOptions).toBeVisible();
    const sourceMenu = testPage.getByTestId("workspace-source-menu");
    // The source menu opens with a scale animation; a measurement taken on
    // the first frame reports a collapsed height. Wait for the open
    // animation to settle before checking control sizes.
    await waitForFiniteAnimations(sourceMenu);
    for (const id of [
      "task-repository-picker-input",
      "task-repository-source-filter",
      "task-repository-picker-refresh",
    ]) {
      await expectControlHeight(testPage.getByTestId(id), 28);
    }
    // Worktree can host a folder directly, including after the last repository
    // is removed and the draft returns to its explicit empty state.
    await sourceOptions.getByTestId("workspace-source-menu-folder").click();
    await expectControlHeight(testPage.getByTestId("folder-picker-path-input"), 28);
    await expectControlHeight(testPage.getByTestId("folder-picker-path-go"), 28);
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByTestId("workspace-source-menu")).toBeHidden();
    await expect(add).toBeFocused();

    await add.click();
    await expect(sourceMenu).toBeVisible();
    await expectPromptKeepsFocusAfterOutsideDismissal({
      page: testPage,
      prompt,
      popover: sourceMenu,
      trigger: add,
    });
    await testPage.keyboard.press("Space");
    await testPage.keyboard.type("Z");
    await expect(prompt).toHaveText(`${outsideDismissalDraft} Z`);
    await expect(sourceMenu).toBeHidden();
    await expect(prompt).toBeFocused();
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-001.1, AC-TASKS-CLEAR-REPOSITORIES-001.2, AC-TASKS-CLEAR-REPOSITORIES-002.3
  test("clears a multi-row draft in one action", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    let extraRepository: { id: string } | undefined;
    try {
      extraRepository = await createLocalTarget(
        apiClient,
        backend.tmpDir,
        seedData.workspaceId,
        "Clear All Local Target",
        "clear-all-local-target",
      );

      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);
      const clearAll = dialog.getByTestId("clear-all-repositories");
      await expect(clearAll).toBeHidden();

      await openTaskRepositoryPicker(testPage, { provider: "local" });
      await testPage
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "Clear All Local Target" })
        .click();
      await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
      await expect(clearAll).toBeVisible();
      await waitForFiniteAnimations(dialog);
      await prCapture.screenshot("desktop-clear-all-repositories", {
        caption: "The clear-all control appears next to the Add control with two rows.",
      });

      await clearAll.click();

      await expect(dialog.getByTestId("repo-chip")).toHaveCount(0);
      await expect(dialog.getByTestId("remote-repo-chip")).toHaveCount(0);
      await expect(clearAll).toBeHidden();
      const add = dialog.getByTestId("add-repository");
      await expect(add).toBeVisible();
      await expect(add).toContainText("Add Repository/Folder");
      await expect(add).toBeFocused();
      await expect(dialog).toContainText("An empty scratch workspace will be created.");
      await prCapture.screenshot("desktop-clear-all-cleared", {
        caption: "After Clear all the draft is an empty scratch workspace and Add keeps focus.",
      });
    } finally {
      if (extraRepository) await apiClient.deleteRepository(extraRepository.id);
    }
  });
});

// @covers AC-TASKS-REPO-ORDER-001.1, AC-TASKS-REPO-ORDER-001.2, AC-TASKS-REPO-ORDER-002.2, AC-TASKS-REPO-ORDER-002.3
// @covers AC-TASKS-REPO-ORDER-002.1, AC-TASKS-REPO-ORDER-002.4, AC-TASKS-REPO-ORDER-002.5
test("orders local and remote task repositories across search, filters and refresh", async ({
  testPage,
  orderApi: apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(90000);
  await apiClient.mockGitHubReset();
  const local = await createLocalTarget(
    apiClient,
    backend.tmpDir,
    seedData.workspaceId,
    "Core Rank",
    "core-rank",
  );
  await createLocalTarget(
    apiClient,
    backend.tmpDir,
    seedData.workspaceId,
    "Admin Rank",
    "admin-rank",
  );
  await checkRepositoryOrder(testPage, apiClient, seedData, local.id, false);
  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog.getByTestId("repo-chip").filter({ hasText: "Core Rank" })).toBeVisible();
  await dialog.getByTestId("task-title-input").fill("Keep the focused repository");
  await dialog.getByTestId("task-description-input").fill("Check the saved repository");
  const created = testPage.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
  );
  await dialog.getByTestId("submit-start-agent").click();
  const { id } = await (await created).json();
  const saved = await getTaskRepositories(apiClient, id);
  expect(saved.map((row) => row.repository_id)).toEqual([seedData.repositoryId, local.id]);
});
