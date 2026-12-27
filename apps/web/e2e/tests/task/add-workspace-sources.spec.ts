import { test, expectAttachmentUsage, choosePickerOrder } from "../../helpers/repository-order";
import { expect } from "../../fixtures/test-base";
import { expectControlHeight } from "../../helpers/control-sizing";
import type { Locator, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { makeGitEnv } from "../../helpers/git-helper";
import { waitForSessionDone, waitForSessionGitHydration } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { mockFolderAvailability } from "../../helpers/open-task-folder";
import {
  assertRepositoryPickerSurfaceUnclipped,
  addWorkspaceSourceLocalRepository,
  openWorkspaceSourceRepositoryPicker,
} from "../../helpers/workspace-source-picker";
import { getWorkspaceRepositoryRecentUse } from "../../helpers/repository-picker-recency";

const WORKSPACE_SOURCES_PATH = /^\/api\/v1\/tasks\/[^/]+\/workspace-sources$/;

async function chooseDirectory(
  page: Page,
  trigger: Locator,
  pickerRoot: string,
  directory: string,
) {
  const relativeDirectory = path.relative(pickerRoot, directory);
  if (relativeDirectory === ".." || relativeDirectory.startsWith(`..${path.sep}`)) {
    throw new Error(`Directory ${directory} is outside picker root ${pickerRoot}`);
  }
  await trigger.click();
  const picker = page.locator('[data-testid="folder-picker-popover"][data-state="open"]');
  await expect(picker).toBeVisible();
  for (const segment of relativeDirectory.split(path.sep).filter(Boolean)) {
    await picker.getByRole("button", { name: segment, exact: true }).click();
  }
  await picker.getByTestId("folder-picker-choose").click();
}

function createSourceDirectories(root: string) {
  const gitEnv = makeGitEnv(root);
  const repositoryPath = path.join(root, "sources", "second-local-repository");
  const originPath = path.join(root, "sources", "second-local-repository-origin.git");
  const folderPath = path.join(root, "sources", "plain-local-folder");
  fs.mkdirSync(repositoryPath, { recursive: true });
  fs.mkdirSync(folderPath, { recursive: true });
  fs.writeFileSync(path.join(repositoryPath, "second-source.txt"), "repository source\n");
  fs.writeFileSync(path.join(folderPath, "folder-source.txt"), "folder source\n");
  execFileSync("git", ["init", "-b", "main"], { cwd: repositoryPath, env: gitEnv });
  execFileSync("git", ["add", "."], { cwd: repositoryPath, env: gitEnv });
  execFileSync("git", ["commit", "-m", "initial source"], { cwd: repositoryPath, env: gitEnv });
  // Workspace-source materialization refreshes required branches before it
  // creates the attached worktree. Give this local fixture a real offline
  // origin so that refresh succeeds deterministically.
  execFileSync("git", ["init", "--bare", "-b", "main", originPath], { env: gitEnv });
  execFileSync("git", ["remote", "add", "origin", originPath], {
    cwd: repositoryPath,
    env: gitEnv,
  });
  execFileSync("git", ["push", "--set-upstream", "origin", "main"], {
    cwd: repositoryPath,
    env: gitEnv,
  });
  return { repositoryPath, folderPath };
}

function activeFileEditor(page: Page) {
  return page.locator(".monaco-editor:visible").first();
}

function activeFileTab(page: Page, filename: string) {
  return page.locator(".dv-tab.dv-active-tab", { hasText: filename }).first();
}

async function submitWorkspaceSources(page: Page, submit: Locator) {
  await page.getByRole("radio", { name: /Inside the current/ }).click();
  await expect(submit).toBeEnabled();
  const responsePromise = waitForHttp(page, "POST", WORKSPACE_SOURCES_PATH, { timeout: 60_000 });

  await submit.click();
  const response = await responsePromise;
  const responseBody = response.ok() ? "" : await response.text();
  expect(
    response.ok(),
    `workspace source request returned ${response.status()}: ${responseBody}`,
  ).toBe(true);
  await response.finished();
}

async function waitForWorkspaceReady(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        return sessions.find((session) => session.id === sessionId)?.workspace_path ?? "";
      },
      {
        timeout: 60_000,
        message: "task workspace should be ready before opening the session",
      },
    )
    .toMatch(/\S/);
}

