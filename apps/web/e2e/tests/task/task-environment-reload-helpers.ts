import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";
import {
  waitForAgentMessage,
  waitForSessionDone,
  waitForWorkspacePath,
} from "../../helpers/session";

export const RELOAD_KEYS = {
  rotated: "E2E_RELOAD_ROTATED",
  removed: "E2E_RELOAD_REMOVED",
} as const;

const VALUES = {
  rotatedBefore: "E2E_RELOAD_ROTATED_BEFORE_SENTINEL",
  rotatedAfter: "E2E_RELOAD_ROTATED_AFTER_SENTINEL",
  removed: "E2E_RELOAD_REMOVED_SENTINEL",
} as const;

const HISTORY_MARK = "before-reload";
const UNTRACKED_FILE = "reload-untracked.txt";
const MODIFIED_FILE = "reload-modified.txt";
const HEARTBEAT_FILE = ".reload-heartbeat";

export type ReloadFixture = {
  baselineBindings: Array<{ key: string; secret_id: string }>;
  secretIds: string[];
  agentProfileIds: string[];
  taskIds: string[];
  rotatedSecretId?: string;
};

export type ReloadTask = {
  taskId: string;
  sessionId: string;
  workspacePath: string;
};

export function newReloadFixture(): ReloadFixture {
  return { baselineBindings: [], secretIds: [], agentProfileIds: [], taskIds: [] };
}

function digest(value: string): string {
  return createHash("sha256").update(value).digest("hex").slice(0, 12);
}

/** The mock agent's env-probe line for the given rotated value with the removed key absent. */
export function reloadedProbeText(): string {
  return `env-probe ${RELOAD_KEYS.rotated} sha256:${digest(VALUES.rotatedAfter)}; ${RELOAD_KEYS.removed} missing`;
}

function initialProbeText(): string {
  return `env-probe ${RELOAD_KEYS.rotated} sha256:${digest(VALUES.rotatedBefore)}; ${RELOAD_KEYS.removed} sha256:${digest(VALUES.removed)}`;
}

export const PROBE_PROMPT = `/e2e:env-probe ${RELOAD_KEYS.rotated} ${RELOAD_KEYS.removed}`;

/** A shell line that prints a tagged digest, never a value, for the terminal checks. */
export function terminalProbe(tag: string): string {
  return `printf 'term-${tag} rotated=%s removed=%s\\n' "$(printf %s "$E2E_RELOAD_ROTATED" | sha256sum | cut -c1-12)" "\${E2E_RELOAD_REMOVED+set}"`;
}

export function terminalProbeText(tag: string, stage: "before" | "after"): string {
  return stage === "before"
    ? `term-${tag} rotated=${digest(VALUES.rotatedBefore)} removed=set`
    : `term-${tag} rotated=${digest(VALUES.rotatedAfter)} removed=`;
}

/** Binds a rotating and a removable workspace secret to the seed repository. */
export async function bindReloadSecrets(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: ReloadFixture,
): Promise<void> {
  fixture.baselineBindings =
    (await apiClient.getRepository(seedData.repositoryId)).secret_bindings ?? [];
  const options = { scope: "workspace" as const, workspaceId: seedData.workspaceId };
  const rotated = await apiClient.createSecret(`${title} rotated`, VALUES.rotatedBefore, options);
  const removed = await apiClient.createSecret(`${title} removed`, VALUES.removed, options);
  fixture.secretIds.push(rotated.id, removed.id);
  fixture.rotatedSecretId = rotated.id;
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: [
      ...fixture.baselineBindings,
      { key: RELOAD_KEYS.rotated, secret_id: rotated.id },
      { key: RELOAD_KEYS.removed, secret_id: removed.id },
    ],
  });
}

/** A mock-agent profile whose provider cannot restore a conversation. */
export async function createNoRestoreProfile(
  apiClient: ApiClient,
  title: string,
  fixture: ReloadFixture,
): Promise<string> {
  const { agents } = await apiClient.listAgents();
  const mockAgent = agents.find((agent) => agent.name === "mock-agent");
  if (!mockAgent) throw new Error("mock-agent was not found");
  const profile = await apiClient.createAgentProfile(mockAgent.id, `${title} no restore`, {
    model: "mock-fast",
    auto_approve: true,
    cli_passthrough: false,
    env_vars: [{ key: "E2E_MOCK_AGENT_NO_SESSION_LOAD", value: "true" }],
  });
  fixture.agentProfileIds.push(profile.id);
  return profile.id;
}

