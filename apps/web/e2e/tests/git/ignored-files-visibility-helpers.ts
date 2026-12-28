import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import { resetSeedRepositoryCheckout } from "../../fixtures/test-base";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import type { SessionPage } from "../../pages/session-page";
import { createFixtureTask, type ChangesFileFilterContext } from "./changes-file-filter-helpers";

export const CHANGED_FILE = "apps/notes.txt";
export const IGNORED_DIR = ".e2e-shots";
export const IGNORED_IMAGE = `${IGNORED_DIR}/mockup.png`;

const ONE_PIXEL_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
  "base64",
);

export async function seedIgnoredFilesTask(
  page: Page,
  context: ChangesFileFilterContext,
  title: string,
) {
  const { apiClient, seedData, backend } = context;
  resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  const git = new GitHelper(seedData.repositoryPath, makeGitEnv(backend.tmpDir));
  git.createFile(".gitignore", `${IGNORED_DIR}/\n`);
  git.createFile(CHANGED_FILE, "base\n");
  git.stageAll();
  git.commit("Ignored files fixture");
  const session = await createFixtureTask(page, apiClient, seedData, title, `${title} Profile`);
  git.modifyFile(CHANGED_FILE, "changed\n");
  return { session, git };
}

/**
 * Writes the ignored image while a turn is running, then lets the turn end, so
 * only the turn-end refresh can reveal it.
 */
export async function writeIgnoredImageDuringTurn(
  session: SessionPage,
  git: GitHelper,
  tmpDir: string,
  send: (script: string) => Promise<void>,
) {
  const release = path.join(tmpDir, `ignored-release-${Date.now()}`);
  await send(`e2e:await_file(${JSON.stringify(release)})\ne2e:message("image written")`);
  await expect(session.agentStatus()).toBeVisible({ timeout: 20_000 });
  git.createFile(IGNORED_IMAGE, ONE_PIXEL_PNG);
  fs.writeFileSync(release, "");
  await session.waitForChatIdle({ timeout: 45_000 });
}

export function stagedPaths(git: GitHelper): string[] {
  return git.exec("git diff --cached --name-only").split("\n").filter(Boolean);
}