async function waitForCompletedSessionTurns(
  apiClient: ApiClient,
  sessionId: string,
  message: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const { turns } = await apiClient.listSessionTurns(sessionId);
        return turns.length > 0 && turns.every((turn) => Boolean(turn.completed_at));
      },
      { timeout: 60_000, message },
    )
    .toBe(true);
}

test.describe("Attach local workspace sources", () => {
  test.beforeEach(async ({ testPage }) => {
    await mockFolderAvailability(testPage, true);
    await testPage.route("**/api/v1/task-sessions/*/open-folder", (route) =>
      route.fulfill({ json: { success: true } }),
    );
  });

  test("adds a local repository and folder successively, scopes Changes to Git, and persists", async ({
    testPage,
    orderApi: apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { repositoryPath, folderPath } = createSourceDirectories(backend.tmpDir);
    const secondLocalRepository = await apiClient.createRepository(
      seedData.workspaceId,
      repositoryPath,
      "main",
      {
        name: "second-local-repository",
      },
    );
    await apiClient.saveUserSettings({ repository_picker_sort: "frequent" });
    for (const title of ["Older task", "Another older task"]) {
      await apiClient.createTask(seedData.workspaceId, title, {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [secondLocalRepository.id],
      });
    }
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Attach mixed local sources",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.worktreeExecutorProfileId,
      },
    );

    if (!task.session_id) throw new Error("task creation did not return a session id");
    await waitForWorkspaceReady(apiClient, task.id, task.session_id);

    // The "Add folder" control is gated on the task's primary executor
    // binding. Poll the backend directly for it rather than relying on the
    // later "Add folder" click landing after it incidentally.
    // `primary_executor_type` is `omitempty`, so an unbound task omits the key
    // entirely: assert truthiness, never `not.toBeNull()`, which `undefined`
    // satisfies on the first poll.
    await expect
      .poll(async () => (await apiClient.getTask(task.id)).primary_executor_type, {
        timeout: 30_000,
      })
      .toBeTruthy();

    const wsWatcher = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 60_000 });
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "the task's initial prompt should finish before changing its workspace",
      60_000,
    );
    await waitForCompletedSessionTurns(
      apiClient,
      task.session_id,
      "the initial task turn should be persisted and complete before changing its workspace",
    );
    await session.clickTab("Files");

    const workspaceActions = testPage.getByTestId("files-workspace-actions");
    const createMenu = testPage.getByTestId("files-create-menu");
    await expect(workspaceActions).toBeEnabled();
    await expect(workspaceActions).toHaveAccessibleName("Workspace actions");
    const workspaceActionsBox = await workspaceActions.boundingBox();
    expect(workspaceActionsBox).not.toBeNull();
    expect(workspaceActionsBox!.width).toBeLessThanOrEqual(44);
    await workspaceActions.click();
    const openFolder = testPage.getByRole("menuitem", { name: "Open workspace folder" });
    await expect(openFolder).toBeEnabled();
    await Promise.all([
      testPage.waitForRequest(
        (request) =>
          request.method() === "POST" &&
          request.url().endsWith(`/api/v1/task-sessions/${task.session_id}/open-folder`),
      ),
      openFolder.click(),
    ]);
    await expect(openFolder).not.toBeVisible();
    await createMenu.click();
    await testPage.getByRole("menuitem", { name: "Add repositories or folders" }).click();
    const dialog = testPage.getByTestId("add-workspace-sources-dialog");
    await expect(dialog).toBeVisible();
    const [dialogBox, viewport] = await Promise.all([
      dialog.boundingBox(),
      testPage.evaluate(() => ({ width: innerWidth, height: innerHeight })),
    ]);
    expect(dialogBox).not.toBeNull();
    expect(dialogBox!.width).toBeGreaterThanOrEqual(Math.min(900, viewport.width - 32));
    expect(dialogBox!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.y + dialogBox!.height).toBeLessThanOrEqual(viewport.height);
    await expect(dialog.getByTestId("add-workspace-sources-dialog-scroll")).toHaveCSS(
      "overflow-y",
      "auto",
    );
    await expect(dialog.getByTestId("workspace-change-consequences")).toHaveCount(0);
    await expect(dialog.getByTestId("workspace-source-continuity")).toBeVisible();
    await expect(dialog.getByTestId("source-mode-local")).toHaveCount(0);
    const submit = dialog.getByTestId("add-workspace-sources-submit");
    const cancel = dialog.getByRole("button", { name: "Cancel", exact: true });
    // @covers AC-UI-CONTROL-SIZING-001.1, AC-UI-CONTROL-SIZING-001.3, AC-UI-CONTROL-SIZING-001.6
    await expectControlHeight(cancel, 28);
    await expectControlHeight(submit, 28);
    await expect(submit).toBeDisabled();
    const repositoryPicker = await openWorkspaceSourceRepositoryPicker(testPage, dialog);
    await expect(repositoryPicker.getByTestId("task-repository-source-filter")).toHaveValue("");
    await expect(repositoryPicker.getByTestId("task-repository-picker-results")).toBeVisible();
    await expect(testPage.getByTestId("task-repository-local-option").first()).toContainText(
      "local-repository",
    );
    await expect(testPage.getByTestId("task-repository-local-option").first()).toBeInViewport({
      ratio: 0.95,
      timeout: 3000,
    });
    await choosePickerOrder(testPage, false, "Alphabetical", "Most used");
    await choosePickerOrder(testPage, false, "Most used", "Most used");
    await expect(testPage.getByRole("menuitem")).toHaveCount(0);
    await testPage.keyboard.press("Escape");
    await addWorkspaceSourceLocalRepository(testPage, dialog, "second-local-repository");
    const repositoryRow = dialog.getByTestId("workspace-source-row");
    await expect(repositoryRow).toHaveCount(1);
    await expect(repositoryRow.getByRole("alert")).toHaveCount(0);
    await expect(repositoryRow.getByRole("textbox", { name: "Checkout branch" })).toHaveCount(0);
    await expect(repositoryRow.getByTestId("branch-chip-trigger")).toContainText("main");
    await repositoryRow.getByTestId("repo-chip-trigger").click();
    await expect(testPage.getByTestId("repo-refresh-button")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await submitWorkspaceSources(testPage, submit);
    await expectAttachmentUsage(apiClient, seedData.workspaceId, secondLocalRepository.id);
    await expect(dialog).not.toBeVisible();
    const secondRepositoryNode = session.files.locator(
      '[data-testid="file-tree-node"][data-path="second-local-repository-main"]',
    );
    await expect(secondRepositoryNode).toBeVisible({ timeout: 30_000 });
    await expect(secondRepositoryNode).toContainText("second-local-repository");
    // @covers AC-TASKS-REPO-PICKER-RANKING-001.5, AC-TASKS-REPO-PICKER-RANKING-003.1
    await expect
      .poll(
        async () =>
          (await getWorkspaceRepositoryRecentUse(apiClient, seedData.workspaceId))
            ?.repository_ids[0],
      )
      .toBe(secondLocalRepository.id);
    if (!task.session_id) throw new Error("task creation did not return a session id");
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "the session should be idle after the first workspace rebind",
      60_000,
    );
    await waitForCompletedSessionTurns(
      apiClient,
      task.session_id,
      "all persisted turns should be complete before attaching another workspace source",
    );

    await createMenu.click();
    await testPage.getByRole("menuitem", { name: "Add repositories or folders" }).click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("add-workspace-sources-dialog-scroll")).toHaveCSS(
      "overflow-y",
      "auto",
    );
    const rankedPicker = await openWorkspaceSourceRepositoryPicker(testPage, dialog);
    const rankedRows = rankedPicker.getByTestId("task-repository-picker-results").locator("button");
    // @covers AC-TASKS-REPO-PICKER-RANKING-001.5, AC-TASKS-REPO-PICKER-RANKING-003.1
    await expect(rankedRows.first()).toContainText("second-local-repository");
    await prCapture.screenshot("workspace-source-repository-picker-recent", {
      caption: "The repository just attached to the task is first in the next source picker.",
    });
    const repositoryRows = rankedPicker.getByTestId("task-repository-local-option");
    for (const id of [secondLocalRepository.id, seedData.repositoryId]) {
      await expect(
        repositoryRows.and(testPage.locator(`[data-repository-id="${id}"]`)),
      ).toHaveCount(1);
    }
    await expect(rankedPicker.getByTestId("create-local-repository-button").last()).toBeVisible();
    await assertRepositoryPickerSurfaceUnclipped(
      testPage,
      testPage.getByTestId("task-repository-picker-popover"),
    );
    await testPage.keyboard.press("Escape");
    for (const name of ["Add repository", "Add folder", "Cancel", "Add to workspace"]) {
      await expect
        .poll(
          async () =>
            (await dialog.getByRole("button", { name, exact: true }).boundingBox())?.height,
        )
        .toBeCloseTo(28, 0);
    }
    await dialog.getByRole("button", { name: "Add folder" }).click();
    await expect(dialog.getByText(/Folders are live links/)).toBeVisible();
    const folderRow = dialog.getByTestId("workspace-source-row");
    await chooseDirectory(
      testPage,
      folderRow.getByTestId("folder-picker-trigger"),
      backend.tmpDir,
      folderPath,
    );
    await expect(testPage.getByTestId("folder-picker-popover")).toHaveCount(0);
    await prCapture.screenshot("workspace-actions-mixed-sources", {
      caption: "Desktop Add to workspace dialog with a local folder configured",
    });
    await submitWorkspaceSources(testPage, submit);
    await expect(dialog).not.toBeVisible();

    await expect(
      session.files.getByTestId("file-tree-node").filter({ hasText: "plain-local-folder" }),
    ).toBeVisible({ timeout: 30_000 });

    const sessionData = (await apiClient.listTaskSessions(task.id)) as {
      sessions: Array<{ worktrees?: Array<{ worktree_path?: string }> }>;
    };
    const repoPaths = (sessionData.sessions[0]?.worktrees ?? []).flatMap((worktree) =>
      worktree.worktree_path ? [worktree.worktree_path] : [],
    );
    expect(repoPaths).toHaveLength(2);
    const filePaths = repoPaths.map((_, index) => `changes/repository-${index}.txt`);
    await session.clickTab("Files");
    const pendingDir = path.join(backend.tmpDir, "pending-changes");
    fs.mkdirSync(pendingDir, { recursive: true });
    const pendingFiles = filePaths.map((_, index) => {
      const pendingFile = path.join(pendingDir, `repository-${index}.txt`);
      fs.writeFileSync(pendingFile, `repository ${index}\n`);
      return pendingFile;
    });
    for (const [index, repoPath] of repoPaths.entries()) {
      const destination = path.join(repoPath, filePaths[index]!);
      fs.mkdirSync(path.dirname(destination), { recursive: true });
      fs.renameSync(pendingFiles[index]!, destination);
    }

    const refreshResponse = wsWatcher.waitForResponse("session.git.refresh", {
      where: (payload) => {
        const snapshots = (payload as { snapshots?: unknown[] }).snapshots;
        return Array.isArray(snapshots) && snapshots.length === 2;
      },
    });
    await session.clickTab("Changes");
    const refresh = await refreshResponse;
    expect(refresh.payload.mode).toBe("fresh");
    expect(refresh.payload.task_environment_id).toBeTruthy();
    expect(Array.isArray(refresh.payload.snapshots)).toBe(true);
    expect(refresh.payload.snapshots).toHaveLength(2);
    const changes = session.changes;
    await expect(changes.getByTestId("changes-repo-group")).toHaveCount(2, { timeout: 30_000 });
    await expect(
      changes.getByTestId("changes-repo-header").filter({ hasText: "second-local-repository" }),
    ).toBeVisible();
    await expect(changes.getByText("plain-local-folder", { exact: true })).not.toBeVisible();

    await testPage.reload();
    await session.waitForLoad();
    const refreshedSessions = await apiClient.listTaskSessions(task.id);
    const refreshedPrimarySession = refreshedSessions.sessions.find(
      ({ id }) => id === task.session_id,
    );
    expect(refreshedPrimarySession).toMatchObject({
      workspace_path: repoPaths[0],
      worktree_path: repoPaths[0],
    });
    await session.clickTab("Files");
    await expect(secondRepositoryNode).toBeVisible({ timeout: 30_000 });
    await expect(secondRepositoryNode).toContainText("second-local-repository");
    await expect(
      session.files.getByTestId("file-tree-node").filter({ hasText: "plain-local-folder" }),
    ).toBeVisible({ timeout: 30_000 });

    // Chat links in a multi-repository workspace are absolute on the host but
    // must resolve against the established root and the active checkout inventory.
    const taskState = await apiClient.getTask(task.id);
    const activeSessionId = taskState.primary_session_id;
    if (!activeSessionId) throw new Error("task has no primary session after source attachment");
    const linkedRepoPath = repoPaths.find((repoPath) =>
      repoPath.endsWith("second-local-repository-main"),
    );
    if (!linkedRepoPath) throw new Error("attached repository worktree path was not returned");
    const primaryFilePath = path.join(repoPaths[0], "changes/repository-0.txt");
    const linkedFilePath = path.join(linkedRepoPath, "second-source.txt");
    const registeredSourceFilePath = path.join(repositoryPath, "second-source.txt");
    fs.writeFileSync(linkedFilePath, "active worktree source\n");
    await apiClient.seedSessionMessage(activeSessionId, {
      type: "message",
      content: `[registered source](${registeredSourceFilePath}:1) [primary source](${primaryFilePath}) [second source](${linkedFilePath})`,
    });

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.showSessionContext();
    const primaryChatLink = session.activeChat().getByRole("link", { name: "primary source" });
    const registeredChatLink = session
      .activeChat()
      .getByRole("link", { name: "registered source" });
    const siblingChatLink = session.activeChat().getByRole("link", { name: "second source" });
    await expect(registeredChatLink).toBeVisible({ timeout: 15_000 });
    await expect(primaryChatLink).toBeVisible({ timeout: 15_000 });
    await expect(siblingChatLink).toBeVisible({ timeout: 15_000 });
    const taskUrlBeforeSourceLink = testPage.url();
    await registeredChatLink.click();
    const fileEditor = activeFileEditor(testPage);
    await expect(fileEditor).toBeVisible({ timeout: 15_000 });
    await expect(fileEditor.locator(".view-lines")).toContainText("active worktree source");
    await expect(activeFileTab(testPage, "second-source.txt")).toBeVisible({ timeout: 15_000 });
    expect(testPage.url()).toBe(taskUrlBeforeSourceLink);
    await prCapture.screenshot("registered-source-file-opened-desktop", {
      caption: "Desktop file tab showing content from the active task worktree",
    });
    await session.showSessionContext();
    await prCapture.screenshot("registered-source-link-opened-desktop", {
      caption: "Desktop task transcript link with the matching active-worktree file tab open",
    });
    await primaryChatLink.click();
    await expect(fileEditor).toBeVisible({ timeout: 15_000 });
    await expect(fileEditor.locator(".view-lines")).toContainText("repository 0");
    await expect(activeFileTab(testPage, "repository-0.txt")).toBeVisible({ timeout: 15_000 });
    await session.showSessionContext();
    await session.activeChat().getByRole("link", { name: "second source" }).click();
    await expect(fileEditor.locator(".view-lines")).toContainText("active worktree source");
    await expect(activeFileTab(testPage, "second-source.txt")).toBeVisible({ timeout: 15_000 });
  });

  test("explains the disabled action while an active turn is running", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Busy source attachment gate",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.worktreeExecutorProfileId,
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.sendMessage("/slow 8s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await session.clickTab("Files");

    const createMenu = testPage.getByTestId("files-create-menu");
    await expect(createMenu).toBeEnabled();
    await createMenu.click();
    const action = testPage.getByRole("menuitem", {
      name: "Add repositories or folders",
    });
    await expect(action).toBeDisabled();
    await expect(action).toContainText(
      "Wait for the active turn or tool call to finish before adding sources.",
    );
    await testPage.keyboard.press("Escape");
    await testPage.getByTestId("files-workspace-actions").click();
    await expect(testPage.getByRole("menuitem", { name: "Open workspace folder" })).toBeEnabled();
  });
});