/** Starts a worktree task that records a history marker and reports its environment. */
export async function startReloadTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: ReloadFixture,
  agentProfileId = seedData.agentProfileId,
): Promise<ReloadTask> {
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, agentProfileId, {
    description: `/e2e:history-mark ${HISTORY_MARK}`,
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
    executor_profile_id: seedData.worktreeExecutorProfileId,
  });
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  fixture.taskIds.push(task.id);
  await waitForSessionDone(apiClient, task.id, task.session_id, "history mark turn", 60_000);
  await promptAndWait(apiClient, task.id, task.session_id, PROBE_PROMPT, initialProbeText());
  const workspacePath = await waitForWorkspacePath(apiClient, task.id, task.session_id);
  return { taskId: task.id, sessionId: task.session_id, workspacePath };
}

export async function promptAndWait(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
  prompt: string,
  expected: string,
): Promise<void> {
  await apiClient.addUserMessage(taskId, sessionId, prompt);
  await waitForAgentMessage(apiClient, sessionId, expected);
  await waitForSessionDone(apiClient, taskId, sessionId, `turn for ${prompt}`, 60_000);
}

/** Rotates one bound secret and removes the other binding. */
export async function changeReloadInputs(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: ReloadFixture,
): Promise<void> {
  if (!fixture.rotatedSecretId) throw new Error("reload secrets were not bound");
  await apiClient.updateSecretValue(
    fixture.rotatedSecretId,
    VALUES.rotatedAfter,
    seedData.workspaceId,
  );
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: [
      ...fixture.baselineBindings,
      { key: RELOAD_KEYS.rotated, secret_id: fixture.rotatedSecretId },
    ],
  });
}

export async function cleanupReloadFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: ReloadFixture,
): Promise<void> {
  for (const taskId of fixture.taskIds) {
    await apiClient.deleteTask(taskId, { discardWorktreeChanges: true });
  }
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: fixture.baselineBindings,
  });
  for (const profileId of fixture.agentProfileIds) {
    await apiClient.deleteAgentProfile(profileId, true);
  }
  for (const secretId of fixture.secretIds) {
    await apiClient.deleteSecretIfPresent(secretId, seedData.workspaceId);
  }
}

export type WorkspaceSnapshot = {
  branch: string;
  head: string;
  untracked: string;
  modified: string;
};

function git(workspacePath: string, tmpDir: string, args: string[]): string {
  return execFileSync("git", args, {
    cwd: workspacePath,
    env: makeGitEnv(tmpDir),
    encoding: "utf8",
  }).trim();
}

/** Leaves an unpushed commit, a modified tracked file, and an untracked file. */
export function prepareWorkspaceWork(workspacePath: string, tmpDir: string): WorkspaceSnapshot {
  fs.writeFileSync(path.join(workspacePath, MODIFIED_FILE), "committed\n");
  git(workspacePath, tmpDir, ["add", MODIFIED_FILE]);
  git(workspacePath, tmpDir, ["commit", "-m", "reload fixture commit"]);
  fs.writeFileSync(path.join(workspacePath, MODIFIED_FILE), "committed\nmodified\n");
  fs.writeFileSync(path.join(workspacePath, UNTRACKED_FILE), "untracked\n");
  return readWorkspace(workspacePath, tmpDir);
}

export function readWorkspace(workspacePath: string, tmpDir: string): WorkspaceSnapshot {
  return {
    branch: git(workspacePath, tmpDir, ["rev-parse", "--abbrev-ref", "HEAD"]),
    head: git(workspacePath, tmpDir, ["rev-parse", "HEAD"]),
    untracked: fs.readFileSync(path.join(workspacePath, UNTRACKED_FILE), "utf8"),
    modified: fs.readFileSync(path.join(workspacePath, MODIFIED_FILE), "utf8"),
  };
}

