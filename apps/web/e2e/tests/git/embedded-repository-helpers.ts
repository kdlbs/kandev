import { expect, type Locator, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import type { ApiClient } from "../../helpers/api-client";
import { resetSeedRepositoryCheckout } from "../../helpers/seed-repository-checkout";
import { waitForLatestSessionDone, waitForSessionGitHydration } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

export const EMBEDDED_REPOSITORY_PATH = "nested/";
export const EMBEDDED_REPOSITORY_NAME = "nested";
export const EMBEDDED_REPOSITORY_BRANCH = "review-demo";
export const EMBEDDED_REPOSITORY_HELP =
  "Changes shows the attached repository. To review the inner branch, use a task with the inner repository and branch.";

const SETTINGS_FILE = "settings.yaml";

function makeIsolatedGitEnv(tmpDir: string): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = {};
  for (const [key, value] of Object.entries(process.env)) {
    if (!key.toUpperCase().startsWith("GIT_")) env[key] = value;
  }
  return {
    ...env,
    HOME: tmpDir,
    GIT_AUTHOR_NAME: "E2E Test",
    GIT_AUTHOR_EMAIL: "e2e@test.local",
    GIT_COMMITTER_NAME: "E2E Test",
    GIT_COMMITTER_EMAIL: "e2e@test.local",
  };
}

function runGit(cwd: string, env: NodeJS.ProcessEnv, args: string[]): string {
  return execFileSync("git", args, {
    cwd,
    env,
    encoding: "utf8",
    stdio: "pipe",
  }).trim();
}

export function createEmbeddedRepositorySource(tmpDir: string): {
  sourcePath: string;
  gitEnv: NodeJS.ProcessEnv;
  cleanup: () => void;
} {
  const gitEnv = makeIsolatedGitEnv(tmpDir);
  const root = fs.mkdtempSync(path.join(tmpDir, "embedded-repository-"));
  const sourcePath = path.join(root, "source");
  fs.mkdirSync(sourcePath);

  runGit(sourcePath, gitEnv, ["init", "-b", "main"]);
  fs.writeFileSync(path.join(sourcePath, SETTINGS_FILE), "mode: base\n");
  runGit(sourcePath, gitEnv, ["add", SETTINGS_FILE]);
  runGit(sourcePath, gitEnv, ["commit", "-m", "Base settings"]);
  runGit(sourcePath, gitEnv, ["checkout", "-b", EMBEDDED_REPOSITORY_BRANCH]);
  fs.writeFileSync(path.join(sourcePath, SETTINGS_FILE), "mode: review\n");
  runGit(sourcePath, gitEnv, ["add", SETTINGS_FILE]);
  runGit(sourcePath, gitEnv, ["commit", "-m", "Review settings"]);

  return {
    sourcePath,
    gitEnv,
    cleanup: () => fs.rmSync(root, { recursive: true, force: true }),
  };
}

function taskWorktreeCandidate(
  environment: Awaited<ReturnType<ApiClient["getTaskEnvironment"]>>,
  repositoryId: string,
): string {
  if (!environment) return "";
  const repository = environment.repos?.find((repo) => repo.repository_id === repositoryId);
  if (repository?.worktree_path) return repository.worktree_path;
  const firstRepository = environment.repos?.[0];
  if (firstRepository?.worktree_path) return firstRepository.worktree_path;
  return environment.workspace_path ?? environment.worktree_path ?? "";
}

async function waitForTaskWorktree(
  apiClient: ApiClient,
  taskId: string,
  repositoryId: string,
): Promise<string> {
  let worktreePath = "";
  await expect
    .poll(
      async () => {
        const environment = await apiClient.getTaskEnvironment(taskId);
        const candidate = taskWorktreeCandidate(environment, repositoryId);
        if (environment?.status !== "ready" || !candidate) return false;
        worktreePath = candidate;
        return fs.existsSync(path.join(candidate, ".git"));
      },
      { timeout: 60_000, message: "Waiting for the embedded repository task worktree" },
    )
    .toBe(true);
  return worktreePath;
}

export async function seedEmbeddedRepositoryTask(args: {
  apiClient: ApiClient;
  seedData: SeedData;
  backend: BackendContext;
  title: string;
}): Promise<{
  taskId: string;
  sessionId: string;
  worktreePath: string;
  gitEnv: NodeJS.ProcessEnv;
}> {
  const { apiClient, seedData, backend, title } = args;
  resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  const gitEnv = makeIsolatedGitEnv(backend.tmpDir);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  if (!task.session_id) {
    throw new Error(`${title} did not create a task session`);
  }
  const worktreePath = await waitForTaskWorktree(apiClient, task.id, seedData.repositoryId);
  await waitForLatestSessionDone(
    apiClient,
    task.id,
    1,
    `${title} session did not finish startup before cloning`,
    60_000,
  );
  return { taskId: task.id, sessionId: task.session_id, worktreePath, gitEnv };
}