for (const workspaceMode of ["folder", "scratch"] as const) {
  test(`Local ${workspaceMode} materializes mixed sources under the established root`, async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { executors } = await apiClient.listExecutors();
    const local = executors.find((executor) => executor.type === "local");
    if (!local) throw new Error("Local executor is required");
    const profile = await apiClient.createExecutorProfile(local.id, `Local QA ${workspaceMode}`);
    const userRoot = path.join(backend.tmpDir, `user-root-${workspaceMode}`);
    fs.mkdirSync(userRoot, { recursive: true });
    const response = await testPage.request.post(`${backend.baseUrl}/api/v1/tasks`, {
      data: {
        workspace_id: seedData.workspaceId,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: profile.id,
        title: `Local ${workspaceMode} source QA`,
        description: "/e2e:simple-message",
        start_agent: true,
        ...(workspaceMode === "folder" ? { workspace_path: userRoot } : {}),
      },
    });
    expect(response.ok()).toBe(true);
    const task = (await response.json()) as { id: string; session_id: string };
    await waitForWorkspaceReady(apiClient, task.id, task.session_id);
    await waitForSessionDone(apiClient, task.id, task.session_id, "Local source fixture settled");
    const before = (await apiClient.listTaskSessions(task.id)).sessions.find(
      ({ id }) => id === task.session_id,
    );
    const root = before?.workspace_path;
    if (!root) throw new Error("Local root is missing");
    if (workspaceMode === "folder") expect(root).toBe(userRoot);
    const hadGitMetadata = fs.existsSync(path.join(root, ".git"));
    fs.writeFileSync(path.join(root, "keep.txt"), "existing file\n");
    const { repositoryPath, folderPath } = createSourceDirectories(
      path.join(backend.tmpDir, workspaceMode),
    );
    await apiClient.createRepository(seedData.workspaceId, repositoryPath, "main", {
      name: "second-local-repository",
    });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    if (hadGitMetadata) await waitForSessionGitHydration(testPage, task.session_id);
    await session.clickTab("Files");
    await testPage.getByTestId("files-create-menu").click();
    await testPage.getByRole("menuitem", { name: "Add repositories or folders" }).click();
    const dialog = testPage.getByTestId("add-workspace-sources-dialog");
    await addWorkspaceSourceLocalRepository(testPage, dialog, "second-local-repository");
    await dialog.getByRole("button", { name: "Add folder", exact: true }).click();
    await chooseDirectory(
      testPage,
      dialog.getByTestId("workspace-source-row").last().getByTestId("folder-picker-trigger"),
      backend.tmpDir,
      folderPath,
    );
    await expect(testPage.getByTestId("folder-picker-popover")).toHaveCount(0);
    await expect(dialog.getByText(/Folders are live links/)).toBeVisible();
    await prCapture.screenshot(`qa-fixed-local-${workspaceMode}-sources`, {
      caption: "Source rows and the live-folder explanation before choosing placement",
    });
    await dialog.getByRole("radio", { name: /Inside the current/ }).click();
    await expect(dialog.getByTestId("add-workspace-sources-submit")).toBeEnabled();
    await prCapture.screenshot(`qa-fixed-local-${workspaceMode}`, {
      caption: `Local ${workspaceMode}: mixed sources, exact destinations, and live-link explanation`,
    });
    await submitWorkspaceSources(testPage, dialog.getByTestId("add-workspace-sources-submit"));
    await expect(dialog).not.toBeVisible();
    expect(fs.readFileSync(path.join(root, "keep.txt"), "utf8")).toBe("existing file\n");
    expect(
      fs.readFileSync(path.join(root, "second-local-repository", "second-source.txt"), "utf8"),
    ).toBe("repository source\n");
    fs.writeFileSync(
      path.join(root, "plain-local-folder", "folder-source.txt"),
      "edited through link\n",
    );
    expect(fs.readFileSync(path.join(folderPath, "folder-source.txt"), "utf8")).toBe(
      "edited through link\n",
    );
    expect(fs.existsSync(path.join(root, ".git"))).toBe(hadGitMetadata);
    await backend.restart();
    await testPage.reload();
    await session.waitForLoad();
    await session.sendMessage("/e2e:simple-message");
    await session.waitForChatIdle({ timeout: 30_000 });
    const after = (await apiClient.listTaskSessions(task.id)).sessions.find(
      ({ id }) => id === task.session_id,
    );
    expect(after?.workspace_path).toBe(root);
    await session.clickTab("Files");
    await expect(
      session.files.getByTestId("file-tree-node").filter({ hasText: "plain-local-folder" }),
    ).toBeVisible({ timeout: 30_000 });
  });
}
