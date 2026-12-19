import { expectAttachmentUsage, choosePickerOrder } from "../../helpers/repository-order";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { mockFolderAvailability } from "../../helpers/open-task-folder";
import { expect, test } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { waitForHttp } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { makeGitEnv } from "../../helpers/git-helper";
import {
  assertRepositoryPickerSurfaceUnclipped,
  openWorkspaceSourceRepositoryPicker,
} from "../../helpers/workspace-source-picker";
import { SessionPage } from "../../pages/session-page";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";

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
  await trigger.tap();
  const picker = page.locator('[data-testid="folder-picker-popover"][data-state="open"]');
  await expect(picker).toBeVisible();
  for (const segment of relativeDirectory.split(path.sep).filter(Boolean)) {
    await picker.getByRole("button", { name: segment, exact: true }).tap();
  }
  await picker.getByTestId("folder-picker-choose").tap();
}

test("mobile Files drawer attaches sources with fixed controls and persisted workspace", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const gitEnv = makeGitEnv(backend.tmpDir);
  const repositoryPath = path.join(backend.tmpDir, "mobile-sources", "mobile-local-repository");
  const originPath = path.join(
    backend.tmpDir,
    "mobile-sources",
    "mobile-local-repository-origin.git",
  );
  const folderPath = path.join(backend.tmpDir, "mobile-sources", "mobile-local-folder");
  fs.mkdirSync(repositoryPath, { recursive: true });
  fs.mkdirSync(folderPath, { recursive: true });
  fs.writeFileSync(path.join(repositoryPath, "mobile-repository.txt"), "repository source\n");
  fs.writeFileSync(path.join(folderPath, "mobile-folder.txt"), "folder source\n");
  execFileSync("git", ["init", "-b", "main"], { cwd: repositoryPath, env: gitEnv });
  execFileSync("git", ["add", "."], { cwd: repositoryPath, env: gitEnv });
  execFileSync("git", ["commit", "-m", "initial source"], { cwd: repositoryPath, env: gitEnv });
  // Source worktrees perform a required refresh. Use a local bare origin so
  // this fixture remains offline while satisfying that production contract.
  execFileSync("git", ["init", "--bare", "-b", "main", originPath], { env: gitEnv });
  execFileSync("git", ["remote", "add", "origin", originPath], {
    cwd: repositoryPath,
    env: gitEnv,
  });
  execFileSync("git", ["push", "--set-upstream", "origin", "main"], {
    cwd: repositoryPath,
    env: gitEnv,
  });
  const extraRepo = await apiClient.createRepository(seedData.workspaceId, repositoryPath, "main", {
    name: "mobile-local-repository",
  });
  await apiClient.saveUserSettings({ repository_picker_sort: "frequent" });
  for (const title of ["Older task", "Another older task"]) {
    await apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [extraRepo.id],
    });
  }

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Mobile attach local sources",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );

  // The "Add folder" control is gated on the task's primary executor binding.
  // Poll the backend directly for it rather than budgeting the later UI
  // assertion for the async session launch that produces it. The budget sits on
  // the backend cause, not on a UI shadow of it, so the "Add folder" assertion
  // below keeps the default timeout. `primary_executor_type` is `omitempty`, so
  // an unbound task omits the key entirely: assert truthiness, never
  // `not.toBeNull()`, which `undefined` satisfies on the first poll.
  await expect
    .poll(async () => (await apiClient.getTask(task.id)).primary_executor_type, {
      timeout: 30_000,
    })
    .toBeTruthy();

  if (!task.session_id) throw new Error("task creation did not return a session id");
  await waitForAgentMessage(apiClient, task.session_id, "This is a simple mock response", 30_000);
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the source attachment workspace and initial turn to settle",
    30_000,
  );

  await mockFolderAvailability(testPage, true);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await switchMobileTaskView(testPage, "Files");
  const entryPoint = testPage.getByTestId("files-create-menu");
  await expect(entryPoint).toBeVisible();
  await expect(entryPoint).toBeEnabled();
  const entryBox = await entryPoint.boundingBox();
  expect(entryBox).not.toBeNull();
  expect(entryBox!.height).toBeGreaterThanOrEqual(44);
  expect(entryBox!.width).toBeGreaterThanOrEqual(44);
  expect(entryBox!.width).toBeLessThanOrEqual(48);
  await entryPoint.tap();
  const addSources = testPage.getByRole("menuitem", {
    name: "Add repositories or folders",
  });
  const actionMenu = addSources.locator("xpath=ancestor::*[@role='menu'][1]");
  await actionMenu.evaluate((element) =>
    Promise.all(
      element
        .getAnimations({ subtree: true })
        .map((animation) => animation.finished.catch(() => undefined)),
    ),
  );
  const [menuBox, addSourcesBox] = await Promise.all([
    actionMenu.boundingBox(),
    addSources.boundingBox(),
  ]);
  const menuViewport = testPage.viewportSize();
  if (!menuBox || !addSourcesBox || !menuViewport) {
    throw new Error("mobile Files create menu has no layout box");
  }
  expect(menuBox.x).toBeGreaterThanOrEqual(8);
  expect(menuBox.x + menuBox.width).toBeLessThanOrEqual(menuViewport.width - 8);
  expect(menuViewport.height - (menuBox.y + menuBox.height)).toBeGreaterThanOrEqual(7);
  expect(addSourcesBox.height).toBeGreaterThanOrEqual(44);
  await testPage.keyboard.press("Escape");
  await expect(addSources).not.toBeVisible();
  const workspaceActions = testPage.getByTestId("files-workspace-actions");
  await workspaceActions.tap();
  const openFolder = testPage.getByRole("menuitem", { name: "Open workspace folder" });
  const workspaceActionsMenu = openFolder.locator("xpath=ancestor::*[@role='menu'][1]");
  await workspaceActionsMenu.evaluate((element) =>
    Promise.all(
      element
        .getAnimations({ subtree: true })
        .map((animation) => animation.finished.catch(() => undefined)),
    ),
  );
  const [overflowBox, openFolderBox] = await Promise.all([
    workspaceActionsMenu.boundingBox(),
    openFolder.boundingBox(),
  ]);
  if (!overflowBox || !openFolderBox) {
    throw new Error("mobile workspace actions menu has no layout box");
  }
  expect(overflowBox.x).toBeGreaterThanOrEqual(8);
  expect(overflowBox.x + overflowBox.width).toBeLessThanOrEqual(menuViewport.width - 8);
  expect(openFolderBox.height).toBeGreaterThanOrEqual(44);
  await testPage.route("**/api/v1/task-sessions/*/open-folder", (route) =>
    route.fulfill({ json: { success: true } }),
  );
  await Promise.all([
    testPage.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        request.url().endsWith(`/api/v1/task-sessions/${task.session_id}/open-folder`),
    ),
    openFolder.tap(),
  ]);
  await expect(openFolder).not.toBeVisible();
  await entryPoint.tap();
  await testPage.getByRole("menuitem", { name: "Add repositories or folders" }).tap();

  const drawer = testPage.getByTestId("add-workspace-sources-drawer");
  await expect(drawer).toBeVisible();
  await waitForFiniteAnimations(drawer);
  await expect(drawer.getByTestId("workspace-change-consequences")).toHaveCount(0);
  await expect(drawer.getByTestId("workspace-source-continuity")).toBeVisible();
  const [drawerBox, viewport] = await Promise.all([
    drawer.boundingBox(),
    testPage.evaluate(() => ({ width: innerWidth, height: innerHeight })),
  ]);
  expect(drawerBox).not.toBeNull();
  expect(drawerBox!.height).toBeGreaterThanOrEqual(viewport.height - 1);
  await expect(testPage.locator("html")).toHaveJSProperty("scrollWidth", viewport.width);
  const scrollOwners = await drawer.locator("*").evaluateAll(
    (elements) =>
      elements.filter((element) => {
        // A transient app toast scrolls inside the modal outlet; it is not content scrolling.
        if (element.getAttribute("data-slot") === "modal-toast-outlet") return false;
        const overflowY = getComputedStyle(element).overflowY;
        return overflowY === "auto" || overflowY === "scroll";
      }).length,
  );
  expect(scrollOwners).toBe(1);

  await expect(drawer.getByTestId("source-mode-local")).toHaveCount(0);
  await expect(drawer.getByTestId("source-mode-remote")).toHaveCount(0);
  const addRepository = drawer.getByRole("button", { name: "Add repository" });
  const addFolder = drawer.getByRole("button", { name: "Add folder" });
  const submit = drawer.getByTestId("add-workspace-sources-submit");
  // The "Add folder" control is gated on activeTask.primaryExecutorType. The
  // poll before navigation already confirmed the backend has resolved it, so
  // the drawer renders it on first paint and this needs no extended budget.
  await expect(addRepository).toBeVisible();
  await expect(addFolder).toBeVisible();
  const [addRepositoryBox, addFolderBox] = await Promise.all([
    addRepository.boundingBox(),
    addFolder.boundingBox(),
  ]);
  expect(addRepositoryBox?.height).toBeGreaterThanOrEqual(44);
  expect(addFolderBox?.height).toBeGreaterThanOrEqual(44);
  await expect(submit).toBeDisabled();
  const picker = await openWorkspaceSourceRepositoryPicker(testPage, drawer, { mobile: true });
  await prCapture.screenshot("mobile-add-workspace-repository-picker-unclipped", {
    caption: "The repository picker fits inside the Add Workspace Sources phone flow.",
  });
  await assertRepositoryPickerSurfaceUnclipped(testPage, picker);
  const sourceFilter = picker.getByTestId("task-repository-source-filter");
  await expect(sourceFilter).toBeVisible();
  await expect(sourceFilter).toHaveValue("");
  await expect(picker.getByTestId("task-repository-source-local")).toHaveCount(1);
  await expect(testPage.getByTestId("task-repository-local-option").first()).toContainText(
    "local-repository",
  );
  await choosePickerOrder(testPage, true, "Alphabetical", "Most used");
  await choosePickerOrder(testPage, true, "Most used", "Most used");
  await apiClient.saveUserSettings({ repository_picker_sort: "recent" });
  const refreshRepositories = picker.getByTestId("task-repository-picker-refresh");
  const createRepository = picker.getByTestId("create-local-repository-button");
  await expect(refreshRepositories).toBeVisible();
  await expect(createRepository).toBeVisible();
  await expect
    .poll(async () => (await refreshRepositories.boundingBox())?.height ?? 0)
    .toBeGreaterThanOrEqual(44);
  await expect
    .poll(async () => (await createRepository.boundingBox())?.height ?? 0)
    .toBeGreaterThanOrEqual(44);
  await expect(testPage.getByRole("menuitem")).toHaveCount(0);
  const localOption = picker.getByTestId("task-repository-local-option").filter({
    hasText: "mobile-local-repository",
  });
  await expect(localOption).toBeVisible();
  expect((await localOption.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await waitForFiniteAnimations(picker);
  await localOption.dispatchEvent("click");
  await expect(picker).toBeHidden();
  const rows = drawer.getByTestId("workspace-source-row");
  const savedRepositoryRow = rows.first();
  await expect(savedRepositoryRow.getByRole("alert")).toHaveCount(0);
  await expect(savedRepositoryRow.getByRole("textbox", { name: "Checkout branch" })).toHaveCount(0);
  await expect(savedRepositoryRow.getByTestId("branch-chip-trigger")).toContainText("main");
  await addFolder.tap();
  await expect(rows).toHaveCount(2);
  await chooseDirectory(
    testPage,
    rows.nth(1).getByTestId("folder-picker-trigger"),
    backend.tmpDir,
    folderPath,
  );
  await expect(rows).toHaveCount(2);
  await expect(testPage.getByTestId("folder-picker-popover")).toHaveCount(0);
  await drawer.getByText(/Folders are live links/).scrollIntoViewIfNeeded();
  await expect(drawer.getByText(/Folders are live links/)).toBeInViewport();
  const removeBox = await rows.nth(1).getByRole("button", { name: "Remove source" }).boundingBox();
  expect(removeBox).not.toBeNull();
  expect(removeBox!.height).toBeGreaterThanOrEqual(44);
  expect(removeBox!.width).toBeGreaterThanOrEqual(44);
  await prCapture.screenshot("workspace-actions-mixed-sources", {
    caption: "Pixel 5 Add to workspace drawer with a local repository and folder configured",
  });

  const footer = drawer.locator("div.border-t").last();
  const [footerBox, submitBox] = await Promise.all([footer.boundingBox(), submit.boundingBox()]);
  expect(footerBox).not.toBeNull();
  expect(submitBox).not.toBeNull();
  expect(submitBox!.height).toBeGreaterThanOrEqual(44);
  expect(submitBox!.y + submitBox!.height).toBeLessThanOrEqual(drawerBox!.y + drawerBox!.height);
  await drawer.getByRole("radio", { name: /Inside the current/ }).tap();
  await expect(submit).toBeEnabled();
  const attachmentResponse = waitForHttp(
    testPage,
    "POST",
    /^\/api\/v1\/tasks\/[^/]+\/workspace-sources$/,
    { timeout: 60_000 },
  );
  await submit.tap();
  expect((await attachmentResponse).ok()).toBe(true);
  await expectAttachmentUsage(apiClient, seedData.workspaceId, extraRepo.id);
  await expect(drawer).not.toBeVisible();
  await expect(entryPoint).toBeEnabled();
  await expect(entryPoint).toBeFocused();

  const files = testPage;
  const repositoryNode = files.locator(
    '[data-testid="file-tree-node"][data-path="mobile-local-repository-main"]',
  );
  await expect(repositoryNode).toBeVisible({ timeout: 30_000 });
  await expect(repositoryNode).toContainText("mobile-local-repository");
  await expect(
    files.getByTestId("file-tree-node").filter({ hasText: "mobile-local-folder" }),
  ).toBeVisible();
  await testPage.reload();
  await session.waitForLoad();
  await switchMobileTaskView(testPage, "Files");
  await expect(repositoryNode).toBeVisible({ timeout: 30_000 });
  await expect(repositoryNode).toContainText("mobile-local-repository");
  await expect(
    files.getByTestId("file-tree-node").filter({ hasText: "mobile-local-folder" }),
  ).toBeVisible();
  await expect(testPage.locator("html")).toHaveJSProperty(
    "scrollWidth",
    await testPage.evaluate(() => innerWidth),
  );

  // The mobile chat surface must use the task workspace root when opening an
  // absolute link into the attached repository.
  const taskState = await apiClient.getTask(task.id);
  const activeSessionId = taskState.primary_session_id;
  expect(activeSessionId).toBeTruthy();
  const sessionData = await apiClient.listTaskSessions(task.id);
  const linkedRepoPath = sessionData.sessions
    .flatMap((item) => item.worktrees ?? [])
    .map((worktree) => worktree.worktree_path)
    .find((worktreePath) => worktreePath?.endsWith("mobile-local-repository-main"));
  expect(linkedRepoPath).toBeTruthy();
  const activeFilePath = path.join(linkedRepoPath!, "mobile-repository.txt");
  fs.writeFileSync(activeFilePath, "active mobile worktree source\n");
  const registeredSourceFilePath = path.join(repositoryPath, "mobile-repository.txt");
  await apiClient.seedSessionMessage(activeSessionId!, {
    type: "message",
    content: `[mobile source](${registeredSourceFilePath}:1)`,
  });

  await testPage.reload();
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await switchMobileTaskView(testPage, "Chat");
  const chatLink = session.activeChat().getByRole("link", { name: "mobile source" });
  await expect(chatLink).toBeVisible({ timeout: 15_000 });
  await chatLink.tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible({ timeout: 15_000 });
  await expect(
    viewer
      .locator(".cm-line, .monaco-editor .view-line")
      .filter({ hasText: "active mobile worktree source" }),
  ).toBeVisible();
  await expect(viewer.getByRole("button", { name: "Close" })).toBeVisible();
  await expect(
    viewer.getByText("mobile-local-repository-main/mobile-repository.txt"),
  ).toBeVisible();
  await expect(testPage.locator("html")).toHaveJSProperty(
    "scrollWidth",
    await testPage.evaluate(() => innerWidth),
  );
  await prCapture.screenshot("registered-source-link-opened-mobile", {
    caption: "Pixel 5 file viewer showing content opened from a registered source-path link",
  });
});
