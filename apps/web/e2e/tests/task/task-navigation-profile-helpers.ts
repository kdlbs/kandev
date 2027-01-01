import fs from "node:fs";
import path from "node:path";
import os from "node:os";
import { execFileSync } from "node:child_process";
import { expect, type Page, type CDPSession, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import type { CreateTaskResponse } from "../../../lib/types/http";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { dwell } from "../../helpers/causal-waits";
import { NavigationResponseGate } from "../../helpers/navigation-response-hold";
import { SessionPage } from "../../pages/session-page";
import {
  AVAILABLE,
  HELD,
  seedNavigationTasks,
  saveExpandedPaths,
  selectNavigationTask,
} from "./task-navigation-helpers";

export const PROFILE_FOLDERS = [
  AVAILABLE,
  HELD,
  ...Array.from({ length: 18 }, (_, i) => `profile-${String(i).padStart(2, "0")}`),
  `${HELD}/nested`,
];

export async function seedProfile(api: ApiClient, seed: SeedData, backend: BackendContext) {
  const git = new GitHelper(
    path.join(backend.tmpDir, "repos", "e2e-repo"),
    makeGitEnv(backend.tmpDir),
  );
  for (const folder of PROFILE_FOLDERS)
    for (let i = 0; i < 30; i++)
      git.createFile(
        `${folder}/entry-${String(i).padStart(3, "0")}.ts`,
        "export const before = true;\n",
      );
  git.stageAll();
  if (git.exec("git status --short").trim()) git.commit("seed navigation profile tree");
  for (let i = 0; i < 30; i++)
    await api.createTask(seed.workspaceId, `Profile background ${i}`, {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
    });
  return seedNavigationTasks(api, seed, backend, {
    executorProfileId: seed.worktreeExecutorProfileId,
  });
}

export async function prepareProfileTask(
  page: Page,
  api: ApiClient,
  task: CreateTaskResponse,
  backend: BackendContext,
  first: boolean,
) {
  if (first) await page.goto(`/t/${task.id}`);
  else await selectNavigationTask(page, task.title);
  await expect(page).toHaveURL(new RegExp(`/t/${task.id}$`));
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle();
  const environment = await api.getTaskEnvironment(task.id);
  const repoPath =
    environment?.repos?.[0]?.worktree_path ??
    environment?.worktree_path ??
    environment?.workspace_path;
  if (!repoPath?.startsWith(`${backend.tmpDir}${path.sep}`))
    throw new Error("profile fixture did not expose its owned worktree");
  const git = new GitHelper(repoPath, makeGitEnv(backend.tmpDir));
  git.stageAll();
  if (git.exec("git status --short").trim()) git.commit("profile mock baseline");
  for (let i = 0; i < 72; i++)
    git.modifyFile(
      `${PROFILE_FOLDERS[Math.floor(i / 30)]}/entry-${String(i % 30).padStart(3, "0")}.ts`,
      `export const changed = ${i};\n`,
    );
  const marker = `${AVAILABLE}/000-${task.title.replaceAll(" ", "-")}.txt`;
  git.createFile(marker, "navigation marker\n");
  await api.seedAgentMessages(task.session_id!, 200, `Profile conversation ${task.title}`);
  await session.clickTab("Changes");
  await expect(
    page.getByRole("button", { name: path.basename(marker), exact: true }),
  ).toBeVisible();
  await session.clickTab("Files");
  await expect(session.fileTreeNode(AVAILABLE)).toBeVisible();
  await saveExpandedPaths(page, task.session_id!, PROFILE_FOLDERS);
  return {
    task,
    marker,
    changedFiles: git.exec("git status --porcelain").trim().split("\n").length,
    messageCount: (await api.listSessionMessages(task.session_id!)).messages.length,
  };
}

export async function exposeDeliveryProfile(page: Page) {
  await page.addInitScript(() => {
    (window as Window & { __KANDEV_WS_PROFILE?: boolean }).__KANDEV_WS_PROFILE = true;
  });
}

export async function readDeliveryProfile(page: Page): Promise<unknown[] | null> {
  return page.evaluate(() => {
    const collector = (
      window as Window & {
        __kandevWsProfile?: { snapshot: () => unknown[] };
      }
    ).__kandevWsProfile;
    return collector?.snapshot() ?? null;
  });
}

export function summarizeDeliveryProfile(samples: unknown[] | null) {
  const stages: Record<string, number> = {};
  const outcomes: Record<string, number> = {};
  let missingSend = 0;
  for (const value of samples ?? []) {
    if (!value || typeof value !== "object") continue;
    const sample = value as { stage?: unknown; outcome?: unknown };
    if (typeof sample.stage === "string") stages[sample.stage] = (stages[sample.stage] ?? 0) + 1;
    if (typeof sample.outcome === "string")
      outcomes[sample.outcome] = (outcomes[sample.outcome] ?? 0) + 1;
    if (sample.outcome === "missing_send") missingSend++;
  }
  return { sampleCount: samples?.length ?? 0, stages, outcomes, missingSend };
}

async function markFirstVisibleCurrent(page: Page, requestId: string) {
  await page.evaluate((id) => {
    (
      window as Window & {
        __kandevWsProfile?: { markFirstVisibleCurrentMarker: (requestId?: string) => void };
      }
    ).__kandevWsProfile?.markFirstVisibleCurrentMarker(id);
  }, requestId);
}

async function deliveredRequest(
  gate: NavigationResponseGate,
  cursor: number,
  match: (request: NavigationResponseGate["requests"][number]) => boolean,
) {
  let found: NavigationResponseGate["requests"][number] | undefined;
  await expect
    .poll(
      () => {
        found = gate.requests
          .slice(cursor)
          .find((request) => request.deliveredAt !== undefined && match(request));
        return found !== undefined;
      },
      { timeout: 10_000 },
    )
    .toBe(true);
  if (!found) throw new Error("delivered request not found");
  return found;
}

export async function readAndResetDeliveryProfile(page: Page): Promise<unknown[]> {
  return page.evaluate(() => {
    const collector = (
      window as Window & {
        __kandevWsProfile?: { snapshot: () => unknown[]; reset: () => void };
      }
    ).__kandevWsProfile;
    if (!collector) return [];
    const samples = collector.snapshot();
    collector.reset();
    return samples;
  });
}

export async function readBackendDeliveryProfile(
  page: Page,
  backend: BackendContext,
): Promise<unknown[]> {
  const response = await page.request.get(`${backend.baseUrl}/debug/ws-delivery`);
  if (!response.ok()) return [];
  const body = (await response.json()) as { samples?: unknown[] };
  await page.request.post(`${backend.baseUrl}/debug/ws-delivery/reset`);
  return body.samples ?? [];
}

function profileCounts(requests: Array<{ action: string; payload: Record<string, unknown> }>) {
  const counts: Record<string, number> = {};
  const keys: Record<string, number> = {};
  for (const request of requests) {
    counts[request.action] = (counts[request.action] ?? 0) + 1;
    const key = JSON.stringify([request.action, request.payload]);
    keys[key] = (keys[key] ?? 0) + 1;
  }
  return { counts, keys };
}

/** One interactive queue read: select the task, wait for current history, mark it. */
export async function measureInteractiveSelection(
  page: Page,
  gate: NavigationResponseGate,
  item: Awaited<ReturnType<typeof prepareProfileTask>>,
) {
  const cursor = gate.requests.length;
  const start = performance.now();
  await selectNavigationTask(page, item.task.title);
  await expect(page).toHaveURL(new RegExp(`/t/${item.task.id}$`));
  const session = new SessionPage(page);
  await session.waitForChatIdle();
  const markerText = `Profile conversation ${item.task.title} 200`;
  await expect(page.getByText(markerText, { exact: true }).first()).toBeVisible({
    timeout: 10_000,
  });
  const sessionID = item.task.session_id!;
  const queue = await deliveredRequest(
    gate,
    cursor,
    (request) => request.action === "message.queue.get" && request.payload.session_id === sessionID,
  );
  await deliveredRequest(
    gate,
    cursor,
    (request) => request.action === "message.list" && request.payload.session_id === sessionID,
  );
  const visibleMs = performance.now() - start;
  await markFirstVisibleCurrent(page, queue.id);
  return {
    task: item.task.title,
    visibleMs,
    markerText,
    queueRequestId: queue.id,
    ...profileCounts(gate.requests.slice(cursor)),
  };
}

/** Optional reads are synthetic: no real PR or workspace data is created. */
export function optionalProfileRequests(
  item: Awaited<ReturnType<typeof prepareProfileTask>>,
  workspaceId: string,
) {
  const prPayload = {
    workspace_id: workspaceId,
    expected_host: "github.com",
    owner: "profile-owner",
    repo: "profile-repo",
    number: 1,
  };
  return [
    ...Array.from({ length: 7 }, (_, index) => ({
      action: "workspace.file.get",
      payload: {
        session_id: item.task.session_id,
        path: `${AVAILABLE}/entry-${String(index).padStart(3, "0")}.ts`,
      },
    })),
    { action: "github.pr_files.get", payload: prPayload },
    { action: "github.pr_commits.get", payload: prPayload },
    { action: "session.cumulative_diff", payload: { session_id: item.task.session_id } },
  ];
}

/** Send optional reads through the browser's real WebSocket client. */
export async function sendOptionalProfileReads(
  page: Page,
  item: Awaited<ReturnType<typeof prepareProfileTask>>,
  workspaceId: string,
) {
  const requests = optionalProfileRequests(item, workspaceId);
  const sent = await page.evaluate((batch) => {
    const client = (
      window as Window & {
        __KANDEV_E2E_WS__?: {
          request: (action: string, payload: Record<string, unknown>) => Promise<unknown>;
        } | null;
      }
    ).__KANDEV_E2E_WS__;
    if (!client) return 0;
    for (const request of batch) {
      void client.request(request.action, request.payload).catch(() => undefined);
    }
    return batch.length;
  }, requests);
  if (sent !== requests.length) throw new Error("browser WebSocket client is not exposed");
  return requests.map((request) => request.action);
}

export function startNotificationPulse(gate: NavigationResponseGate, intervalMs = 200) {
  let sequence = 0;
  const timer = setInterval(() => {
    sequence += 1;
    gate.syntheticNotification("session.message.updated", {
      session_id: "profile-running-conversation",
      task_id: "profile-running-conversation",
      message_id: `profile-pulse-${sequence}`,
    });
  }, intervalMs);
  return () => {
    clearInterval(timer);
    return sequence;
  };
}

export async function measureSelection(
  page: Page,
  gate: NavigationResponseGate,
  item: Awaited<ReturnType<typeof prepareProfileTask>>,
) {
  const cursor = gate.requests.length;
  const start = performance.now();
  await selectNavigationTask(page, item.task.title);
  await expect(page).toHaveURL(new RegExp(`/t/${item.task.id}$`));
  const selectedMs = performance.now() - start;
  const session = new SessionPage(page);
  await session.clickTab("Files");
  await expect(session.fileTreeNode(item.marker)).toBeVisible();
  await expect
    .poll(
      () =>
        gate.requests
          .slice(cursor)
          .some(
            (request) =>
              request.action === "workspace.tree.get" &&
              request.payload.session_id === item.task.session_id,
          ),
      { timeout: 10_000 },
    )
    .toBe(true);
  const usableDomMs = performance.now() - start;
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  const paintOpportunityMs = performance.now() - start;
  const deliveredFolders = () =>
    new Set(
      gate.requests
        .slice(cursor)
        .filter(
          (r) =>
            r.action === "workspace.tree.get" &&
            r.payload.session_id === item.task.session_id &&
            r.deliveredAt,
        )
        .map((r) => r.payload.path),
    );
  if (deliveredFolders().size === 0) {
    // A restored tree can answer from its cache without a new read. Force one
    // expansion so the sample still covers a real tree request.
    for (const folder of PROFILE_FOLDERS.slice(0, 2)) {
      const node = session.fileTreeNode(folder);
      if (await node.isVisible().catch(() => false))
        await node.click({ timeout: 2_000 }).catch(() => undefined);
    }
  }
  await expect.poll(() => deliveredFolders().size, { timeout: 10_000 }).toBeGreaterThan(0);
  const restoredMs = performance.now() - start;
  const counts: Record<string, number> = {};
  const keys: Record<string, number> = {};
  for (const r of gate.requests.slice(cursor)) {
    counts[r.action] = (counts[r.action] ?? 0) + 1;
    const key = JSON.stringify([r.action, r.payload]);
    keys[key] = (keys[key] ?? 0) + 1;
  }
  return {
    task: item.task.title,
    selectedMs,
    usableDomMs,
    paintOpportunityMs,
    restoredMs,
    deliveredFolders: [...deliveredFolders()],
    counts,
    keys,
  };
}

export async function sampleMemory(
  page: Page,
  cdp: CDPSession,
  backend: BackendContext,
  info: TestInfo,
  name: string,
) {
  await cdp.send("HeapProfiler.collectGarbage");
  const browser = await cdp.send("Runtime.getHeapUsage");
  const heap = await page.request.get(`${backend.baseUrl}/debug/pprof/heap?gc=1`);
  if (heap.ok() && !heap.headers()["content-type"]?.includes("text/html"))
    await saveProfileArtifact(info, `${name}-go-heap`, await heap.body(), "pb.gz");
  const vars = await page.request.get(`${backend.baseUrl}/debug/vars`);
  const go =
    vars.ok() && vars.headers()["content-type"]?.includes("application/json")
      ? (await vars.json()).memstats
      : { available: false, status: vars.status(), contentType: vars.headers()["content-type"] };
  const pid = backend.pid();
  const status =
    pid && fs.existsSync(`/proc/${pid}/status`)
      ? fs.readFileSync(`/proc/${pid}/status`, "utf8")
      : "";
  return {
    browser,
    go,
    heapStatus: heap.status(),
    heapContentType: heap.headers()["content-type"],
    rssKiB: Number(status.match(/^VmRSS:\s+(\d+)/m)?.[1] ?? 0),
  };
}

export function profileMachine() {
  return {
    revision: execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim(),
    cpu: os.cpus()[0]?.model,
    cores: os.cpus().length,
    load: os.loadavg(),
    totalMemory: os.totalmem(),
    freeMemory: os.freemem(),
    platform: `${os.platform()} ${os.release()}`,
  };
}

export async function saveProfileArtifact(
  info: TestInfo,
  name: string,
  body: string | Buffer,
  extension = "json",
) {
  const directory = path.resolve(
    __dirname,
    "../../../../../.kandev/diagnostics/navigation-profile",
  );
  fs.mkdirSync(directory, { recursive: true });
  const filename = `${info.title.replace(/[^a-zA-Z0-9]/g, "-")}-${name}.${extension}`;
  const destination = path.join(directory, filename);
  fs.writeFileSync(destination, body);
  await info.attach(name, { path: destination });
}

/**
 * Control sample: hold the selected session's latest-history reply, verify the
 * session-specific marker stays hidden while it is held, then release and
 * measure recovery. This proves the held stage delays this sample.
 */
export async function measureHeldSelection(
  page: Page,
  gate: NavigationResponseGate,
  item: Awaited<ReturnType<typeof prepareProfileTask>>,
) {
  const sessionID = item.task.session_id!;
  const markerText = `Profile conversation ${item.task.title} 200`;
  const marker = page.getByText(markerText, { exact: true }).first();
  // Clear the cached transcript so the held latest-history reply is the only
  // source that can reveal the marker. Otherwise the cached content proves
  // nothing about the held stage.
  await page.evaluate((id) => {
    const store = (
      window as Window & {
        __KANDEV_E2E_STORE__: {
          setState: (updater: (state: Record<string, unknown>) => Record<string, unknown>) => void;
        };
      }
    ).__KANDEV_E2E_STORE__;
    store.setState((state) => {
      const messages = state.messages as {
        bySession: Record<string, unknown>;
        metaBySession: Record<string, unknown>;
      };
      return {
        ...state,
        messages: {
          ...messages,
          bySession: { ...messages.bySession, [id]: [] },
          metaBySession: { ...messages.metaBySession, [id]: undefined },
        },
      };
    });
  }, sessionID);
  gate.hold(
    (request) => request.action === "message.list" && request.payload.session_id === sessionID,
  );
  const start = performance.now();
  await selectNavigationTask(page, item.task.title);
  await expect(page).toHaveURL(new RegExp(`/t/${item.task.id}$`));
  await dwell(
    page,
    250,
    "negative-assertion",
    "a held message.list reply is expected to keep the latest marker off screen",
  );
  const held = gate.heldCount();
  const hiddenWhileHeld = !(await marker.isVisible().catch(() => false));
  const releaseAt = performance.now();
  gate.release();
  await expect(marker).toBeVisible({ timeout: 10_000 });
  return {
    task: item.task.title,
    held,
    hiddenWhileHeld,
    heldMs: releaseAt - start,
    recoveryMs: performance.now() - releaseAt,
  };
}
