import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { openPhoneTaskSwitcher } from "./phone-task-navigation";
import { waitForSessionDone } from "./session";
import { waitForCascadeArchiveCleanup } from "./session-resume-recovery";
import { GitHelper, makeGitEnv } from "./git-helper";
import { SessionPage } from "../pages/session-page";

type UnarchiveMultiRepoScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  prCapture: PrAssetCapture;
  mobile: boolean;
  waitForCleanup: boolean;
};

type TaskEnvironment = NonNullable<Awaited<ReturnType<ApiClient["getTaskEnvironment"]>>>;

type RecoveryProof = {
  branch: string;
  commit: string;
  marker: string;
  content: string;
};

type UnarchiveRecoveryResponse = {
  unarchived_ids: string[];
  recovery: Array<{
    task_id: string;
    repository_id: string;
    repository_name: string;
    branch: string;
    status: string;
  }>;
};

async function createSecondRepository(
  apiClient: ApiClient,
  seedData: SeedData,
  tmpDir: string,
  suffix: string,
) {
  const repositoryPath = path.join(tmpDir, "repos", `unarchive-recovery-${suffix}`);
  const name = `Recovery docs ${suffix}`;
  fs.mkdirSync(repositoryPath, { recursive: true });
  const gitEnv = makeGitEnv(tmpDir);
  execFileSync("git", ["init", "-b", "main"], { cwd: repositoryPath, env: gitEnv });
  execFileSync("git", ["commit", "--allow-empty", "-m", "init"], {
    cwd: repositoryPath,
    env: gitEnv,
  });
  const repository = await apiClient.createRepository(
    seedData.workspaceId,
    repositoryPath,
    "main",
    { name, pull_before_worktree: false },
  );
  return { id: repository.id, name, gitEnv };
}

async function createRecoveryTask(
  apiClient: ApiClient,
  seedData: SeedData,
  repositoryIds: string[],
  suffix: string,
) {
  const title = `Multi-repository archive recovery ${suffix}`;
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repositories: repositoryIds.map((repository_id) => ({
        repository_id,
        base_branch: "main",
      })),
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  if (!task.session_id) throw new Error("multi-repository recovery task has no session");
  const child = await apiClient.createTask(seedData.workspaceId, `Unstarted child ${suffix}`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    parent_id: task.id,
    workspace_mode: "inherit_parent",
    start_when_unblocked: false,
  });
  return { task, child, title, sessionId: task.session_id };
}

function hasExpectedWorktree(
  environment: TaskEnvironment | null,
  repositoryId: string,
  requireBranch: boolean,
): boolean {
  const repository = environment?.repos?.find((entry) => entry.repository_id === repositoryId);
  return Boolean(
    repository?.worktree_path &&
    fs.existsSync(repository.worktree_path) &&
    (!requireBranch || repository.worktree_branch),
  );
}

async function waitForTaskRepositoryWorktrees(
  apiClient: ApiClient,
  taskId: string,
  repositoryIds: string[],
  message: string,
  requireBranch: boolean,
): Promise<TaskEnvironment> {
  let environment: TaskEnvironment | null = null;
  await expect
    .poll(
      async () => {
        environment = await apiClient.getTaskEnvironment(taskId);
        return repositoryIds.every((repositoryId) =>
          hasExpectedWorktree(environment, repositoryId, requireBranch),
        );
      },
      { timeout: 60_000, message },
    )
    .toBe(true);
  if (!environment) throw new Error("task environment was not created");
  return environment;
}

function commitRepositoryProofs(
  environment: TaskEnvironment,
  repositoryIds: string[],
  gitEnv: NodeJS.ProcessEnv,
): Map<string, RecoveryProof> {
  const proofByRepository = new Map<string, RecoveryProof>();
  for (const repositoryId of repositoryIds) {
    const repository = environment.repos?.find((entry) => entry.repository_id === repositoryId);
    if (!repository?.worktree_path || !repository.worktree_branch) {
      throw new Error(`worktree was not created for repository ${repositoryId}`);
    }
    const marker = `archive-recovery-${repositoryId}.txt`;
    const content = `committed recovery proof for ${repositoryId}`;
    const git = new GitHelper(repository.worktree_path, gitEnv);
    git.createFile(marker, content);
    git.stageFile(marker);
    const commit = git.commit("Preserve multi-repository archive recovery proof");
    expect(git.exec("git branch --show-current").trim()).toBe(repository.worktree_branch);
    proofByRepository.set(repositoryId, {
      branch: repository.worktree_branch,
      commit,
      marker,
      content,
    });
  }
  return proofByRepository;
}

