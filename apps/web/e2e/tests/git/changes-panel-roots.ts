import { waitForDiffText } from "./diff-update-helpers";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import fs from "node:fs";
import path from "node:path";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { SessionPage } from "../../pages/session-page";

type Context = {
  testPage: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: { tmpDir: string };
  prCapture: PrAssetCapture;
};
const sharedPath = "src/usage/history.ts";
const header = "changes-repo-header";
const staged = "staged-files-section";
const unstaged = "unstaged-files-section";
const groupId = "changes-repo-group";
const plugin = "session-cost-reporting-plugin";
const title = "Review usage history";

type Resources = { taskId?: string; repositoryId?: string; dir?: string };

async function setupRoots(
  { testPage, apiClient, seedData, backend }: Context,
  resources: Resources,
) {
  const gitEnv = makeGitEnv(backend.tmpDir);
  resources.dir = fs.mkdtempSync(path.join(backend.tmpDir, "changes-"));
  const dir = path.join(resources.dir, plugin);
  fs.mkdirSync(dir);
  const extraGit = new GitHelper(dir, gitEnv);
  extraGit.exec("git init -b main");
  extraGit.exec('git commit --allow-empty -m "Initial commit"');
  const extra = await apiClient.createRepository(seedData.workspaceId, dir, "main", {
    name: `${plugin}-${path.basename(resources.dir).slice(-6)}`,
    pull_before_worktree: false,
  });
  resources.repositoryId = extra.id;
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId, extra.id],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  resources.taskId = task.id;
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 45_000 });
  const data = (await apiClient.listTaskSessions(task.id)) as {
    sessions: Array<{ worktrees?: Array<{ worktree_path: string; repository_id: string }> }>;
  };
  const trees = data.sessions[0].worktrees ?? [];
  expect(trees).toHaveLength(2);
  const repos = [seedData.repositoryId, extra.id].map((id) => {
    const tree = trees.find((item) => item.repository_id === id);
    if (!tree?.worktree_path) throw new Error("Missing task worktree");
    return new GitHelper(tree.worktree_path, gitEnv);
  });
  for (const [index, git] of repos.entries()) {
    git.createFile(sharedPath, `export const count = ${index};\n`);
    git.stageAll();
    git.commit("Record usage history");
  }
  repos[0].modifyFile(sharedPath, "export const count = 10;\n");
  repos[0].stageAll();
  repos[0].modifyFile(sharedPath, "export const count = 11;\n");
  return { task, repos, extra, session };
}

async function linkPullRequests(context: Context, roots: Awaited<ReturnType<typeof setupRoots>>) {
  const { apiClient, seedData } = context;
  await apiClient.mockGitHubSetUser("contributor");
  for (const [index, repository_id] of [seedData.repositoryId, roots.extra.id].entries()) {
    const repo = index ? plugin : "core";
    const pr_number = index ? 22 : 5987;
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: roots.task.id,
      workspace_id: seedData.workspaceId,
      repository_id,
      owner: "sample",
      repo,
      pr_number,
      pr_url: `https://github.com/sample/${repo}/pull/${pr_number}`,
      pr_title: title,
      head_branch: roots.repos[index].exec("git branch --show-current").trim(),
      base_branch: "main",
      author_login: "contributor",
      state: "open",
      mergeable_state: index ? "draft" : "clean",
    });
  }
}

async function openPanel(context: Context, session: SessionPage, mobile: boolean) {
  if (mobile) await switchMobileTaskView(context.testPage, /Changes$/);
  else await session.clickTab("Changes");
  const panel = mobile ? context.testPage.getByTestId("mobile-changes-panel") : session.changes;
  await expect(panel.getByTestId(groupId)).toHaveCount(2, { timeout: 30_000 });
  return panel;
}

async function checkRecovery(context: Context, panel: Locator, git: GitHelper, mobile: boolean) {
  const group = panel.getByTestId(groupId).filter({ has: context.testPage.getByTestId(staged) });
  const commits = group.getByTestId("commits-section-collapse-toggle");
  await expect(commits).toHaveAttribute("aria-expanded", "false");
  await commits.click();
  await panel.getByRole("button", { name: "Search files", exact: true }).click();
  await panel.getByPlaceholder("Search files...").fill("history");
  await panel.getByRole("button", { name: "Close search" }).click();
  await expect(commits).toHaveAttribute("aria-expanded", "true");
  await context.testPage.mouse.move(0, 0);
  await context.testPage.keyboard.press("Escape");
  await expect(context.testPage.getByRole("tooltip")).toHaveCount(0);
  await context.prCapture.screenshot("pending");
  const lock = git.exec("git rev-parse --absolute-git-dir").trim() + "/index.lock";
  fs.writeFileSync(lock, "", { flag: "wx" });
  try {
    await group.getByTestId(unstaged).getByTestId("repo-group-action").click();
    await expect(context.testPage.getByText(/Stage all.*failed/i).first()).toBeVisible({
      timeout: 15_000,
    });
    expect(git.exec("git status --porcelain")).toContain("MM ");
    await context.prCapture.screenshot("failure");
  } finally {
    fs.unlinkSync(lock);
  }
  await group.getByTestId(unstaged).getByTestId("repo-group-action").click();
  await expect.poll(() => git.exec("git status --porcelain")).toContain("M  ");
  const stagedGroup = group.getByTestId(staged);
  if (mobile) {
    await stagedGroup.getByRole("button", { name: "Show more actions", exact: true }).first().tap();
    await context.testPage.getByRole("menuitem", { name: "Unstage file" }).tap();
  } else await stagedGroup.getByTestId("repo-group-secondary-action").click();
  await expect.poll(() => git.exec("git status --porcelain")).toContain(" M ");
}