/** A background loop in the open terminal stands in for a running dev process. */
export const HEARTBEAT_COMMAND = `(while true; do date +%s%N > ${HEARTBEAT_FILE}; sleep 0.2; done) &`;

export function heartbeat(workspacePath: string): string {
  const file = path.join(workspacePath, HEARTBEAT_FILE);
  return fs.existsSync(file) ? fs.readFileSync(file, "utf8").trim() : "";
}

export async function expectHeartbeatAdvances(workspacePath: string): Promise<void> {
  const first = heartbeat(workspacePath);
  await expect
    .poll(() => heartbeat(workspacePath), {
      timeout: 10_000,
      message: "background terminal process keeps running",
    })
    .not.toBe(first);
}

/** Reads one terminal pane's buffer when several terminals are visible. */
export async function terminalPanelBuffer(panel: Locator): Promise<string> {
  return panel.evaluate((element) => {
    type Container = HTMLElement & { __xtermReadBuffer?: () => string };
    const container = element.querySelector(".xterm")?.parentElement as Container | null;
    return container?.__xtermReadBuffer?.() ?? "";
  });
}

/** Types into one terminal pane after its shell prints a prompt. */
export async function typeInTerminalPanel(page: Page, panel: Locator, command: string) {
  await expect
    .poll(async () => (await terminalPanelBuffer(panel)).trim().length, { timeout: 30_000 })
    .toBeGreaterThan(0);
  const xterm = panel.locator(".xterm");
  await xterm.click();
  await expect(xterm.locator(".xterm-helper-textarea")).toBeFocused();
  await page.keyboard.type(command, { delay: 5 });
  await page.keyboard.press("Enter");
}

/** Measures a phone action: 44px touch target and the full notice width. */
export async function expectTouchAction(action: Locator, notice: Locator): Promise<void> {
  const box = await action.boundingBox();
  const noticeBox = await notice.boundingBox();
  if (!box || !noticeBox) throw new Error("reload action has no layout box");
  expect(box.height).toBeGreaterThanOrEqual(44);
  expect(box.width).toBeGreaterThanOrEqual(noticeBox.width * 0.8);
}

/** Saves a screenshot with terminal buffers masked. */
export async function captureReloadSurface(
  page: Page,
  surface: string,
  observation: string,
): Promise<void> {
  const configuredDir = process.env.KANDEV_E2E_EVIDENCE_DIR?.trim();
  if (!configuredDir) return;
  const evidenceDir = path.resolve(configuredDir);
  fs.mkdirSync(evidenceDir, { recursive: true, mode: 0o700 });
  const capture = path.join(evidenceDir, `${surface.replace("/", "-")}.png`);
  await page.screenshot({
    path: capture,
    animations: "disabled",
    mask: [page.locator(".xterm")],
  });
  fs.chmodSync(capture, 0o600);
  const log = path.join(evidenceDir, "environment-reload.ndjson");
  const record = { surface, observation, capture: path.basename(capture) };
  fs.appendFileSync(log, `${JSON.stringify(record)}\n`, { mode: 0o600 });
}

/** Answers the first reload request with a refusal, then lets later requests through. */
export async function refuseFirstReload(page: Page, code: string, key: string): Promise<void> {
  let refused = false;
  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message !== "string" || refused) {
        server.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        const frame = parseFrame(part);
        if (frame?.type !== "request" || frame.action !== "session.reload_environment") {
          if (part) forwarded.push(part);
          continue;
        }
        refused = true;
        socket.send(
          JSON.stringify({
            id: frame.id,
            type: "error",
            action: frame.action,
            payload: { code: "CONFLICT", message: "reload refused", details: { code, key } },
            timestamp: new Date().toISOString(),
          }),
        );
      }
      if (forwarded.length > 0) server.send(forwarded.join("\n"));
    });
    server.onMessage((message) => socket.send(message));
  });
}

function parseFrame(part: string): { id?: string; type?: string; action?: string } | null {
  if (!part) return null;
  try {
    return JSON.parse(part) as { id?: string; type?: string; action?: string };
  } catch {
    return null;
  }
}
