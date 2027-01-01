import { type Page } from "@playwright/test";
import path from "node:path";
import fs from "node:fs";
import { randomBytes } from "node:crypto";
import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { GitHelper, makeGitEnv, createStandardProfile } from "../../helpers/git-helper";
import { SessionPage } from "../../pages/session-page";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { watchWs } from "../../helpers/causal-waits";

// Download is wired in file-context-menu.tsx → useFileOperations.downloadFile →
// HTTP HEAD check → native browser download. We drive the visible flow:
// right-click a file, pick Download, assert the browser download event fires
// with the right filename and content.

async function setupTask({
  testPage,
  apiClient,
  seedData,
  profileName,
  taskTitle,
  requiredPath,
}: {
  testPage: Page;
  apiClient: ApiClient;
  seedData: { workspaceId: string; workflowId: string; startStepId: string; repositoryId: string };
  profileName: string;
  taskTitle: string;
  requiredPath: string;
}) {
  const profile = await createStandardProfile(apiClient, profileName);
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, taskTitle, profile.id, {
    description: "/e2e:simple-message",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });

  await expect
    .poll(async () => (await apiClient.getTaskEnvironment(task.id))?.status ?? null, {
      timeout: 30_000,
      message: `Waiting for ${taskTitle} task environment to be ready`,
    })
    .toBe("ready");
  await expect
    .poll(
      async () => {
        const environment = await apiClient.getTaskEnvironment(task.id);
        const repositoryWorktree = environment?.repos?.find(
          (repository) => repository.repository_id === seedData.repositoryId,
        )?.worktree_path;
        const candidatePaths = [
          repositoryWorktree,
          ...(environment?.repos ?? []).map((repository) => repository.worktree_path),
          environment?.workspace_path,
          environment?.worktree_path,
        ].filter(
          (candidate, index, paths): candidate is string =>
            Boolean(candidate) && paths.indexOf(candidate) === index,
        );
        return candidatePaths.some((candidate) =>
          fs.existsSync(path.join(candidate, requiredPath)),
        );
      },
      { timeout: 60_000, message: `Waiting for ${taskTitle} worktree materialization` },
    )
    .toBe(true);
  const gateway = watchWs(testPage);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const treeResponse = gateway.waitForResponse("workspace.tree.get");
  await testPage.reload();
  await session.waitForLoad();
  await treeResponse;
  await session.clickTab("Files");
  return session;
}

