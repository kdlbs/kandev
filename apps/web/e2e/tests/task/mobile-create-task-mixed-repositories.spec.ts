import { test, checkRepositoryOrder, choosePickerOrder } from "../../helpers/repository-order";
import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { makeGitEnv } from "../../helpers/git-helper";
import { openTaskRepositoryPicker } from "../../helpers/task-repository-picker";
import {
  getWorkspaceRepositoryRecentUse,
  registerManagedProviderRepository,
  registerTaskWorktreeRepository,
} from "../../helpers/repository-picker-recency";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

useRegularMode();

type TaskRepositoryRow = {
  repository_id: string;
  base_branch?: string;
  position: number;
};

type RepositoryRecord = {
  provider?: string;
  provider_owner?: string;
  provider_name?: string;
};

async function seedRemoteRepository(apiClient: ApiClient): Promise<void> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubAddRepos("mock-user", [
    {
      full_name: "mock-user/mobile-mixed-alpha",
      owner: "mock-user",
      name: "mobile-mixed-alpha",
      private: false,
    },
    { full_name: "mock-user/kandev", owner: "mock-user", name: "kandev", private: false },
    {
      full_name: "mock-user/kandev-plugin-voice",
      owner: "mock-user",
      name: "kandev-plugin-voice",
      private: false,
    },
  ]);
  await apiClient.mockGitHubAddBranches("mock-user", "mobile-mixed-alpha", [
    { name: "main" },
    { name: "develop" },
  ]);
}

