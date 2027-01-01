import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { expect, test } from "../../fixtures/test-base";
import fs from "node:fs";
import path from "node:path";
import {
  createWorkspaceRootFilesFixture,
  addRecentCheckoutCommit,
  deepRootFilePath,
  DEEP_TREE_LEVEL_COUNT,
  expectChangesPRPlacement,
  expectRootFileUnstagedInRepository,
  expectWorkspaceRootFileContents,
  moveRootFileToSecondRepository,
  setChangesPanelLayout,
  seedChangesPanelBoundaryPRs,
  measureOutsideFilesGap,
  WORKSPACE_ROOT_NESTED_FILE_CONTENT,
  WORKSPACE_ROOT_NESTED_FILE_PATH,
  workspaceRootFileMarker,
  writeWorkspaceRootFileAndWait,
} from "./workspace-root-files.helpers";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";

// @covers AC-UI-CHANGES-ROOTS-001.2
test("shows the freshest status for duplicate checkout PR associations", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, taskId, repositoryIds } = await createWorkspaceRootFilesFixture({
    testPage,
    apiClient,
    seedData,
    backend,
    watcher,
  });
  const primaryRepositoryId = repositoryIds[0]!;
  const secondaryRepositoryId = repositoryIds[1]!;
  const prUrl = "https://github.com/changes-panel-e2e/fresh-status/pull/7333";
  const sharedPR = {
    task_id: taskId,
    workspace_id: seedData.workspaceId,
    owner: "changes-panel-e2e",
    repo: "fresh-status",
    pr_number: 7333,
    pr_url: prUrl,
    pr_title: "Fresh status PR",
    head_branch: "feature/fresh-status",
    base_branch: "main",
    author_login: "e2e",
  };
  await apiClient.mockGitHubAssociateTaskPR({
    ...sharedPR,
    repository_id: primaryRepositoryId,
    state: "open",
  });
  await apiClient.mockGitHubAssociateTaskPR({
    ...sharedPR,
    repository_id: secondaryRepositoryId,
    state: "open",
  });
  await expect.poll(() => apiClient.listTaskPRs(taskId)).toHaveLength(2);

  await testPage.reload();
  await session.waitForLoad();
  await session.waitForChatIdle();
  await setChangesPanelLayout(testPage, "tree");
  await session.clickTab("Changes");
  const prLink = session.changes.locator(`a[href="${prUrl}"]`);
  await expect(prLink).toHaveCount(1);
  await expect(prLink).toContainText("Open");

  await dwell(
    25,
    "clock-separation",
    "Each mock PR write receives its updated_at value from the backend clock.",
  );
  await apiClient.mockGitHubAssociateTaskPR({
    ...sharedPR,
    repository_id: secondaryRepositoryId,
    state: "merged",
    merged_at: new Date().toISOString(),
  });
  await expect
    .poll(async () =>
      (await apiClient.listTaskPRs(taskId)).map((pr) => `${pr.repository_id}:${pr.state}`).sort(),
    )
    .toEqual([`${primaryRepositoryId}:open`, `${secondaryRepositoryId}:merged`].sort());

  await testPage.reload();
  await session.waitForLoad();
  await session.waitForChatIdle();
  await session.clickTab("Changes");
  const refreshedLink = session.changes.locator(`a[href="${prUrl}"]`);
  await expect(refreshedLink).toHaveCount(1);
  await expect(refreshedLink).toContainText("Merged");
});