test.describe("File tree Download", () => {
  test("Download menu item downloads the file with its original name and content", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const repoDir = path.join(backend.tmpDir, "repos", "e2e-repo");
    const git = new GitHelper(repoDir, makeGitEnv(backend.tmpDir));
    git.exec("git checkout main");
    const fileName = "download-me.txt";
    const fileContent = "kandev download test payload";
    git.createFile(fileName, fileContent);
    git.stageAll();
    git.commit("seed download file");
    git.pushMainWithRetry();

    const session = await setupTask({
      testPage,
      apiClient,
      seedData,
      profileName: "ft-dl",
      taskTitle: "FT Download",
      requiredPath: fileName,
    });

    const node = await session.fileTree.waitForFileTreeNode(fileName);

    await node.click({ button: "right" });
    const downloadItem = testPage.getByRole("menuitem", { name: "Download" });
    await expect(downloadItem).toBeVisible({ timeout: 5_000 });

    const downloadPromise = testPage.waitForEvent("download");
    await downloadItem.click();
    const download = await downloadPromise;

    expect(download.suggestedFilename()).toBe(fileName);

    // Read the downloaded bytes and verify they match the seeded content.
    const tmpPath = path.join(backend.tmpDir, `dl-${Date.now()}.txt`);
    await download.saveAs(tmpPath);
    expect(fs.readFileSync(tmpPath, "utf8")).toBe(fileContent);
  });

  test("downloads a binary file above the editor limit and reports one that is gone", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    const repoDir = path.join(backend.tmpDir, "repos", "e2e-repo");
    const git = new GitHelper(repoDir, makeGitEnv(backend.tmpDir));
    git.exec("git checkout main");
    git.createFile("download-seed.txt", "seed");
    git.stageAll();
    git.commit("seed large download task");
    git.pushMainWithRetry();
    const taskTitle = "FT Large Download";
    const session = await setupTask({
      testPage,
      apiClient,
      seedData,
      profileName: "ft-dl-large",
      taskTitle,
      requiredPath: "download-seed.txt",
    });

    const taskId = new URL(testPage.url()).pathname.split("/").pop()!;
    const environment = await apiClient.getTaskEnvironment(taskId);
    const worktree = [
      ...(environment?.repos ?? []).map((repository) => repository.worktree_path),
      environment?.worktree_path,
      environment?.workspace_path,
    ].find(
      (candidate): candidate is string =>
        Boolean(candidate) && fs.existsSync(path.join(candidate!, "download-seed.txt")),
    )!;
    const fileName = "backup.dump";
    const content = randomBytes(11 * 1024 * 1024);
    fs.writeFileSync(path.join(worktree, fileName), content);

    const socketRequests: string[] = [];
    testPage.on("websocket", (socket) =>
      socket.on("framesent", ({ payload }) => socketRequests.push(String(payload))),
    );
    await testPage.reload();
    await session.waitForLoad();
    await session.clickTab("Files");
    const node = await session.fileTree.waitForFileTreeNode(fileName);
    const chooseDownload = async () => {
      await node.click({ button: "right" });
      const item = testPage.getByRole("menuitem", { name: "Download" });
      await expect(item).toBeVisible();
      await waitForFiniteAnimations(testPage.getByRole("menu"));
      await testPage.screenshot({ path: testInfo.outputPath("menu.png") });
      await item.click();
    };

    const downloadPromise = testPage.waitForEvent("download");
    await chooseDownload();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe(fileName);
    const saved = path.join(backend.tmpDir, `large-${Date.now()}.dump`);
    await download.saveAs(saved);
    expect(fs.readFileSync(saved).equals(content)).toBe(true);
    expect(socketRequests.length).toBeGreaterThan(0);
    expect(socketRequests.filter((frame) => frame.includes("workspace.file.get"))).toEqual([]);

    // Fail the check itself: removing the file also removes its tree row.
    let downloads = 0;
    testPage.on("download", () => (downloads += 1));
    await testPage.route("**/workspace/files/content?*", (route) =>
      route.fulfill({ status: 404, body: "" }),
    );
    await chooseDownload();
    const toast = testPage.getByTestId("toast-message");
    await expect(toast.getByText("Failed to download file")).toBeVisible();
    await waitForFiniteAnimations(toast);
    await expect(testPage.getByRole("menu")).toHaveCount(0);
    await testPage.screenshot({ path: testInfo.outputPath("toast.png") });
    expect(downloads).toBe(0);
  });

  test("Download is hidden for directory nodes", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const repoDir = path.join(backend.tmpDir, "repos", "e2e-repo");
    const git = new GitHelper(repoDir, makeGitEnv(backend.tmpDir));
    git.exec("git checkout main");
    // Seed a directory (via a file inside it).
    git.createFile("subdir/inside.txt", "child");
    git.stageAll();
    git.commit("seed subdir");
    git.pushMainWithRetry();

    const session = await setupTask({
      testPage,
      apiClient,
      seedData,
      profileName: "ft-dl-dir",
      taskTitle: "FT Download Dir",
      requiredPath: "subdir/inside.txt",
    });

    const dirNode = await session.fileTree.waitForFileTreeNode("subdir");
    await dirNode.click({ button: "right" });

    // The menu itself must render (Delete/Rename are still available), but
    // Download must not be part of it for a directory.
    const renameItem = testPage.getByRole("menuitem", { name: "Rename" });
    await expect(renameItem).toBeVisible({ timeout: 5_000 });
    await expect(testPage.getByRole("menuitem", { name: "Download" })).toHaveCount(0);
  });
});