export function cloneEmbeddedRepository(
  sourcePath: string,
  worktreePath: string,
  gitEnv: NodeJS.ProcessEnv,
): string {
  const clonePath = path.join(worktreePath, EMBEDDED_REPOSITORY_NAME);
  runGit(worktreePath, gitEnv, [
    "clone",
    "--no-hardlinks",
    "--branch",
    EMBEDDED_REPOSITORY_BRANCH,
    sourcePath,
    clonePath,
  ]);
  try {
    const untracked = execFileSync(
      "git",
      ["ls-files", "--others", "--exclude-standard", "--exclude=node_modules/", "-z"],
      { cwd: worktreePath, env: gitEnv, encoding: "utf8" },
    );
    expect(untracked.split("\0")).toContain(EMBEDDED_REPOSITORY_PATH);
  } catch (error) {
    fs.rmSync(clonePath, { recursive: true, force: true });
    throw error;
  }
  return clonePath;
}

export function moveEmbeddedRepositoryOut(clonePath: string, tmpDir: string): string {
  const removalRoot = fs.mkdtempSync(path.join(tmpDir, "embedded-removed-"));
  const movedPath = path.join(removalRoot, EMBEDDED_REPOSITORY_NAME);
  fs.renameSync(clonePath, movedPath);
  return movedPath;
}

export async function waitForEmbeddedRepositorySession(
  page: Page,
  sessionId: string,
): Promise<SessionPage> {
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 45_000 });
  await waitForSessionGitHydration(page, sessionId);
  return session;
}

export async function openEmbeddedRepositorySession(
  page: Page,
  taskId: string,
  sessionId: string,
): Promise<SessionPage> {
  await page.goto(`/t/${taskId}`);
  return waitForEmbeddedRepositorySession(page, sessionId);
}

export async function openEmbeddedRepositoryChanges(
  session: SessionPage,
  input: "click" | "tap",
): Promise<void> {
  await session.clickTab("Changes");
  await expect(session.changes).toBeVisible({ timeout: 10_000 });
  await expandEmbeddedRepositorySection(session.changes, input);
}

export async function expandEmbeddedRepositorySection(
  panel: Locator,
  input: "click" | "tap",
): Promise<void> {
  const toggle = panel.getByTestId("unstaged-files-section-collapse-toggle");
  await expect(toggle).toBeVisible({ timeout: 20_000 });
  await expect
    .poll(
      async () => {
        if ((await toggle.getAttribute("aria-expanded")) === "true") return true;
        if (input === "tap") await toggle.tap();
        else await toggle.click();
        return (await toggle.getAttribute("aria-expanded")) === "true";
      },
      { timeout: 15_000, message: "Unstaged section did not stay expanded" },
    )
    .toBe(true);
}

export function embeddedRepositoryRow(panel: Locator): Locator {
  return panel.locator(`[data-file-path="${EMBEDDED_REPOSITORY_PATH}"]`);
}

export async function expectEmbeddedRepositoryVisible(panel: Locator): Promise<Locator> {
  const row = embeddedRepositoryRow(panel);
  await expect(row).toHaveCount(1, { timeout: 30_000 });
  await expect(row).toBeVisible();
  await expect(row.getByTestId("changes-file-name")).toHaveText(EMBEDDED_REPOSITORY_PATH);
  await expect(
    panel.locator(`[data-changes-tree-directory="${EMBEDDED_REPOSITORY_NAME}"]`),
  ).toHaveCount(0);
  await expect(panel.locator('[data-changes-file*="settings.yaml"]')).toHaveCount(0);
  await expect(panel.getByText(SETTINGS_FILE, { exact: true })).toHaveCount(0);
  await expect(panel.getByTestId("unstaged-files-section-collapse-toggle")).toContainText("(1)");
  await expect(panel.locator("[data-changes-file]")).toHaveCount(1);
  const indicator = row.getByTestId("embedded-repository-indicator");
  await expect(indicator).toBeVisible();
  await expect(indicator).toHaveAttribute("aria-label", "Embedded Git repository");
  await expect(row.locator(`button[title="${EMBEDDED_REPOSITORY_PATH}"]`)).toHaveCount(1);
  return row;
}

