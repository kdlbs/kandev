import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { waitForAgentMessage } from "./session";
import { SessionPage } from "../pages/session-page";

export const CHAT_FILE_MARKER = "VS Code reference marker";

type ChatFileReference = { session: SessionPage; message: Locator; notePath: string };

/** Writes files into the shared repository and returns a function that undoes it. */
function writeTemporaryFiles(files: Record<string, string>): () => void {
  const undo: Array<() => void> = [];
  for (const [file, content] of Object.entries(files)) {
    const previous = fs.existsSync(file) ? fs.readFileSync(file) : null;
    const createdDir = fs.mkdirSync(path.dirname(file), { recursive: true });
    if (createdDir) undo.unshift(() => fs.rmSync(createdDir, { recursive: true, force: true }));
    undo.unshift(() =>
      previous ? fs.writeFileSync(file, previous) : fs.rmSync(file, { force: true }),
    );
    fs.writeFileSync(file, content);
  }
  return () => undo.forEach((step) => step());
}

/** Runs `check` on a task whose agent message names workspace files, then removes the files. */
export async function withChatFileReference(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  backendTmpDir: string,
  check: (reference: ChatFileReference) => Promise<void>,
) {
  const docsDir = path.join(backendTmpDir, "repos", "e2e-repo", "docs");
  const notePath = path.join(docsDir, "vscode-note.md");
  const restore = writeTemporaryFiles({
    [notePath]: "# Note\n",
    [path.join(docsDir, "relative-note.md")]: "# Relative note\n",
  });
  try {
    await check(await seedChatFileReference(page, api, seed, notePath));
  } finally {
    restore();
  }
}

async function seedChatFileReference(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  notePath: string,
): Promise<ChatFileReference> {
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
