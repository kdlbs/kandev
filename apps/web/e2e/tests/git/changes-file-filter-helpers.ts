import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { createStandardProfile, GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { resetSeedRepositoryCheckout } from "../../helpers/seed-repository-checkout";
import { waitForSessionGitHydration } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

export const BASE_FILE = "apps/web/button.tsx";
export const UNTRACKED_BUTTON_FILE = "apps/web/button-group.tsx";
export const NON_MATCHING_FILE = "apps/web/card.tsx";
export const STAGED_FILE = "apps/web/button-staged.ts";
export const COMMIT_FILE = "apps/web/button-commit.ts";
export const OTHER_COMMIT_FILE = "docs/other-commit.ts";

export const BUTTON_COMMIT_MESSAGE = "Add button commit";
export const OTHER_COMMIT_MESSAGE = "Add other commit";

export type ChangesFileFilterFixture = {
  session: SessionPage;
  git: GitHelper;
  buttonCommitSha: string;
  otherCommitSha: string;
};

type FixtureOptions = {
  commits?: boolean;
  profileName?: string;
};

export type ChangesFileFilterContext = {
  apiClient: ApiClient;
  seedData: SeedData;
  backend: { tmpDir: string };
};

export async function createFixtureTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  profileName: string,
): Promise<SessionPage> {
  const profile = await createStandardProfile(apiClient, profileName);
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
    description: "/e2e:simple-message",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  await expect
    .poll(async () => (await apiClient.getTaskEnvironment(task.id))?.status ?? null, {
      timeout: 60_000,
      message: `Waiting for ${title} workspace preparation`,
    })
    .toBe("ready");
  const watcher = watchWs(page);
  const initialGitHydration = watcher.waitForResponse("session.git.commits");
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 45_000 });
  await initialGitHydration;
  await waitForSessionGitHydration(page, task.session_id!);
  return session;
}

/**
 * Seeds a base file in the shared fixture checkout, creates a task, then adds
 * unstaged, staged, and committed files in nested directories. The commits are
 * local so the Changes panel lists them.
 */
export async function seedChangesFileFilterFixture(
  page: Page,
  context: ChangesFileFilterContext,
  title: string,
  options: FixtureOptions = {},
): Promise<ChangesFileFilterFixture> {
  const { apiClient, seedData, backend } = context;
  resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  const git = new GitHelper(seedData.repositoryPath, makeGitEnv(backend.tmpDir));
  const wantsCommits = options.commits !== false;
  if (wantsCommits) {
    git.createFile(BASE_FILE, "export const button = 'base';\n");
    git.stageAll();
    git.commit("Base button fixture");
  }

  const session = await createFixtureTask(
    page,
    apiClient,
    seedData,
    title,
    options.profileName ?? `${title} Profile`,
  );

  git.modifyFile(BASE_FILE, "export const button = 'changed';\n");
  git.createFile(UNTRACKED_BUTTON_FILE, "export const buttonGroup = true;\n");
  git.createFile(NON_MATCHING_FILE, "export const card = true;\n");

  let buttonCommitSha = "";
  let otherCommitSha = "";
  if (wantsCommits) {
    git.createFile(COMMIT_FILE, "export const committedButton = true;\n");
    git.stageFile(COMMIT_FILE);
    buttonCommitSha = git.commit(BUTTON_COMMIT_MESSAGE);
    git.createFile(OTHER_COMMIT_FILE, "export const otherCommit = true;\n");
    git.stageFile(OTHER_COMMIT_FILE);
    otherCommitSha = git.commit(OTHER_COMMIT_MESSAGE);
  }
  // Stage last so the earlier commits do not absorb the staged fixture.
  git.createFile(STAGED_FILE, "export const stagedButton = true;\n");
  git.stageFile(STAGED_FILE);

  return {
    session,
    git,
    buttonCommitSha,
    otherCommitSha,
  };
}

export function changesFileRowTestId(path: string): string {
  return `file-row-${path.replace(/[/\\]/g, "-")}`;
}

export async function openDesktopChangesPanel(
  session: SessionPage,
  expectedRowPath = BASE_FILE,
): Promise<void> {
  await session.clickTab("Changes");
  await expect(session.changes).toBeVisible({ timeout: 10_000 });
  await session.expandChangesSection("unstaged-files-section");
  await expect(session.changes.getByTestId(changesFileRowTestId(expectedRowPath))).toBeVisible({
    timeout: 20_000,
  });
}

export async function openMobileChangesPanel(page: Page): Promise<void> {
  await switchMobileTaskView(page, /Changes$/);
  await expect(page.getByTestId("mobile-changes-panel")).toBeVisible({ timeout: 10_000 });
}
