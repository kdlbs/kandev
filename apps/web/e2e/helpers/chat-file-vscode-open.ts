import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { waitForAgentMessage } from "./session";
import { SessionPage } from "../pages/session-page";

export const CHAT_FILE_MARKER = "VS Code reference marker";

/** Seeds a local-executor task whose agent message names a workspace file. */
export async function seedChatFileReference(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  backendTmpDir: string,
) {
  const repoDir = path.join(backendTmpDir, "repos", "e2e-repo");
  const notePath = path.join(repoDir, "docs", "vscode-note.md");
  fs.mkdirSync(path.dirname(notePath), { recursive: true });
  fs.writeFileSync(notePath, "# Note\n");
  fs.writeFileSync(path.join(repoDir, "docs", "relative-note.md"), "# Relative note\n");
  const { executors } = await api.listExecutors();
  const localExecutor = executors.find((executor) => executor.type === "local");
  if (!localExecutor) throw new Error("The embedded editor fixture requires a local executor");

  const content =
    `${CHAT_FILE_MARKER}: ${notePath}:3, status Proposed. ` +
    "See docs/relative-note.md, not docs/missing-note.md.";
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Chat file VS Code",
    seed.agentProfileId,
    {
      description: `e2e:message(${JSON.stringify(content)})`,
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
      executor_id: localExecutor.id,
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForAgentMessage(api, task.session_id, CHAT_FILE_MARKER);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const message = page
    .getByTestId("agent-message-highlight")
    .filter({ hasText: CHAT_FILE_MARKER })
    .last();
  return { session, message, notePath };
}