export async function expectEmbeddedRowContained(row: Locator, touch: boolean): Promise<void> {
  const rowBox = await row.boundingBox();
  const nameBox = await row.getByTestId("changes-file-name").boundingBox();
  const indicatorBox = await row.getByTestId("embedded-repository-indicator").boundingBox();
  expect(rowBox).not.toBeNull();
  expect(nameBox).not.toBeNull();
  expect(indicatorBox).not.toBeNull();
  expect(indicatorBox!.x).toBeGreaterThanOrEqual(rowBox!.x);
  expect(nameBox!.x).toBeGreaterThanOrEqual(indicatorBox!.x + indicatorBox!.width - 1);
  expect(nameBox!.x + nameBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width + 1);

  if (touch) {
    const trigger = row.getByRole("button", { name: "Show more actions", exact: true });
    const triggerBox = await trigger.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
    expect(triggerBox!.height).toBeGreaterThanOrEqual(44);
    expect(triggerBox!.x + triggerBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width + 1);
    expect(rowBox!.height).toBeLessThanOrEqual(56);
    return;
  }

  const status = row.locator("[data-file-status]");
  const statusBox = await status.boundingBox();
  expect(statusBox).not.toBeNull();
  expect(nameBox!.x + nameBox!.width).toBeLessThanOrEqual(statusBox!.x + 1);
  expect(statusBox!.x + statusBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width + 1);
}

export async function expectNoHorizontalOverflow(locator: Locator): Promise<void> {
  await expect
    .poll(() => locator.evaluate((node) => node.scrollWidth <= node.clientWidth))
    .toBe(true);
}

export async function openEmbeddedRepositoryMenu(
  page: Page,
  row: Locator,
  input: "click" | "tap",
): Promise<{ trigger: Locator; menu: Locator }> {
  const trigger = row.getByRole("button", { name: "Show more actions", exact: true });
  await expect(trigger).toBeVisible();
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
  expect(triggerBox!.height).toBeGreaterThanOrEqual(44);
  expect(
    await trigger.evaluate((element) => {
      const box = element.getBoundingClientRect();
      return element.contains(
        document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2),
      );
    }),
  ).toBe(true);
  if (input === "tap") await trigger.tap();
  else await trigger.click();
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  await waitForFiniteAnimations(menu);
  return { trigger, menu };
}

export async function expectEmbeddedRepositoryMenu(
  page: Page,
  menu: Locator,
  help: string = EMBEDDED_REPOSITORY_HELP,
): Promise<void> {
  await expect(menu).toContainText(EMBEDDED_REPOSITORY_PATH);
  await expect(menu).toContainText("Embedded Git repository");
  await expect(menu.getByText(help, { exact: true })).toBeVisible();
  const viewport = page.viewportSize();
  const menuBox = await menu.boundingBox();
  expect(viewport).not.toBeNull();
  expect(menuBox).not.toBeNull();
  expect(menuBox!.x).toBeGreaterThanOrEqual(0);
  expect(menuBox!.x + menuBox!.width).toBeLessThanOrEqual(viewport!.width);
  expect(menuBox!.y).toBeGreaterThanOrEqual(0);
  expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(viewport!.height);
}

export async function expectEmbeddedRepositoryTooltip(
  page: Page,
  help: string = EMBEDDED_REPOSITORY_HELP,
): Promise<Locator> {
  const tooltip = page.getByRole("tooltip");
  await expect(tooltip).toBeVisible();
  await waitForFiniteAnimations(tooltip);
  await expect(tooltip).toContainText("Embedded Git repository");
  await expect(tooltip).toContainText(help);
  const viewport = page.viewportSize();
  const tooltipBox = await tooltip.boundingBox();
  expect(viewport).not.toBeNull();
  expect(tooltipBox).not.toBeNull();
  expect(tooltipBox!.x).toBeGreaterThanOrEqual(0);
  expect(tooltipBox!.x + tooltipBox!.width).toBeLessThanOrEqual(viewport!.width);
  expect(tooltipBox!.y).toBeGreaterThanOrEqual(0);
  expect(tooltipBox!.y + tooltipBox!.height).toBeLessThanOrEqual(viewport!.height);
  return tooltip;
}

export async function waitForEmbeddedRepositoryRemoved(
  panel: Locator,
  worktreePath: string,
  gitEnv: NodeJS.ProcessEnv,
): Promise<void> {
  await expect
    .poll(() => panel.locator(`[data-file-path="${EMBEDDED_REPOSITORY_PATH}"]`).count(), {
      timeout: 45_000,
      message: "Waiting for complete status refresh to clear embedded row",
    })
    .toBe(0);
  await expect(panel.getByTestId("unstaged-files-section-collapse-toggle")).toHaveCount(0);
  await expect(panel.locator("[data-changes-file]")).toHaveCount(0);
  await expect
    .poll(() => runGit(worktreePath, gitEnv, ["status", "--porcelain", "--untracked-files=all"]))
    .toBe("");
}