// @covers AC-UI-CHANGES-ROOTS-001.2 AC-UI-CHANGES-ROOTS-001.5
test("keeps the last repository above outside files", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, taskId, sessionId, repoPaths, gitEnv, repositoryIds, scopedRepositoryName } =
    await createWorkspaceRootFilesFixture({
      testPage,
      apiClient,
      seedData,
      backend,
      watcher,
    });
  const headBranch = addRecentCheckoutCommit(repoPaths[1]!, gitEnv);
  const { taskWideURL, scopedURL } = await seedChangesPanelBoundaryPRs({
    apiClient,
    taskId,
    workspaceId: seedData.workspaceId,
    scopedRepositoryId: repositoryIds[1]!,
    headBranch,
  });
  await expect.poll(() => apiClient.listTaskPRs(taskId)).toHaveLength(2);
  // Reload can request the listing before the Changes tab is selected.
  const openChanges = Promise.resolve().then(async () => {
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle();
    await setChangesPanelLayout(testPage, "tree");
    await session.clickTab("Changes");
  });
  const initialListing = watcher.waitForResponse("workspace.root_files.list", {
    requestWhere: (payload) => payload.session_id === sessionId,
    timeoutAfter: openChanges,
  });
  await Promise.all([openChanges, initialListing]);

  const panel = session.changes;
  const rootFiles = panel.getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  await expectChangesPRPlacement(panel, { taskWideURL, scopedURL, scopedRepositoryName });
  const lastRepository = panel.getByTestId("changes-repo-header").last();
  await expect(lastRepository).toBeVisible();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "true");

  const expandedGap = await measureOutsideFilesGap(panel);
  await testPage.screenshot({ path: testInfo.outputPath("changes-boundary-expanded.png") });
  await prCapture.screenshot("changes-boundary", {
    caption: "Desktop Changes panel with the final commit above Outside repositories.",
  });
  expect(expandedGap).not.toBeNull();
  expect(expandedGap!).toBeGreaterThanOrEqual(0);

  await lastRepository.click();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "false");
  const collapsedGap = await measureOutsideFilesGap(panel);
  expect(collapsedGap).not.toBeNull();
  expect(Math.abs(collapsedGap!)).toBeLessThanOrEqual(1);

  await lastRepository.click();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "true");
  const restoredGap = await measureOutsideFilesGap(panel);
  expect(restoredGap).not.toBeNull();
  expect(restoredGap!).toBeGreaterThanOrEqual(0);
  await rootFiles.getByRole("button", { name: "dashboard.json" }).click();
  await expect(testPage.getByTestId("file-editor-content")).toContainText(workspaceRootFileMarker);
});