async function checkRoots(context: Context, panel: Locator, mobile: boolean) {
  const groups = panel.getByTestId(groupId);
  const primary = groups.filter({ has: context.testPage.locator('a[href$="/pull/5987"]') });
  const secondary = groups.filter({ hasText: plugin });
  await expect(primary.getByRole("link", { name: /5987.*Open/i })).toBeVisible({ timeout: 20_000 });
  await expect(secondary.locator('a[href$="/pull/22"]')).toBeVisible();
  await expect(primary.getByTestId(unstaged)).toBeVisible();
  await expect(primary.getByTestId(staged)).toBeVisible();
  await expect(secondary.getByTestId(unstaged)).toBeVisible();
  const label = primary.getByTestId(header).locator("span").first();
  const dir = mobile
    ? primary.getByTitle("src/usage").first()
    : primary.locator('[data-testid^="tree-dir-"] span').first();
  expect((await dir.boundingBox())!.x).toBeGreaterThan((await label.boundingBox())!.x);
  await primary.getByTestId("commits-section-collapse-toggle").click();
  await context.prCapture.screenshot("recovered");
  await primary.getByTestId("commits-section-collapse-toggle").click();
  const toggle = primary.getByTestId(header);
  if (mobile) await toggle.tap();
  else await toggle.press("Enter");
  await expect(primary.getByTestId(unstaged)).toHaveCount(0);
  await expect(secondary.getByTestId(unstaged)).toBeVisible();
  await context.prCapture.screenshot("collapsed");
  await toggle.click();
  await expect(primary.getByTestId(staged)).toBeVisible();
  if (mobile) {
    const scope = primary.getByTestId(staged);
    const folder = scope.getByTestId("staged-files-section-collapse-toggle");
    const file = scope.getByTitle(sharedPath, { exact: true });
    const box = (await folder.boundingBox())!;
    expect(box.height).toBe(44);
    expect((await scope.boundingBox())!.height).toBe(44);
    expect((await file.boundingBox())!.y).toBeCloseTo(box.y, 0);
    await folder.tap();
    await expect(file).toHaveCount(0);
    await folder.tap();
    await expect(file).toBeVisible();
  }
  await context.prCapture.screenshot("expanded");
  await checkDiff(context.testPage, secondary, mobile, 21);
  await checkDiff(context.testPage, primary, mobile, 12);
  return primary;
}

async function checkDiff(page: Page, group: Locator, mobile: boolean, value: number) {
  const file = group.getByTestId(unstaged).getByText("history.ts", { exact: true });
  if (mobile) await file.tap();
  else await file.click();
  await waitForDiffText(page, "count = " + value, 15_000);
  if (mobile) {
    await page.keyboard.press("Escape");
    await expect(page.getByText("File Changes")).toBeHidden();
  }
}

export async function exerciseRepositoryChanges(context: Context, mobile: boolean) {
  const { testPage, apiClient } = context;
  const layout = (await apiClient.getUserSettings()).settings.changes_panel_layout;
  await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
  const resources: Resources = {};
  try {
    const roots = await setupRoots(context, resources);
    const [first, second] = roots.repos;
    const otherHead = second.getCurrentSha();
    const firstHead = first.getCurrentSha();
    const pending = await openPanel(context, roots.session, mobile);
    await checkRecovery(context, pending, first, mobile);
    expect(second.getCurrentSha()).toBe(otherHead);
    expect(second.exec("git status --porcelain")).toBe("");
    second.modifyFile(sharedPath, "export const count = 21;\n");
    first.stageAll();
    first.modifyFile(sharedPath, "export const count = 12;\n");
    await linkPullRequests(context, roots);
    await testPage.reload();
    await roots.session.waitForLoad();
    const panel = await openPanel(context, roots.session, mobile);
    const primary = await checkRoots(context, panel, mobile);
    await primary.getByTestId(unstaged).getByTestId("repo-group-action").click();
    await expect(primary.getByTestId(unstaged)).toHaveCount(0);
    expect(second.exec("git status --porcelain")).toContain(" M ");
    await primary.getByTestId(staged).getByTestId("repo-group-action").click();
    await testPage.getByTestId("commit-title-input").fill("Update the usage counter");
    await testPage.getByRole("dialog").getByRole("button", { name: "Commit", exact: true }).click();
    await expect.poll(() => first.getCurrentSha(), { timeout: 20_000 }).not.toBe(firstHead);
    expect(first.exec("git status --porcelain")).toBe("");
    expect(second.getCurrentSha()).toBe(otherHead);
    expect(second.exec("git status --porcelain")).toContain(" M ");
  } finally {
    try {
      if (resources.taskId)
        await apiClient.deleteTask(resources.taskId, { discardWorktreeChanges: true });
      if (resources.repositoryId) await apiClient.deleteRepository(resources.repositoryId);
      if (resources.dir) fs.rmSync(resources.dir, { recursive: true, force: true });
    } finally {
      await apiClient.mockGitHubReset();
      if (layout) await apiClient.saveUserSettings({ changes_panel_layout: layout });
    }
  }
}