async function createLocalTarget(
  apiClient: ApiClient,
  backendTmpDir: string,
  workspaceId: string,
  name = "Mobile Mixed Local Target",
  directory = "mobile-mixed-local-target",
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

test.describe("Create task mixed repository selection on mobile", () => {
  test.describe.configure({ retries: 1 });

  // @covers AC-TASKS-REPO-PICKER-RANKING-001.1, AC-TASKS-REPO-PICKER-RANKING-001.5, AC-TASKS-REPO-PICKER-RANKING-002.1, AC-TASKS-REPO-PICKER-RANKING-002.3, AC-TASKS-REPO-PICKER-RANKING-002.4, AC-TASKS-REPO-PICKER-RANKING-004.3
  test("uses one repository sheet and submits ordered mixed rows", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    await seedRemoteRepository(apiClient);
    const secondLocal = await createLocalTarget(apiClient, backend.tmpDir, seedData.workspaceId);
    await createLocalTarget(
      apiClient,
      backend.tmpDir,
      seedData.workspaceId,
      "Mobile Path Only Local",
      path.join("kandev", "mobile-path-only-local"),
    );
    for (let index = 0; index < 8; index += 1) {
      await createLocalTarget(
        apiClient,
        backend.tmpDir,
        seedData.workspaceId,
        `Mobile Overflow ${index + 1}`,
        `mobile-overflow-${index + 1}`,
      );
    }
    const managedClone = await registerManagedProviderRepository(apiClient, backend.tmpDir, {
      workspaceId: seedData.workspaceId,
      provider: "github",
      providerHost: "github.com",
      owner: "mock-user",
      name: "mobile-mixed-alpha",
    });
    const taskWorktree = await registerTaskWorktreeRepository(
      apiClient,
      backend.tmpDir,
      seedData.workspaceId,
    );

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();

    await openTaskRepositoryPicker(testPage, { mobile: true });
    const remoteOption = testPage
      .getByTestId("task-repository-remote-option")
      .filter({ hasText: "mock-user/mobile-mixed-alpha" });
    await expect(remoteOption).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("task-repository-source-filter")).toHaveValue("");
    await expect(
      testPage
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "Mixed Local Target" }),
    ).toBeVisible();
    await waitForFiniteAnimations(testPage.getByTestId("mobile-repository-sheet-content"));
    await prCapture.screenshot("mobile-repository-picker", {
      caption: "Mobile repository picker with local and remote results in one list.",
    });
    await remoteOption.tap();

    await openTaskRepositoryPicker(testPage, { mobile: true, provider: "local" });
    const localOption = testPage
      .getByTestId("task-repository-local-option")
      .filter({ hasText: "Mobile Mixed Local Target" });
    await expect(localOption).toBeVisible({ timeout: 10_000 });
    await localOption.dispatchEvent("click");

    const repositorySheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(repositorySheet).toBeHidden();
    await expect(dialog.getByTestId("mobile-repository-manager")).toContainText("+2");
    await dialog.getByTestId("mobile-repository-manager").tap();
    await expect(repositorySheet).toHaveCount(1);
    await expect(testPage.getByTestId("repo-chip")).toHaveCount(2);
    await expect(testPage.getByTestId("remote-repo-chip")).toHaveCount(1);
    await expect(testPage.getByTestId("repo-chip").nth(1)).toContainText(
      "Mobile Mixed Local Target",
    );
    await testPage.getByTestId("repo-chip-trigger").first().dispatchEvent("click");
    const option = testPage.getByRole("option").filter({ hasText: "Mixed Local Target" }).first();
    await expect(option).toBeVisible();
    await testPage.locator("[cmdk-input]:visible").last().fill("mixed");
    await choosePickerOrder(testPage, true, "Alphabetical");
    await expect(option).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(option).toBeHidden();
    await testPage.getByTestId("remote-branch-chip-trigger").dispatchEvent("click");
    const branchDrawer = testPage.getByRole("dialog", { name: "Branch", exact: true });
    await expect(branchDrawer).toBeVisible();
    const mainBranchOption = testPage.getByRole("option").filter({ hasText: "main" }).first();
    await expect(mainBranchOption).toBeVisible();
    await mainBranchOption.dispatchEvent("click");
    await expect(branchDrawer).toBeHidden();
    await testPage.getByTestId("remote-repo-chip-trigger").dispatchEvent("click");
    await expect(testPage.getByTestId("remote-repo-input")).toBeVisible();
    await testPage.getByTestId("remote-repo-input").fill("mixed");
    await choosePickerOrder(testPage, true, "Alphabetical");
    await expect(testPage.getByTestId("remote-repo-option").first()).toBeVisible();
    await testPage
      .getByTestId("remote-repo-option")
      .filter({ hasText: "mock-user/mobile-mixed-alpha" })
      .dispatchEvent("click");
    await waitForFiniteAnimations(repositorySheet);
    await prCapture.screenshot("mobile-mixed-repository-task", {
      caption: "A task draft can show local and remote repositories in one ordered mobile list.",
    });
    await testPage.getByTestId("mobile-repository-done").dispatchEvent("click");
    await assertNoDocumentHorizontalOverflow(testPage, "mobile mixed repository selection");

    await dialog.getByTestId("task-title-input").fill("Mobile mixed repository task");
    await dialog
      .getByTestId("task-description-input")
      .fill("Create a task from mixed mobile sources");
    const submit = dialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 15_000 });
    const responsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await submit.tap();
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
      provider_name: "mobile-mixed-alpha",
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

    // Starting the task opened it; return to the List to reopen the dialog.
    await mobile.goto();
    await expect(mobile.mobileFab).toBeVisible();
    await mobile.mobileFab.tap();
    const reopenedDialog = testPage.getByTestId("create-task-dialog");
    await expect(reopenedDialog).toBeVisible();
    await openTaskRepositoryPicker(testPage, { mobile: true });
    const results = testPage.getByTestId("task-repository-picker-results");
    const options = results.locator("button");
    const rankedChoices = await options.evaluateAll((buttons) =>
      buttons.map((button) => ({
        testId: button.getAttribute("data-testid"),
        text: button.textContent ?? "",
      })),
    );
    expect(rankedChoices[0]?.text).toContain("E2E Repo");
    expect(rankedChoices[1]?.testId).toBe("task-repository-remote-option");
    expect(rankedChoices[1]?.text).toContain("mock-user/mobile-mixed-alpha");
    expect(rankedChoices[2]?.text).toContain("Mobile Mixed Local Target");
    await expect(
      results
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "mock-user/mobile-mixed-alpha" }),
    ).toHaveCount(0);

    const scrollMetrics = await results.evaluate((element) => ({
      clientHeight: element.clientHeight,
      scrollHeight: element.scrollHeight,
      overflowY: getComputedStyle(element).overflowY,
    }));
    expect(scrollMetrics.overflowY).toBe("auto");
    expect(scrollMetrics.scrollHeight).toBeGreaterThan(scrollMetrics.clientHeight);
    const rowHeights = await options.evaluateAll((buttons) =>
      buttons.map((button) => button.getBoundingClientRect().height),
    );
    expect(rowHeights.length).toBeGreaterThan(10);
    expect(Math.min(...rowHeights)).toBeGreaterThanOrEqual(44);
    await waitForFiniteAnimations(repositorySheet);
    await prCapture.screenshot("mobile-repository-picker-ranked-after-reload", {
      caption: "The phone bottom sheet interleaves recently used local and remote repositories.",
    });
    await options.last().scrollIntoViewIfNeeded();
    await expect
      .poll(async () => results.evaluate((element) => element.scrollTop))
      .toBeGreaterThan(0);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile ranked repository picker");

    const searchInput = testPage.getByTestId("task-repository-picker-input");
    await searchInput.fill("kandev");
    const searchedRows = await options.allTextContents();
    const remoteRows = await results.getByTestId("task-repository-remote-option").allTextContents();
    expect(remoteRows[0]).toContain("mock-user/kandev");
    expect(remoteRows[0]).not.toContain("kandev-plugin-voice");
    expect(remoteRows[1]).toContain("mock-user/kandev-plugin-voice");
    const pathOnlyIndex = searchedRows.findIndex((text) => text.includes("Mobile Path Only Local"));
    expect(pathOnlyIndex).toBeGreaterThan(1);
    const searchText = (await results.innerText()).toLowerCase();
    expect(searchText).not.toContain(managedClone.localPath.toLowerCase());
    expect(searchText).not.toContain(taskWorktree.localPath.toLowerCase());
    await assertNoDocumentHorizontalOverflow(testPage, "mobile kandev repository search");
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-001.1, AC-TASKS-CLEAR-REPOSITORIES-001.2, AC-TASKS-CLEAR-REPOSITORIES-002.2
  test("clears a multi-row draft from the management sheet", async ({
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
        "Mobile Clear All Target",
        "mobile-clear-all-local-target",
      );

      const mobile = new MobileKanbanPage(testPage);
      await mobile.goto();
      await mobile.mobileFab.tap();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      const manager = dialog.getByTestId("mobile-repository-manager");

      await openTaskRepositoryPicker(testPage, { mobile: true, provider: "local" });
      const localOption = testPage
        .getByTestId("task-repository-local-option")
        .filter({ hasText: "Mobile Clear All Target" });
      await expect(localOption).toBeVisible({ timeout: 10_000 });
      await localOption.dispatchEvent("click");
      await expect(testPage.getByTestId("mobile-repository-sheet-content")).toBeHidden();

      await manager.tap();
      const sheet = testPage.getByTestId("mobile-repository-sheet-content");
      await expect(sheet).toBeVisible();
      const clearRow = testPage.getByTestId("mobile-repository-clear-all");
      await expect(clearRow).toBeVisible();
      const clearBox = await clearRow.boundingBox();
      expect(clearBox?.height ?? 0).toBeGreaterThanOrEqual(44);
      await prCapture.screenshot("mobile-clear-all-row", {
        caption: "The management sheet shows the 44px Clear all row with two unlocked rows.",
      });

      await clearRow.tap();

      await expect(sheet).toBeVisible();
      await expect(testPage.getByTestId("repo-chip")).toHaveCount(0);
      await expect(testPage.getByTestId("remote-repo-chip")).toHaveCount(0);
      await expect(clearRow).toBeHidden();
      await expect(manager).toContainText("Add repository or folder");
      await assertNoDocumentHorizontalOverflow(testPage, "mobile clear all repository sheet");
      await prCapture.screenshot("mobile-clear-all-repositories", {
        caption: "Tapping Clear all empties the management sheet and keeps it open.",
      });

      await testPage.getByTestId("mobile-repository-done").tap();
      await dialog.getByTestId("task-title-input").fill("Mobile clear all task");
      await dialog
        .getByTestId("task-description-input")
        .fill("Create a scratch task after clearing every row");
      const submit = dialog.getByTestId("submit-start-agent");
      await expect(submit).toBeEnabled({ timeout: 15_000 });
      const responsePromise = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
      );
      await submit.tap();
      const response = await responsePromise;
      expect(response.ok()).toBe(true);
      const created = (await response.json()) as { id: string };
      await expect(dialog).not.toBeVisible({ timeout: 10_000 });
      expect(await getTaskRepositories(apiClient, created.id)).toHaveLength(0);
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
  await checkRepositoryOrder(testPage, apiClient, seedData, local.id, true);
});