test("opens and moves workspace root files without staging or overwriting", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, sessionId, repoPaths, gitEnv, workspaceRoot } =
    await createWorkspaceRootFilesFixture({
      testPage,
      apiClient,
      seedData,
      backend,
      watcher,
    });
  await setChangesPanelLayout(testPage, "tree");

  const initialListing = watcher.waitForResponse("workspace.root_files.list", {
    requestWhere: (payload) => payload.session_id === sessionId,
  });
  await session.clickTab("Changes");
  await initialListing;
  const rootFiles = session.changes.getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  await expect(rootFiles.getByTestId("changes-root-files-toggle")).toBeVisible();
  const nestedRow = rootFiles.getByTestId(
    `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
  );
  await expect(rootFiles.getByTestId("tree-dir-reports-daily")).toHaveAttribute(
    "aria-expanded",
    "true",
  );
  await expect(nestedRow).toBeVisible();
  await nestedRow.getByRole("button", { name: WORKSPACE_ROOT_NESTED_FILE_PATH }).click();

  await expect(
    testPage.getByText(WORKSPACE_ROOT_NESTED_FILE_CONTENT, { exact: true }),
  ).toBeVisible();

  await rootFiles.getByRole("button", { name: "dashboard.json" }).click();

  const editor = testPage.getByTestId("file-editor-content");
  const editorContent = editor.locator(".cm-content:visible, .monaco-editor:visible .view-lines");
  await expect(editorContent).toHaveCount(1);
  await expect(editorContent).toContainText(workspaceRootFileMarker);

  const destinationName = await moveRootFileToSecondRepository(
    testPage,
    rootFiles,
    "click",
    WORKSPACE_ROOT_NESTED_FILE_PATH,
    {
      watcher,
      sessionId,
      expectSuccess: true,
    },
  );
  await expect(
    rootFiles.getByTestId(
      `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
    ),
  ).toHaveCount(0);
  await expect(rootFiles).toBeVisible();
  const unstagedRow = session.changes.getByTestId("file-row-reports-daily-summary.md");
  await expect(unstagedRow).toBeVisible();
  await expect(session.changes.getByRole("button", { name: destinationName })).toBeVisible();
  await expect(session.changes.getByRole("button", { name: /Unstaged \(1\)/ })).toBeVisible();
  await expectRootFileUnstagedInRepository(repoPaths, gitEnv, 1, WORKSPACE_ROOT_NESTED_FILE_PATH);
  expect(fs.readFileSync(path.join(repoPaths[1], WORKSPACE_ROOT_NESTED_FILE_PATH), "utf8")).toBe(
    `${WORKSPACE_ROOT_NESTED_FILE_CONTENT}\n`,
  );

  const conflictContent = "nested-root-conflict-marker\n";
  await writeWorkspaceRootFileAndWait({
    watcher,
    sessionId,
    workspaceRoot,
    filePath: WORKSPACE_ROOT_NESTED_FILE_PATH,
    content: conflictContent,
  });
  await expect(rootFiles).toBeVisible();
  await moveRootFileToSecondRepository(
    testPage,
    rootFiles,
    "click",
    WORKSPACE_ROOT_NESTED_FILE_PATH,
    {
      watcher,
      sessionId,
      expectSuccess: false,
    },
  );
  const dialog = testPage.getByRole("dialog");
  await expect(
    testPage.getByTestId("toast-message").filter({ hasText: "Could not move file" }),
  ).toBeVisible();
  await expect(testPage.getByTestId("toast-message")).toContainText("target already exists");
  await expect(dialog).toBeVisible();
  expectWorkspaceRootFileContents(workspaceRoot, WORKSPACE_ROOT_NESTED_FILE_PATH, conflictContent);
  expect(fs.readFileSync(path.join(repoPaths[1], WORKSPACE_ROOT_NESTED_FILE_PATH), "utf8")).toBe(
    `${WORKSPACE_ROOT_NESTED_FILE_CONTENT}\n`,
  );
  await expectRootFileUnstagedInRepository(repoPaths, gitEnv, 1, WORKSPACE_ROOT_NESTED_FILE_PATH);
});

test("deletes a workspace root file from its context menu after confirmation", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, workspaceRoot } = await createWorkspaceRootFilesFixture({
    testPage,
    apiClient,
    seedData,
    backend,
    watcher,
  });
  await setChangesPanelLayout(testPage, "tree");
  await session.clickTab("Changes");
  const row = session.changes
    .getByTestId("changes-workspace-root-files")
    .getByTestId("workspace-root-file-row-dashboard.json");
  const header = session.changes.getByTestId("changes-root-files-toggle");
  const menu = testPage.getByRole("menu");
  const copyFullPath = testPage.getByRole("menuitem", { name: "Copy full path" });
  await expect(row).toBeVisible();
  const [headerBox, rowBox] = await Promise.all([header.boundingBox(), row.boundingBox()]);
  expect(headerBox).not.toBeNull();
  expect(rowBox).not.toBeNull();
  // The header menu opens beside the row from the left edge and over it from the center.
  for (const headerX of [headerBox!.x + 40, headerBox!.x + headerBox!.width / 2]) {
    await testPage.mouse.click(headerX, headerBox!.y + headerBox!.height / 2, { button: "right" });
    await expect(testPage.getByRole("menuitem", { name: "Copy workspace path" })).toBeVisible();
    await expect(menu).toBeFocused();
    await testPage.keyboard.press("Escape");
    // Raw input reopens at once; a locator click would wait for the closed menu to clear.
    await testPage.mouse.click(rowBox!.x + 40, rowBox!.y + rowBox!.height / 2, { button: "right" });
    await expect(copyFullPath).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);
  }
  await row.click({ button: "right" });
  await expect(copyFullPath).toBeVisible();
  await prCapture.screenshot("outside-file-menu", {
    caption: "Right-click menu for a file in Outside repositories.",
  });
  await testPage.getByRole("menuitem", { name: "Delete", exact: true }).click();
  const confirm = testPage.getByTestId("root-file-delete-confirm");
  await expect(confirm).toBeVisible();
  expect(fs.existsSync(path.join(workspaceRoot, "dashboard.json"))).toBe(true);
  await confirm.click();
  await expect(row).toHaveCount(0);
  expect(fs.existsSync(path.join(workspaceRoot, "dashboard.json"))).toBe(false);
});

