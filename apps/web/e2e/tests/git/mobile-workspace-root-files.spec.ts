import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { expect, test } from "../../fixtures/test-base";
import fs from "node:fs";
import path from "node:path";
import {
  createWorkspaceRootFilesFixture,
  addRecentCheckoutCommit,
  deepRootDirectoryPath,
  deepRootFileContent,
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
import { watchWs } from "../../helpers/causal-waits";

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
  await testPage.reload();
  await session.waitForLoad();
  await session.waitForChatIdle();
  await setChangesPanelLayout(testPage, "tree");
  const initialListing = watcher.waitForResponse("workspace.root_files.list", {
    requestWhere: (payload) => payload.session_id === sessionId,
  });
  await switchMobileTaskView(testPage, /Changes$/);
  await initialListing;

  const panel = testPage.getByTestId("mobile-changes-panel");
  const rootFiles = panel.getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  await expectChangesPRPlacement(panel, { taskWideURL, scopedURL, scopedRepositoryName });
  const lastRepository = panel.getByTestId("changes-repo-header").last();
  await expect(lastRepository).toBeVisible();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "true");

  const expandedGap = await measureOutsideFilesGap(panel);
  await testPage.screenshot({ path: testInfo.outputPath("changes-boundary-expanded.png") });
  await prCapture.screenshot("changes-boundary", {
    caption: "Phone Changes panel with the final commit above Outside repositories.",
  });
  expect(expandedGap).not.toBeNull();
  expect(expandedGap!).toBeGreaterThanOrEqual(0);

  await lastRepository.tap();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "false");
  const collapsedGap = await measureOutsideFilesGap(panel);
  expect(collapsedGap).not.toBeNull();
  expect(collapsedGap!).toBeGreaterThanOrEqual(0);

  await lastRepository.tap();
  await expect(lastRepository).toHaveAttribute("aria-expanded", "true");
  const restoredGap = await measureOutsideFilesGap(panel);
  expect(restoredGap).not.toBeNull();
  expect(restoredGap!).toBeGreaterThanOrEqual(0);
  await rootFiles.getByRole("button", { name: "dashboard.json" }).tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible();
  await expect(viewer.getByText(workspaceRootFileMarker, { exact: true })).toBeVisible();
});