async function openArchiveConfirmation(
  page: Page,
  session: SessionPage,
  title: string,
  mobile: boolean,
): Promise<Locator> {
  if (mobile) {
    await openPhoneTaskSwitcher(page, "click");
    const taskSwitcher = page.getByRole("dialog", { name: "Tasks", exact: true });
    const row = taskSwitcher
      .getByTestId("sidebar-task-item")
      .filter({ has: page.getByText(title, { exact: true }) });
    await expect(row).toBeVisible();
    await row.getByRole("button", { name: "Task actions" }).tap();
    await page
      .getByTestId("sidebar-task-action-sheet")
      .getByRole("button", { name: "Archive", exact: true })
      .tap();
    const dialog = page.getByRole("dialog", { name: /^Archive “/ });
    await expect(dialog).toBeVisible();
    return dialog;
  }

  const row = session.sidebar
    .getByTestId("sidebar-task-item")
    .filter({ has: page.getByText(title, { exact: true }) });
  await expect(row).toBeVisible();
  await row.getByRole("button", { name: "Task actions" }).click({ force: true });
  await page.getByRole("menuitem", { name: "Archive", exact: true }).click();
  const dialog = page.getByRole("alertdialog");
  await expect(dialog).toBeVisible();
  return dialog;
}

async function activate(locator: Locator, mobile: boolean): Promise<void> {
  if (mobile) await locator.tap();
  else await locator.click();
}

async function archiveCascadeTask({
  page,
  apiClient,
  backend,
  session,
  title,
  taskId,
  childId,
  mobile,
  waitForCleanup,
}: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  session: SessionPage;
  title: string;
  taskId: string;
  childId: string;
  mobile: boolean;
  waitForCleanup: boolean;
}): Promise<void> {
  const confirmation = await openArchiveConfirmation(page, session, title, mobile);
  await activate(confirmation.getByTestId("archive-cascade-checkbox"), mobile);
  const archiveResponse = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `/api/v1/tasks/${taskId}/archive` &&
      response.request().method() === "POST",
  );
  await activate(confirmation.getByRole("button", { name: "Archive all", exact: true }), mobile);
  expect((await archiveResponse).ok()).toBe(true);
  await expect(confirmation).toBeHidden();
  if (waitForCleanup) {
    await waitForCascadeArchiveCleanup(backend.tmpDir, taskId);
    expect((await apiClient.getTask(taskId)).archived_at).toBeTruthy();
    expect((await apiClient.getTask(childId)).archived_at).toBeTruthy();
  }
}

async function requestUnarchive(
  page: Page,
  taskId: string,
  mobile: boolean,
): Promise<UnarchiveRecoveryResponse> {
  const button = page.getByTestId("task-unarchive-button");
  await expect(button).toBeVisible();
  const responsePromise = page.waitForResponse(
    (response) =>
      response.url().endsWith(`/api/v1/tasks/${taskId}/unarchive`) &&
      response.request().method() === "POST",
  );
  await activate(button, mobile);
  const response = await responsePromise;
  expect(response.ok()).toBe(true);
  return (await response.json()) as UnarchiveRecoveryResponse;
}

function assertRecoveredRepositoryWorktrees(
  environment: TaskEnvironment,
  repositoryIds: string[],
  proofByRepository: Map<string, RecoveryProof>,
  gitEnv: NodeJS.ProcessEnv,
): void {
  for (const repositoryId of repositoryIds) {
    const repository = environment.repos?.find((entry) => entry.repository_id === repositoryId);
    const proof = proofByRepository.get(repositoryId);
    if (!repository?.worktree_path || !proof) {
      throw new Error(`restored worktree or recovery proof missing for repository ${repositoryId}`);
    }
    const git = new GitHelper(repository.worktree_path, gitEnv);
    expect(git.exec("git branch --show-current").trim()).toBe(proof.branch);
    expect(git.getCurrentSha()).toBe(proof.commit);
    expect(fs.readFileSync(path.join(repository.worktree_path, proof.marker), "utf8")).toBe(
      proof.content,
    );
  }
}