test("keeps deep outside-file actions inside the desktop Changes panel", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, sessionId } = await createWorkspaceRootFilesFixture({
    testPage,
    apiClient,
    seedData,
    backend,
    watcher,
    includeDeepTree: true,
  });
  await setChangesPanelLayout(testPage, "tree");

  const initialListing = watcher.waitForResponse("workspace.root_files.list", {
    requestWhere: (payload) => payload.session_id === sessionId,
  });
  await session.clickTab("Changes");
  await initialListing;

  const rootFiles = session.changes.getByTestId("changes-workspace-root-files");
  const deepestFilePath = deepRootFilePath(DEEP_TREE_LEVEL_COUNT);
  const deepestFile = rootFiles.getByTestId(
    `workspace-root-file-row-${deepestFilePath.replaceAll("/", "-")}`,
  );
  const openButton = deepestFile.getByRole("button", { name: deepestFilePath });
  const fileName = deepestFile.getByTestId("changes-file-name");
  const overflowButton = deepestFile.getByRole("button", { name: "Show more actions" });
  const scrollOwner = testPage.getByTestId("changes-panel-scroll-owner");
  await overflowButton.scrollIntoViewIfNeeded();

  const [scrollOwnerBox, openButtonBox, fileNameBox, overflowButtonBox] = await Promise.all([
    scrollOwner.boundingBox(),
    openButton.boundingBox(),
    fileName.boundingBox(),
    overflowButton.boundingBox(),
  ]);
  expect(scrollOwnerBox).not.toBeNull();
  expect(openButtonBox).not.toBeNull();
  expect(fileNameBox).not.toBeNull();
  expect(overflowButtonBox).not.toBeNull();
  expect(fileNameBox!.width).toBeGreaterThan(0);
  expect(fileNameBox!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x - 2);
  expect(fileNameBox!.x + fileNameBox!.width).toBeLessThanOrEqual(
    scrollOwnerBox!.x + scrollOwnerBox!.width + 2,
  );
  expect(openButtonBox!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x - 2);
  expect(openButtonBox!.x + openButtonBox!.width).toBeLessThanOrEqual(
    scrollOwnerBox!.x + scrollOwnerBox!.width + 2,
  );
  expect(overflowButtonBox!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x - 2);
  expect(overflowButtonBox!.x + overflowButtonBox!.width).toBeLessThanOrEqual(
    scrollOwnerBox!.x + scrollOwnerBox!.width + 2,
  );

  await overflowButton.click();
  await expect(testPage.getByRole("menuitem", { name: "Open", exact: true })).toBeVisible();
});

