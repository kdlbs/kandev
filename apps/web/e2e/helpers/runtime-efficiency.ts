import type { ApiClient } from "./api-client";
import type { BackendContext } from "../fixtures/backend";
import { completedCheckpoints, seedRuntime, sampleRuntime } from "./runtime-sample";
import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures/test-base";
import { switchMobileTaskView } from "./mobile-task-views";
import { SessionPage } from "../pages/session-page";

async function visibility(page: Page, hidden: boolean) {
  await page.evaluate((hide) => {
    if (hide)
      Object.defineProperty(document, "visibilityState", { value: "hidden", configurable: true });
    else Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden);
}

export function registerRuntimeEfficiency() {
  test("restores focus, workspace changes and persisted prompts", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    isMobile,
  }) => {
    const output = process.env.RUNTIME_SAMPLE;
    const count = output ? Number(process.env.RUNTIME_TASKS) : 1;
    test.setTimeout(output ? 3600000 : 180000);
    if (output) await seedRuntime(backend);
    const create = (title: string) =>
      apiClient.createTask(seedData.workspaceId, title, {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
      });
    const task = await create("Runtime focus");
    const siblings = [];
    for (let i = 1; i < count; i++) {
      const other = await create("Runtime " + i);
      const page = await testPage.context().newPage();
      await page.goto("/t/" + other.id);
      const view = new SessionPage(page);
      await view.waitForLoad();
      await view.waitForChatIdle({ timeout: 45000 });
      if (i % 2) await visibility(page, true);
      else await page.close();
      siblings.push({ other, page });
    }
    const { id, session, current } = await exerciseFocus({
      testPage,
      apiClient,
      taskId: task.id,
      tmpDir: backend.tmpDir,
      assertUnfocus: !output,
      isMobile,
    });
    const sibling = output ? siblings.at(-1)?.other : await create("Disposable sibling");
    const removeSibling = async () => {
      if (!sibling) return;
      const tab = siblings.at(-1)?.page;
      if (tab && !tab.isClosed()) await tab.close();
      await apiClient.deleteTask(sibling.id);
    };
    await exerciseDelivery({
      id,
      session,
      current,
      testPage,
      apiClient,
      backend,
      output,
      removeSibling,
      taskId: task.id,
    });
  });
}

async function exerciseFocus({
  testPage,
  apiClient,
  taskId,
  tmpDir,
  assertUnfocus,
  isMobile,
}: {
  testPage: Page;
  apiClient: ApiClient;
  taskId: string;
  tmpDir: string;
  assertUnfocus: boolean;
  isMobile: boolean;
}) {
  const frames: { action: string; sessionId?: string }[] = [];
  testPage.on("websocket", (ws) => {
    ws.on("framesent", ({ payload }) => {
      const text = payload.toString();
      // Terminal sockets carry binary frames; only focus actions are JSON of interest.
      if (!/"action":"session\.(un)?focus"/.test(text)) return;
      const frame = JSON.parse(text);
      frames.push({ action: frame.action, sessionId: frame.payload?.session_id });
    });
  });
  await testPage.goto("/t/" + taskId);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 45000 });
  const current = async () => (await apiClient.listTaskSessions(taskId)).sessions[0];
  await expect
    .poll(async () => (await current())?.state, { timeout: 30000 })
    .toBe("WAITING_FOR_INPUT");
  const id = (await current()).id;
  const lastFocus = () => frames.filter((frame) => frame.sessionId === id).at(-1)?.action;
  await expect.poll(lastFocus).toBe("session.focus");
  const env = await apiClient.getTaskEnvironment(taskId);
  const dir = env?.repos?.[0]?.worktree_path ?? env?.worktree_path;
  if (!dir || !fs.realpathSync(dir).startsWith(fs.realpathSync(tmpDir) + path.sep))
    throw Error("Missing isolated worktree");
  await visibility(testPage, true);
  if (assertUnfocus) await expect.poll(lastFocus).toBe("session.unfocus");
  fs.writeFileSync(path.join(dir, "hidden-change.txt"), "hidden edit\n");
  await visibility(testPage, false);
  await expect.poll(lastFocus).toBe("session.focus");
  // Shorter than the 30 s background interval, which could mask a missed refresh.
  const recovery = { timeout: 10000 };
  if (isMobile) {
    await switchMobileTaskView(testPage, "Changes");
    const panel = testPage.getByTestId("mobile-changes-panel");
    await expect(panel.locator('[data-changes-file="hidden-change.txt"]')).toBeVisible(recovery);
    await switchMobileTaskView(testPage, "Chat");
  } else {
    await session.clickTab("Changes");
    await expect(session.changesFileRow("hidden-change.txt")).toBeVisible(recovery);
  }
  return { id, session, current };
}

