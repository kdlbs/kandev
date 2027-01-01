import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { createEmptyRemoteRepository } from "./empty-remote-repository";
import { GitHelper, createStandardProfile, publishSeedCommit } from "./git-helper";
import {
  waitForAgentMessage,
  waitForSessionDone,
  waitForWorkspaceFile,
  waitForWorkspacePath,
} from "./session";
import { waitForActiveTaskSession } from "./session-store";
import { SessionPage } from "../pages/session-page";
import { expandLastActivity } from "./chat-activity";

export async function withToolFileTask(
  context: {
    testPage: Page;
    apiClient: ApiClient;
    seedData: SeedData;
    backend: BackendContext;
    extraFile?: { name: string; content: string };
  },
  kind: "read" | "search",
  run: (session: SessionPage, title: string) => Promise<void>,
) {
  const { testPage, apiClient, seedData, backend } = context;
  const fixture = createEmptyRemoteRepository(backend.tmpDir, `tool-file-${kind}`);
  const git = new GitHelper(fixture.localPath, fixture.gitEnv);
  const fileName = kind === "read" ? "Dockerfile" : "LICENSE";
  const content =
    kind === "read"
      ? Array.from({ length: 500 }, (_, index) => `read fixture line ${index + 1}`).join("\n")
      : "search fixture content";
  let repositoryId: string | undefined;
  let profileId: string | undefined;
  let taskId: string | undefined;
  try {
    git.createFile(fileName, content);
    if (context.extraFile) git.createFile(context.extraFile.name, context.extraFile.content);
    git.stageAll();
    git.commit(`add ${fileName}`);
    publishSeedCommit(git, fixture.remoteURL);
    repositoryId = (await apiClient.createRepository(seedData.workspaceId, fixture.localPath)).id;
    profileId = (await createStandardProfile(apiClient, `tool-file-${kind}-${Date.now()}`)).id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Tool file ${kind}`,
      profileId,
      {
        description: 'e2e:message("ready")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("Missing task session");
    await waitForWorkspaceFile(apiClient, task.session_id, fileName);
    const workspace = await waitForWorkspacePath(apiClient, task.id, task.session_id);
    const title = kind === "read" ? path.join(workspace, fileName) : fileName;
    await apiClient.seedSessionMessage(task.session_id, {
      type: kind === "read" ? "tool_read" : "tool_search",
      content: `Tool ${kind}`,
      metadata: {
        status: "complete",
        tool_call_id: `tool-file-${kind}`,
        normalized:
          kind === "read"
            ? {
                read_file: {
                  file_path: title,
                  offset: 300,
                  limit: 1,
                  output: { content: "read fixture line 300", line_count: 1 },
                },
              }
            : { code_search: { path: ".", output: { files: [title], file_count: 1 } } },
      },
    });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await waitForActiveTaskSession(testPage, task.id, task.session_id);
    await expandLastActivity(session.activeChat(), false);
    await run(session, title);
  } finally {
    if (taskId) await apiClient.deleteTask(taskId, { discardWorktreeChanges: true });
    if (repositoryId) await apiClient.deleteRepository(repositoryId);
    if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    fixture.cleanup();
  }
}

export type FileToolsJourney = {
  session: SessionPage;
  workspace: string;
  taskId: string;
  sessionId: string;
  editMessageId: string;
  startEdit: () => Promise<void>;
  completeEdit: () => Promise<void>;
};

type FileToolsContext = {
  testPage: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: BackendContext;
};

function unifiedDiff(relPath: string, oldLine: string, newLine: string): string {
  return [
    `diff --git a/${relPath} b/${relPath}`,
    `--- a/${relPath}`,
    `+++ b/${relPath}`,
    "@@ -1,1 +1,1 @@",
    `-${oldLine}`,
    `+${newLine}`,
    "",
  ].join("\n");
}

export async function withFileToolsTask(
  context: FileToolsContext,
  run: (journey: FileToolsJourney) => Promise<void>,
) {
  const { testPage, apiClient, seedData, backend } = context;
  const fixture = createEmptyRemoteRepository(backend.tmpDir, "tool-file-journey");
  const git = new GitHelper(fixture.localPath, fixture.gitEnv);
  let repositoryId: string | undefined;
  let profileId: string | undefined;
  let taskId: string | undefined;
  try {
    git.createFile(
      "src/a.ts",
      "SRC_A_UNIQUE_LINE_ONE\nSRC_A_UNIQUE_LINE_TWO\nSRC_A_UNIQUE_LINE_THREE\n",
    );
    git.createFile(
      "test/a.ts",
      "TEST_A_UNIQUE_LINE_ONE\nTEST_A_UNIQUE_LINE_TWO\nTEST_A_UNIQUE_LINE_THREE\n",
    );
    git.createFile("src/old.ts", "OLD_PATH_UNIQUE\n");
    git.createFile("src/renamed.ts", "RENAMED_TARGET_UNIQUE\n");
    git.createFile("src/removed.ts", "REMOVED_TARGET_UNIQUE\n");
    git.createFile("src/result.txt", "only line\n");
    git.createFile("src/legacy.ts", "LEGACY_PATH_UNIQUE\n");
    git.stageAll();
    git.commit("add file tool fixtures");
    publishSeedCommit(git, fixture.remoteURL);
    repositoryId = (await apiClient.createRepository(seedData.workspaceId, fixture.localPath)).id;
    profileId = (await createStandardProfile(apiClient, `tool-file-journey-${Date.now()}`)).id;
    const startupReply = "File tools fixture initialized";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Tool file journey",
      profileId,
      {
        description: `e2e:message(${JSON.stringify(startupReply)})`,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("Missing task session");
    const workspace = await waitForWorkspacePath(apiClient, task.id, task.session_id);
    await waitForWorkspaceFile(apiClient, task.session_id, "src");
    await waitForWorkspaceFile(apiClient, task.session_id, "test");
    await waitForAgentMessage(apiClient, task.session_id, startupReply);
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "initial file tools prompt",
      60_000,
    );

    const srcA = path.join(workspace, "src/a.ts");
    const testA = path.join(workspace, "test/a.ts");
    const externalPath = "/external/workspace/with/a/very/long/path/that/wraps/on/phones/secret.ts";

    const readSeed = await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_read",
      content: "Read src/a.ts",
      newTurn: true,
      metadata: {
        status: "complete",
        tool_call_id: "read-a",
        normalized: {
          kind: "read_file",
          read_file: {
            file_path: srcA,
            offset: 2,
            limit: 2,
            output: {
              content: "SRC_A_UNIQUE_LINE_TWO\nSRC_A_UNIQUE_LINE_THREE",
              line_count: 2,
            },
          },
        },
      },
    });
    if (!readSeed.turnId) throw new Error("Missing seeded turn");
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_search",
      content: "Search needle_old",
      metadata: {
        status: "complete",
        tool_call_id: "search-grep",
        normalized: {
          kind: "code_search",
          code_search: {
            query: "needle_old",
            path: path.join(workspace, "src"),
            glob: "*.ts",
            output: { files: [srcA], file_count: 1 },
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_search",
      content: "Find **/*.test.ts",
      metadata: {
        status: "complete",
        tool_call_id: "search-glob",
        normalized: {
          kind: "code_search",
          code_search: {
            path: ".",
            glob: "**/*.test.ts",
            output: { files: [testA], file_count: 1 },
          },
        },
      },
    });
    const pendingEdit = await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Pending edit ...",
      metadata: {
        status: "running",
        tool_call_id: "edit-multi",
        normalized: { kind: "modify_file", modify_file: { file_path: "", mutations: [] } },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Write result.txt",
      metadata: {
        status: "complete",
        tool_call_id: "write-result",
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: path.join(workspace, "src/result.txt"),
            mutations: [
              {
                type: "replace",
                file_path: path.join(workspace, "src/result.txt"),
                content: "only line\n",
                line_count: 1,
              },
            ],
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Edit external",
      metadata: {
        status: "complete",
        tool_call_id: "edit-external",
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: externalPath,
            mutations: [
              {
                type: "patch",
                file_path: externalPath,
                diff: unifiedDiff("external/secret.ts", "external old", "external new"),
                additions: 1,
                deletions: 1,
              },
            ],
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Edit failed.ts",
      metadata: {
        status: "error",
        tool_call_id: "edit-failed",
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: path.join(workspace, "src/failed.ts"),
            error: "permission denied",
            mutations: [
              {
                type: "patch",
                file_path: path.join(workspace, "src/failed.ts"),
                additions: 2,
                deletions: 1,
              },
            ],
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Edit src/large.ts",
      metadata: {
        status: "complete",
        tool_call_id: "edit-large",
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: path.join(workspace, "src/large.ts"),
            omitted: true,
            mutations: [],
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Edit legacy.ts",
      metadata: {
        status: "complete",
        tool_call_id: "edit-legacy",
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: path.join(workspace, "src/legacy.ts"),
            mutations: [
              {
                type: "patch",
                diff: unifiedDiff("src/legacy.ts", "LEGACY_OLD", "LEGACY_NEW"),
                additions: 1,
                deletions: 1,
                start_line: 1,
              },
            ],
          },
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_edit",
      content: "Removed edit",
      metadata: {
        status: "complete",
        tool_call_id: "removed-call",
        payload_retention: {
          version: 1,
          removed_at: "2026-12-18T12:00:00Z",
          removed_fields: ["normalized.modify_file.mutations.0.diff"],
          removed_bytes: 128,
        },
        normalized: {
          kind: "modify_file",
          modify_file: {
            file_path: path.join(workspace, "src/removed-message.ts"),
            mutations: [
              {
                type: "patch",
                diff: unifiedDiff(
                  "src/removed-message.ts",
                  "REMOVED_BODY_SHOULD_NOT_RENDER",
                  "REMOVED_NEW_SHOULD_NOT_RENDER",
                ),
              },
            ],
          },
        },
      },
    });

    const startEdit = async () => {
      await apiClient.updateSessionMessage(pendingEdit.messageId, {
        content: "Pending edit ...",
        metadata: {
          status: "running",
          tool_call_id: "edit-multi",
          normalized: { kind: "modify_file", modify_file: { file_path: "", mutations: [] } },
        },
      });
    };

    const completeEdit = async () => {
      await apiClient.updateSessionMessage(pendingEdit.messageId, {
        content: "Edit files",
        metadata: {
          status: "complete",
          tool_call_id: "edit-multi",
          normalized: {
            kind: "modify_file",
            modify_file: {
              file_path: srcA,
              mutations: [
                {
                  type: "patch",
                  file_path: srcA,
                  diff: unifiedDiff("src/a.ts", "SRC_A_UNIQUE_LINE_ONE", "SRC_A_EDITED_LINE_ONE"),
                  additions: 1,
                  deletions: 1,
                  start_line: 1,
                },
                {
                  type: "patch",
                  file_path: testA,
                  diff: unifiedDiff(
                    "test/a.ts",
                    "TEST_A_UNIQUE_LINE_ONE",
                    "TEST_A_EDITED_LINE_ONE",
                  ),
                  additions: 1,
                  deletions: 1,
                  start_line: 1,
                },
                {
                  type: "rename",
                  file_path: path.join(workspace, "src/old.ts"),
                  new_path: path.join(workspace, "src/renamed.ts"),
                },
                {
                  type: "delete",
                  file_path: path.join(workspace, "src/removed.ts"),
                },
              ],
            },
          },
        },
      });
      if (readSeed.turnId) await apiClient.completeSessionTurn(readSeed.turnId);
    };

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await waitForActiveTaskSession(testPage, task.id, task.session_id);
    await run({
      session,
      workspace,
      taskId: task.id,
      sessionId: task.session_id,
      editMessageId: pendingEdit.messageId,
      startEdit,
      completeEdit,
    });
  } finally {
    if (taskId) await apiClient.deleteTask(taskId, { discardWorktreeChanges: true });
    if (repositoryId) await apiClient.deleteRepository(repositoryId);
    if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    fixture.cleanup();
  }
}

export async function captureFileToolEvidence(
  page: Page,
  name: string,
  target?: Locator,
): Promise<void> {
  const configuredDir = process.env.KANDEV_E2E_EVIDENCE_DIR?.trim();
  if (!configuredDir) return;
  const evidenceDir = path.resolve(configuredDir);
  fs.mkdirSync(evidenceDir, { recursive: true, mode: 0o700 });
  if (target) {
    await target.scrollIntoViewIfNeeded();
  }
  await page.screenshot({ path: path.join(evidenceDir, name) });
}

async function expandToolCallsGroup(
  chat: ReturnType<SessionPage["activeChat"]>,
  mobile: boolean,
): Promise<void> {
  const group = chat.getByTestId("activity-toggle");
  await expect(group).toHaveCount(1);
  await expect(group).toBeVisible();
  if ((await group.getAttribute("aria-expanded")) === "true") return;
  if (mobile) await group.tap();
  else await group.click();
  await expect(group).toHaveAttribute("aria-expanded", "true");
}

async function expectWrappedInsideChat(
  chat: ReturnType<SessionPage["activeChat"]>,
  text: string,
): Promise<void> {
  const label = chat.locator("span.wrap-anywhere").filter({ hasText: text }).first();
  await expect(label).toBeVisible();
  const fits = await label.evaluate((element) => {
    const range = document.createRange();
    range.selectNodeContents(element);
    const right = Math.max(...Array.from(range.getClientRects(), (rect) => rect.right));
    const chatRight =
      element.closest('[data-testid="session-chat"]')?.getBoundingClientRect().right ??
      window.innerWidth;
    return right <= chatRight + 1;
  });
  expect(fits).toBe(true);
}

export async function exerciseFileToolsJourney(
  page: Page,
  journey: FileToolsJourney,
  options: { prefix: "desktop" | "phone"; mobile: boolean },
) {
  const { session, workspace } = journey;
  const { prefix, mobile } = options;
  const externalPath = "/external/workspace/with/a/very/long/path/that/wraps/on/phones/secret.ts";
  const shot = (state: string, target?: Locator) =>
    captureFileToolEvidence(page, `${prefix}-${state}.png`, target);

  let chat = session.activeChat();
  await expandToolCallsGroup(chat, mobile);
  await journey.startEdit();
  await expect(chat.getByRole("button", { name: "src/a.ts", exact: true })).toBeVisible();
  await expect(chat.getByText(":2-3")).toBeVisible();
  await expect(chat.getByText('Search "needle_old"')).toBeVisible();
  await expect(chat.getByText("(*.ts)")).toBeVisible();
  await expect(chat.getByText("Find **/*.test.ts")).toBeVisible();
  await expect(chat.getByText("Pending edit ...")).toBeVisible();
  await expect(chat.getByText("running").first()).toBeVisible();
  if (mobile) await expectWrappedInsideChat(chat, externalPath);
  await shot("pending", chat.getByText("Pending edit ..."));

  await journey.completeEdit();
  await expect(chat.getByTestId("activity-toggle")).toHaveAttribute("aria-expanded", "true");
  await expect(chat.getByText("4 files")).toBeVisible();
  await expect(chat.getByText("Pending edit ...")).toHaveCount(0);
  await expect(chat.getByText("4 files")).toHaveCount(1);
  const expandFiles = async () => {
    const toggle = chat
      .locator(`[data-activity-entry="${journey.editMessageId}"]`)
      .getByRole("button", { name: /^(Show|Hide) details$/ })
      .first();
    await expect(toggle).toBeVisible();
    if ((await toggle.getAttribute("aria-expanded")) === "false") {
      if (mobile) await toggle.tap();
      else await toggle.click();
    }
    await expect(chat.getByText("Edit src/a.ts")).toBeVisible();
  };
  await expandFiles();
  await expect(chat.getByText("Edit test/a.ts")).toBeVisible();
  await expect(chat.getByText("Rename", { exact: true })).toBeVisible();
  await expect(chat.getByText("src/old.ts", { exact: true })).toBeVisible();
  await expect(chat.getByText("src/renamed.ts", { exact: true })).toBeVisible();
  await expect(chat.getByText("Delete src/removed.ts", { exact: true })).toBeVisible();
  await expect(chat.getByText("Write src/result.txt (1 line)")).toBeVisible();
  await expect(chat.getByText("Edit src/failed.ts")).toBeVisible();
  await expect(chat.getByText("permission denied")).toBeVisible();
  await expect(chat.getByText("Edit src/large.ts")).toBeVisible();
  await expect(chat.getByText("Details unavailable").first()).toBeVisible();
  await expect(chat.getByText("Edit src/legacy.ts")).toBeVisible();
  await expect(chat.getByText("+1").first()).toBeVisible();
  await expect(chat.getByText("-1").first()).toBeVisible();
  await shot("summary", chat.getByText("4 files"));
  if (mobile) {
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  }

  const rowFor = (pathSuffix: string) =>
    chat
      .locator(`[data-testid="tool-file-row"][data-file-path="${workspace}/${pathSuffix}"]`)
      .first();
  const srcRow = rowFor("src/a.ts");
  await srcRow.getByRole("button", { name: "Show details" }).click();
  await expect(srcRow.getByRole("button", { name: "Hide details" })).toBeVisible();
  await expect(srcRow).toContainText("SRC_A_EDITED_LINE_ONE");
  await shot("expanded", srcRow);
  const testRow = rowFor("test/a.ts");
  await testRow.getByRole("button", { name: "Show details" }).click();
  await expect(testRow).toContainText("TEST_A_EDITED_LINE_ONE");

  await expect(chat.getByText("failed", { exact: true })).toBeVisible();
  await shot("failed", chat.getByText("Edit src/failed.ts"));

  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  const copyExternal = chat.getByRole("button", { name: `Copy path: ${externalPath}` });
  await expect(copyExternal).toBeVisible();
  await expect(chat.getByRole("button", { name: `Open file: ${externalPath}` })).toHaveCount(0);
  if (mobile) await copyExternal.tap();
  else await copyExternal.click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(externalPath);

  const openTarget = async (
    label: string,
    expected: string,
    closeAfter: boolean,
    keyboard = false,
  ) => {
    const button = chat.getByRole("button", { name: `Open file: ${label}` });
    await expect(button).toBeVisible();
    if (mobile) {
      await button.tap();
      const viewer = page.getByTestId("mobile-file-viewer-panel");
      await expect(viewer).toBeVisible();
      await expect(viewer.locator(".cm-content, .monaco-editor .view-lines")).toContainText(
        expected,
      );
      if (closeAfter) {
        await viewer.getByRole("button", { name: "Close" }).click();
        await expect(viewer).toHaveCount(0);
        await expandToolCallsGroup(chat, mobile);
        await expandFiles();
      }
      return;
    }
    if (keyboard) {
      await button.focus();
      await page.keyboard.press("Enter");
    } else {
      await button.click();
    }
    const editor = page.locator(".monaco-editor:visible .view-lines").first();
    await expect(editor).toContainText(expected);
    if (closeAfter) {
      await page.keyboard.press("Escape");
      await session.clickSessionChatTab();
      await expect(chat).toBeVisible();
      await expandToolCallsGroup(chat, mobile);
    }
  };

  const writeToggle = chat
    .getByText("Write src/result.txt (1 line)")
    .locator("xpath=ancestor::div[@data-testid='expandable-row'][1]")
    .getByRole("button", { name: "Show details" });
  await expect(writeToggle).toHaveAttribute("aria-expanded", "false");
  await openTarget("src/result.txt", "only line", true);
  await expect(writeToggle).toHaveAttribute("aria-expanded", "false");
  await openTarget("src/a.ts", "SRC_A_UNIQUE_LINE_ONE", true);
  await openTarget("test/a.ts", "TEST_A_UNIQUE_LINE_ONE", true, !mobile);
  await openTarget("src/renamed.ts", "RENAMED_TARGET_UNIQUE", true);

  await page.reload();
  await session.waitForLoad();
  await waitForActiveTaskSession(page, journey.taskId, journey.sessionId);
  chat = session.activeChat();
  await expandToolCallsGroup(chat, mobile);
  await expect(chat.getByText("4 files")).toBeVisible();
  await expect(chat.getByText("Edit src/failed.ts")).toBeVisible();
  await expect(chat.getByText("failed", { exact: true })).toBeVisible();
  await expect(chat.getByText("Write src/result.txt (1 line)")).toBeVisible();
  await shot("reloaded", chat.getByText("4 files"));
  await expandFiles();
  await openTarget("src/a.ts", "SRC_A_UNIQUE_LINE_ONE", true);

  const removed = chat.getByTestId("tool-payload-removed");
  await expect(removed).toBeVisible();
  await expect(chat.getByText(/Tool details removed/)).toBeVisible();
  await expect(chat.getByText(/REMOVED_BODY_SHOULD_NOT_RENDER/)).toHaveCount(0);
  await expect(chat.getByText(/REMOVED_NEW_SHOULD_NOT_RENDER/)).toHaveCount(0);
  await expect(chat.getByText(/removed-message\.ts/)).toBeVisible();
  await shot("removed", removed);
}