test("matches repository headers and file names in both Changes layouts", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { session, repoPaths } = await createWorkspaceRootFilesFixture({
    testPage,
    apiClient,
    seedData,
    backend,
    watcher,
  });
  const gitEnv = makeGitEnv(backend.tmpDir);
  for (const [index, repoPath] of repoPaths.entries()) {
    new GitHelper(repoPath, gitEnv).createFile(`src/reference-${index}.ts`, `reference ${index}\n`);
  }
  await setChangesPanelLayout(testPage, "tree");
  await session.clickTab("Changes");
  const panel = session.changes;
  const rootFiles = panel.getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  await expect(panel.getByTestId("changes-repo-group")).toHaveCount(2, { timeout: 30_000 });

  const groupToggle = rootFiles.getByTestId("changes-root-files-toggle");
  const repositoryToggle = panel.getByTestId("changes-repo-header").first();
  const [outsideHeaderBox, repositoryHeaderBox] = await Promise.all([
    groupToggle.boundingBox(),
    repositoryToggle.boundingBox(),
  ]);
  expect(outsideHeaderBox).not.toBeNull();
  expect(repositoryHeaderBox).not.toBeNull();
  expect(Math.abs(outsideHeaderBox!.x - repositoryHeaderBox!.x)).toBeLessThanOrEqual(1);
  const outsideHeaderStyle = await groupToggle.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.fontFamily, style.fontSize, style.fontWeight, style.letterSpacing];
  });
  const repositoryHeaderStyle = await repositoryToggle.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.fontFamily, style.fontSize, style.fontWeight, style.letterSpacing];
  });
  expect(outsideHeaderStyle).toEqual(repositoryHeaderStyle);

  const outsideName = rootFiles
    .getByTestId(`workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`)
    .getByTestId("changes-file-name");
  const repositoryName = panel
    .getByTestId("file-row-src-reference-0.ts")
    .getByTestId("changes-file-name");
  const outsideNameStyle = await outsideName.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.fontFamily, style.fontSize, style.fontWeight];
  });
  const repositoryNameStyle = await repositoryName.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.fontFamily, style.fontSize, style.fontWeight];
  });
  expect(outsideNameStyle).toEqual(repositoryNameStyle);
  const [outsideRowBox, repositoryRowBox] = await Promise.all([
    rootFiles
      .getByTestId(
        `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
      )
      .boundingBox(),
    panel.getByTestId("file-row-src-reference-0.ts").boundingBox(),
  ]);
  expect(Math.abs(outsideRowBox!.height - repositoryRowBox!.height)).toBeLessThanOrEqual(1);

  await groupToggle.click();
  await expect(groupToggle).toHaveAttribute("aria-expanded", "false");
  await expect(groupToggle).toContainText("2");
  await testPage.keyboard.press("Enter");
  await expect(groupToggle).toHaveAttribute("aria-expanded", "true");

  await setChangesPanelLayout(testPage, "flat");
  await expect(rootFiles.getByTestId("tree-dir-reports-daily")).toHaveCount(0);
  await expect(
    rootFiles.getByRole("button", { name: WORKSPACE_ROOT_NESTED_FILE_PATH }),
  ).toBeVisible();
  await expect(
    rootFiles
      .getByTestId(
        `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
      )
      .getByTestId("changes-file-name"),
  ).toContainText("summary.md");
});

test("keeps outside repository controls at phone size with a fine pointer", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const watcher = watchWs(testPage);
  await createWorkspaceRootFilesFixture({
    testPage,
    apiClient,
    seedData,
    backend,
    watcher,
  });
  await setChangesPanelLayout(testPage, "tree");
  await switchMobileTaskView(testPage, /Changes$/);
  const rootFiles = testPage
    .getByTestId("mobile-changes-panel")
    .getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  const controls = [
    rootFiles.getByTestId("changes-root-files-toggle"),
    rootFiles.getByTestId("tree-dir-reports-daily"),
    rootFiles
      .getByTestId(
        `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
      )
      .getByRole("button", { name: WORKSPACE_ROOT_NESTED_FILE_PATH }),
    rootFiles
      .getByTestId(
        `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
      )
      .getByRole("button", { name: "Show more actions" }),
  ];
  for (const control of controls) {
    const bounds = await control.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.height).toBeGreaterThanOrEqual(44);
  }
  expect(
    await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBe(true);
  await expect(
    testPage.getByTestId("mobile-changes-panel").getByTestId("changes-panel-scroll-owner"),
  ).toBeVisible();
});
