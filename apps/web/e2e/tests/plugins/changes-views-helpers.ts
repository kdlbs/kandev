import type { Locator, Page } from "@playwright/test";
import { expect, test, resetSeedRepositoryCheckout } from "../../fixtures/test-base";
import { GitHelper, makeGitEnv, createStandardProfile } from "../../helpers/git-helper";
import { mockTurnGate } from "../../helpers/mock-turn-gate";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { SessionPage } from "../../pages/session-page";
import type { ChangesFileFilterContext } from "../git/changes-file-filter-helpers";

export const UI_FILE = "apps/web/alpha.ts";
export const TEST_FILE = "tests/alpha.test.ts";
export const DOC_FILE = "docs/guide.md";
const DONE = "Review continued after switching views";

export async function cleanupReview({ apiClient, seedData, backend }: ChangesFileFilterContext) {
  resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  await uninstallFixturePlugin(apiClient);
}

export async function runningReview(
  page: Page,
  { apiClient, seedData, backend }: ChangesFileFilterContext,
) {
  resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  const git = new GitHelper(seedData.repositoryPath, makeGitEnv(backend.tmpDir));
  const turn = mockTurnGate(backend.tmpDir, DONE);
  const profile = await createStandardProfile(apiClient, "Changes reviewer");
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Review the file changes",
    profile.id,
    {
      description: turn.prompt,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const url = "/t/" + task.id;
  await page.goto(url);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const messages = session.chat.locator("[data-agent-message-body]");
  await expect(messages.getByText("Queue blocking turn started", { exact: true })).toBeVisible({
    timeout: 30000,
  });
  const sessions = async () =>
    (await apiClient.listTaskSessions(task.id)).sessions.map((s) => ({
      id: s.id,
      execution: s.agent_execution_id,
    }));
  const before = await sessions();
  expect(before).toHaveLength(1);
  expect(before[0].execution).toBeTruthy();
  for (const path of [UI_FILE, DOC_FILE, TEST_FILE])
    git.createFile(path, "export const example = 1;\n");
  const finish = async () => {
    expect(await sessions()).toEqual(before);
    await turn.release();
    await expect(messages.getByText(DONE, { exact: true })).toBeVisible({ timeout: 30000 });
  };
  return { git, session, finish, url };
}

export async function expectLayerGroups(panel: Locator) {
  await expect(panel.getByRole("heading", { level: 4 })).toHaveText(["Frontend", "Tests", "Other"]);
  await expect(panel.locator("[data-changes-file]")).toHaveCount(3);
}

export async function capture(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
}