test("opens and moves workspace root files on a phone without staging or overwriting", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const watcher = watchWs(testPage);
  const { sessionId, repoPaths, gitEnv, workspaceRoot } = await createWorkspaceRootFilesFixture({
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
  await switchMobileTaskView(testPage, /Changes$/);
  await initialListing;
  const panel = testPage.getByTestId("mobile-changes-panel");
  const rootFiles = panel.getByTestId("changes-workspace-root-files");
  await expect(rootFiles).toBeVisible();
  const groupToggle = rootFiles.getByTestId("changes-root-files-toggle");
  const folderToggle = rootFiles.getByTestId("tree-dir-reports-daily");
  const nestedRow = rootFiles.getByTestId(
    `workspace-root-file-row-${WORKSPACE_ROOT_NESTED_FILE_PATH.replaceAll("/", "-")}`,
  );
  await expect(groupToggle).toHaveAttribute("aria-expanded", "true");
  await expect(folderToggle).toHaveAttribute("aria-expanded", "true");
  await groupToggle.tap();
  await expect(groupToggle).toHaveAttribute("aria-expanded", "false");
  await expect(folderToggle).toBeHidden();
  await groupToggle.tap();
  await expect(folderToggle).toBeVisible();
  await folderToggle.tap();
  await expect(folderToggle).toHaveAttribute("aria-expanded", "false");
  await expect(nestedRow).toBeHidden();
  await folderToggle.tap();
  await expect(nestedRow).toBeVisible();

  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  const scrollOwnerBox = await scrollOwner.boundingBox();
  expect(scrollOwnerBox).not.toBeNull();
  const controls = [
    groupToggle,
    folderToggle,
    nestedRow.getByRole("button", { name: WORKSPACE_ROOT_NESTED_FILE_PATH }),
    nestedRow.getByRole("button", { name: "Show more actions" }),
  ];
  for (const control of controls) {
    await control.scrollIntoViewIfNeeded();
    const bounds = await control.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.height).toBeGreaterThanOrEqual(44);
    expect(bounds!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x - 2);
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(
      scrollOwnerBox!.x + scrollOwnerBox!.width + 2,
    );
  }
  const rootFilesBox = await rootFiles.boundingBox();
  expect(rootFilesBox).not.toBeNull();
  expect(rootFilesBox!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x - 2);
  expect(rootFilesBox!.x + rootFilesBox!.width).toBeLessThanOrEqual(
    scrollOwnerBox!.x + scrollOwnerBox!.width + 2,
  );
  expect(
    await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBe(true);

  for (let level = 1; level <= DEEP_TREE_LEVEL_COUNT; level++) {
    const directoryPath = deepRootDirectoryPath(level);
    const toggle = rootFiles.getByTestId(`tree-dir-${directoryPath.replaceAll("/", "-")}`);
    await toggle.scrollIntoViewIfNeeded();
    const bounds = await toggle.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.height).toBeGreaterThanOrEqual(44);
    expect(bounds!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x);
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(
      scrollOwnerBox!.x + scrollOwnerBox!.width,
    );
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
  }

  const deepFilePath = deepRootFilePath(DEEP_TREE_LEVEL_COUNT);
  const deepFileRow = rootFiles.getByTestId(
    `workspace-root-file-row-${deepFilePath.replaceAll("/", "-")}`,
  );
  const deepFileActions = deepFileRow.getByRole("button", { name: "Show more actions" });
  await deepFileActions.scrollIntoViewIfNeeded();
  const deepFileBounds = await deepFileActions.boundingBox();
  expect(deepFileBounds).not.toBeNull();
  expect(deepFileBounds!.height).toBeGreaterThanOrEqual(44);
  expect(deepFileBounds!.x).toBeGreaterThanOrEqual(scrollOwnerBox!.x);
  expect(deepFileBounds!.x + deepFileBounds!.width).toBeLessThanOrEqual(
    scrollOwnerBox!.x + scrollOwnerBox!.width,
  );
  await deepFileActions.tap();
  const openDeepFile = testPage.getByRole("menuitem", { name: "Open", exact: true });
  await expect(openDeepFile).toBeVisible();
  await openDeepFile.tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible();
  await expect(
    viewer.getByText(deepRootFileContent(DEEP_TREE_LEVEL_COUNT), { exact: true }),
  ).toBeVisible();

  await switchMobileTaskView(testPage, /Changes$/);
  await nestedRow.getByRole("button", { name: WORKSPACE_ROOT_NESTED_FILE_PATH }).tap();
  await expect(viewer).toBeVisible();
  await expect(viewer.getByText(WORKSPACE_ROOT_NESTED_FILE_CONTENT, { exact: true })).toBeVisible();
  await switchMobileTaskView(testPage, /Changes$/);
  await rootFiles.getByRole("button", { name: "dashboard.json" }).tap();

  await expect(viewer).toBeVisible();
  await expect(viewer.getByText(workspaceRootFileMarker, { exact: true })).toBeVisible();

  await switchMobileTaskView(testPage, /Changes$/);
  const destinationName = await moveRootFileToSecondRepository(
    testPage,
    rootFiles,
    "tap",
    "dashboard.json",
    {
      watcher,
      sessionId,
      expectSuccess: true,
    },
  );
  await expect(rootFiles.getByTestId("workspace-root-file-row-dashboard.json")).toHaveCount(0);
  await expect(rootFiles).toBeVisible();
  const unstagedRow = panel.getByTestId("file-row-dashboard.json");
  await expect(unstagedRow).toBeVisible();
  await expect(panel.getByRole("button", { name: destinationName })).toBeVisible();
  await expect(panel.getByRole("button", { name: /Unstaged \(1\)/ })).toBeVisible();
  await expectRootFileUnstagedInRepository(repoPaths, gitEnv, 1, "dashboard.json");

  const conflictContent = "root-conflict-marker\n";
  await writeWorkspaceRootFileAndWait({
    watcher,
    sessionId,
    workspaceRoot,
    filePath: "dashboard.json",
    content: conflictContent,
  });
  await expect(rootFiles).toBeVisible();
  await moveRootFileToSecondRepository(testPage, rootFiles, "tap", "dashboard.json", {
    watcher,
    sessionId,
    expectSuccess: false,
  });
  const dialog = testPage.getByRole("dialog");
  await expect(
    testPage.getByTestId("toast-message").filter({ hasText: "Could not move file" }),
  ).toBeVisible();
  await expect(testPage.getByTestId("toast-message")).toContainText("target already exists");
  await expect(dialog).toBeVisible();
  expectWorkspaceRootFileContents(workspaceRoot, "dashboard.json", conflictContent);
  expect(fs.readFileSync(path.join(repoPaths[1], "dashboard.json"), "utf8")).toBe(
    `${workspaceRootFileMarker}\n`,
  );
  await expectRootFileUnstagedInRepository(repoPaths, gitEnv, 1, "dashboard.json");

  await testPage.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  const conflictRow = rootFiles.getByTestId("workspace-root-file-row-dashboard.json");
  await conflictRow.getByRole("button", { name: "Show more actions" }).tap();
  await testPage.getByRole("menuitem", { name: "Delete", exact: true }).tap();
  const confirmDelete = testPage.getByTestId("root-file-delete-confirm");
  await expect(confirmDelete).toBeVisible();
  expect(fs.existsSync(path.join(workspaceRoot, "dashboard.json"))).toBe(true);
  await confirmDelete.tap();
  await expect(conflictRow).toHaveCount(0);
  expect(fs.existsSync(path.join(workspaceRoot, "dashboard.json"))).toBe(false);
});