async function exerciseDelivery({
  id,
  session,
  current,
  testPage,
  apiClient,
  backend,
  output,
  removeSibling,
  taskId,
}: Awaited<ReturnType<typeof exerciseFocus>> & {
  testPage: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  output: string | undefined;
  removeSibling: () => Promise<void>;
  taskId: string;
}) {
  const prompts: string[] = [];
  const persisted = async () =>
    (await apiClient.listSessionMessages(id)).messages
      .filter((m) => m.author_type === "user" && m.content.startsWith("runtime-check-"))
      .map((m) => m.content)
      .sort();
  const openMs: number[] = [],
    ackMs: number[] = [];
  const sample = output ? await sampleRuntime(backend) : undefined;
  try {
    for (let i = 0; i < (output && process.env.RUNTIME_SMOKE !== "1" ? 30 : 1); i++) {
      const start = performance.now();
      await testPage.goto("/t/" + taskId);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 45000 });
      openMs.push(performance.now() - start);
      const prompt = "runtime-check-" + String(i).padStart(3, "0");
      prompts.push(prompt);
      await Promise.all([
        apiClient.listAvailableAgents(),
        apiClient.listAvailableAgents(),
        (async () => {
          const sent = performance.now();
          await session.sendMessageViaButton(prompt);
          await Promise.all([
            i === 0 ? removeSibling() : undefined,
            (async () => {
              await expect.poll(persisted, { timeout: 30000 }).toEqual(prompts);
              ackMs.push(performance.now() - sent);
            })(),
          ]);
        })(),
      ]).then(([first, second]) => {
        expect(first.agents.length).toBeGreaterThan(0);
        expect(second.agents.length).toBeGreaterThan(0);
      });
      await expect
        .poll(() => completedCheckpoints(backend, id), {
          timeout: 45000,
          message: "completed checkpoints after " + prompt,
        })
        .toBe(prompts.length + 1);
      await expect
        .poll(async () => (await current()).state, { timeout: 30000 })
        .toBe("WAITING_FOR_INPUT");
    }
    const result = await sample?.finish(completedCheckpoints(backend, id));
    if (output) fs.copyFileSync(backend.logPath, output + ".log");
    await backend.restart();
    await testPage.reload();
    await session.waitForLoad();
    expect(await persisted()).toEqual(prompts);
    if (result && output) {
      fs.writeFileSync(output, JSON.stringify({ ...result, openMs, ackMs }), { flag: "wx" });
      // A smoke window is shorter than the idle backoff.
      if (process.env.RUNTIME_SMOKE !== "1") expect(result.idleRecords).toBeGreaterThan(0);
      expect(result.checkpointRecords).toBeGreaterThanOrEqual(prompts.length);
      expect(result.losses).toBe(0);
      expect(result.checkpoints).toBeGreaterThanOrEqual(prompts.length + 1);
    }
  } finally {
    sample?.stop();
    // Keep checkpoint timings from a failed run; the backend directory is disposable.
    if (output && !fs.existsSync(output + ".log"))
      fs.copyFileSync(backend.logPath, output + ".log");
  }
}