async function captureRestoredTaskList(
  page: Page,
  prCapture: PrAssetCapture,
  workspaceId: string,
  title: string,
  mobile: boolean,
): Promise<void> {
  await page.goto(`/tasks?workspace=${workspaceId}&archive=active&workflow=all&repository=all`);
  if (mobile) {
    const row = page
      .getByTestId("mobile-tasks-list-scroll")
      .getByTestId("sidebar-task-item")
      .filter({ hasText: title });
    await expect(row).toBeVisible();
  } else {
    const row = page.getByTestId("tasks-list-row").filter({ hasText: title });
    await expect(row).toBeVisible();
  }
  await prCapture.screenshot("multi-repo-restored-tasks", {
    caption: "The active parent remains listed after the two-repository restore.",
  });
}

export async function runUnarchiveMultiRepoScenario({
  page,
  apiClient,
  backend,
  seedData,
  prCapture,
  mobile,
  waitForCleanup,
}: UnarchiveMultiRepoScenarioOptions): Promise<void> {
  const suffix = `${mobile ? "phone" : "desktop"}-${Date.now()}`;
  const secondRepository = await createSecondRepository(
    apiClient,
    seedData,
    backend.tmpDir,
    suffix,
  );
  const repositoryIds = [seedData.repositoryId, secondRepository.id];
  const primaryRepository = await apiClient.getRepository(seedData.repositoryId);
  const repositoryNames = new Map([
    [seedData.repositoryId, primaryRepository.name],
    [secondRepository.id, secondRepository.name],
  ]);
  const gitEnv = secondRepository.gitEnv;
  const { task, child, title, sessionId } = await createRecoveryTask(
    apiClient,
    seedData,
    repositoryIds,
    suffix,
  );

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 60_000 });
  await session.expectChatResponseVisible("simple mock response", 0, { timeout: 30_000 });

  const environment = await waitForTaskRepositoryWorktrees(
    apiClient,
    task.id,
    repositoryIds,
    "Waiting for both task repository worktrees",
    true,
  );
  const proofByRepository = commitRepositoryProofs(environment, repositoryIds, gitEnv);
  await archiveCascadeTask({
    page,
    apiClient,
    backend,
    session,
    title,
    taskId: task.id,
    childId: child.id,
    mobile,
    waitForCleanup,
  });

  await page.goto(`/t/${task.id}`);
  const archivedSession = new SessionPage(page);
  await archivedSession.waitForLoad();
  const result = await requestUnarchive(page, task.id, mobile);
  expect(result.unarchived_ids).toEqual(expect.arrayContaining([task.id, child.id]));
  const recovery = result.recovery ?? [];
  expect(recovery).toHaveLength(repositoryIds.length);
  expect(recovery.map((entry) => entry.repository_id).sort()).toEqual([...repositoryIds].sort());
  for (const repositoryId of repositoryIds) {
    const proof = proofByRepository.get(repositoryId);
    if (!proof) throw new Error(`recovery proof missing for repository ${repositoryId}`);
    expect(recovery.find((entry) => entry.repository_id === repositoryId)).toMatchObject({
      task_id: task.id,
      repository_name: repositoryNames.get(repositoryId),
      branch: proof.branch,
      status: "local",
    });
  }

  const toast = page.getByTestId("toast-message");
  await expect(toast).toContainText("Task and 1 subtask unarchived");
  await prCapture.screenshot("multi-repo-unarchive-result", {
    locator: toast,
    caption: "One unarchive result counts the restored subtask after the two-repository restore.",
  });

  await captureRestoredTaskList(page, prCapture, seedData.workspaceId, title, mobile);
  await page.goto(`/t/${task.id}`);
  const resumedSession = new SessionPage(page);
  await resumedSession.waitForLoad();

  await waitForSessionDone(
    apiClient,
    task.id,
    sessionId,
    "Waiting for the restored session to resume",
    60_000,
  );
  await resumedSession.waitForChatIdle({ timeout: 60_000 });
  const restoredEnvironment = await waitForTaskRepositoryWorktrees(
    apiClient,
    task.id,
    repositoryIds,
    "Waiting for both restored repository worktrees",
    false,
  );
  assertRecoveredRepositoryWorktrees(restoredEnvironment, repositoryIds, proofByRepository, gitEnv);
  expect((await apiClient.getTask(task.id)).archived_at ?? null).toBeNull();
  expect((await apiClient.getTask(child.id)).archived_at ?? null).toBeNull();
  await prCapture.screenshot("multi-repo-resumed-session", {
    caption: "The restored task session resumes with its repositories on their original branches.",
  });
  await assertNoDocumentHorizontalOverflow(page, "multi-repository unarchive and resume");
}
