import fs from "node:fs";
import path from "node:path";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext, SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { SessionPage } from "../pages/session-page";
import { installPluginArchive } from "./plugin-fixture";
import { usageControl, waitForUsage } from "./usage-history";
import { injectLatency } from "./causal-waits";
import { withDatabase } from "./interrupted-prompt-recovery";

const USAGE_HISTORY_KEY = "features.usageHistory";
const SESSION_COST_ID = "kandev-session-cost";

async function shot(page: Page, testInfo: TestInfo, name: string) {
  const target = testInfo.outputPath(`${name}.png`);
  await page.screenshot({ path: target, fullPage: false, animations: "disabled" });
  const stable = process.env.KANDEV_USAGE_STARTUP_CAPTURE_DIR?.trim();
  if (stable) {
    fs.mkdirSync(stable, { recursive: true });
    fs.copyFileSync(target, path.join(stable, `${name}.png`));
  }
}

async function activate(locator: ReturnType<Page["locator"]>, touch: boolean) {
  if (touch) await locator.tap();
  else await locator.click();
}

export async function clearUsageHistoryOverride(api: ApiClient, backend: BackendContext) {
  const response = await api.rawRequest("PATCH", `/api/v1/runtime-flags/${USAGE_HISTORY_KEY}`, {
    override: null,
  });
  expect(response.status, await response.text()).toBe(200);
  expect(backend.baseUrl).toBeTruthy();
}

export async function setUsageHistoryInSettings(page: Page, enabled: boolean, touch: boolean) {
  await page.goto("/settings/system/feature-toggles");
  const settings = page.getByTestId("feature-toggles-settings");
  await expect(settings).toBeVisible({ timeout: 15_000 });
  const card = page.getByTestId("feature-toggle-features.usageHistory");
  const toggle = card.getByRole("switch", { name: "Toggle Usage history", exact: false });
  await expect(toggle).toBeEnabled();
  if ((await toggle.getAttribute("aria-checked")) !== String(enabled)) {
    await activate(toggle, touch);
  }
  await expect(toggle).toHaveAttribute("aria-checked", String(enabled));
  const save = page.getByRole("button", { name: "Save changes", exact: true });
  await expect(save).toBeEnabled();
  const responsePromise = page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      response.url().endsWith(`/api/v1/runtime-flags/${USAGE_HISTORY_KEY}`),
  );
  await activate(save, touch);
  const response = await responsePromise;
  expect(response.status(), await response.text()).toBe(200);
  await expect(page.getByText("Feature toggles saved").first()).toBeVisible({ timeout: 15_000 });
}

async function waitForTaskNativeUsage(page: Page, taskId: string, sessionId: string) {
  await expect
    .poll(
      async () => {
        const response = await page.request.get(
          `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage`,
        );
        if (!response.ok()) return null;
        const totals = (await response.json()) as {
          tokens_total?: number;
          event_count?: number;
        };
        return { tokens: totals.tokens_total, events: totals.event_count };
      },
      { timeout: 30_000, message: "Waiting for the real committed session usage projection" },
    )
    .toEqual({ tokens: 150, events: 1 });
}

async function createNativeUsageTask(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  title: string,
  touch: boolean,
) {
  const task = await api.createTaskWithAgent(seed.workspaceId, title, seed.agentProfileId, {
    description: "/e2e:simple-message",
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    repository_ids: [seed.repositoryId],
  });
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("startup usage scenario task has no session");
  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  if (touch) {
    await session.waitForDirectInput();
    await session.sendMessageViaButton("Reply briefly /with-usage");
  } else {
    await session.sendMessage("Reply briefly /with-usage");
  }
  await session.waitForChatIdle({ timeout: 30_000 });
  await waitForTaskNativeUsage(page, task.id, sessionId);
  return { taskId: task.id, sessionId, session };
}

async function openConversationUsage(page: Page, touch: boolean, taskId: string) {
  await page.goto(`/t/${taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  if (touch) {
    await page.getByTestId("app-nav-trigger").tap();
    const trigger = page.getByTestId("app-nav-sheet").getByTestId("conversation-usage-trigger");
    await expect(trigger).toBeVisible({ timeout: 15_000 });
    await trigger.tap();
    const drawer = page.getByTestId("conversation-usage-drawer");
    await expect(drawer).toBeVisible({ timeout: 15_000 });
    await expect(drawer.getByTestId("usage-turn-summary")).toContainText("150", {
      timeout: 15_000,
    });
    await expect(drawer).not.toContainText("Usage pending");
    return;
  }
  const trigger = page.getByTestId("chat-status-bar").getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.click();
  const popover = page.getByTestId("conversation-usage-popover");
  await expect(popover).toBeVisible({ timeout: 15_000 });
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("150", {
    timeout: 15_000,
  });
  await expect(popover).not.toContainText("Usage pending");
}

async function waitForWorkspaceProjectionReady(page: Page, workspaceId: string) {
  await expect
    .poll(
      async () => {
        const response = await page.request.get(
          `/api/v1/workspaces/${workspaceId}/stats/token-usage?range=all&group=task&timezone=UTC`,
        );
        if (!response.ok()) return false;
        const report = (await response.json()) as {
          projection_status?: string;
          projection_pending?: boolean;
          projection_generation?: string;
        };
        return (
          report.projection_status === "ready" &&
          !report.projection_pending &&
          Boolean(report.projection_generation)
        );
      },
      { timeout: 30_000, message: "Waiting for the rebuilt usage projection to publish" },
    )
    .toBe(true);
}

export async function exerciseNativeRestartScenario(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  backend: BackendContext;
  touch: boolean;
  testInfo: TestInfo;
}) {
  const { page, api, seed, backend, touch, testInfo } = options;
  const prefix = touch ? "phone" : "desktop";
  try {
    await clearUsageHistoryOverride(api, backend);
    await backend.restart();
    const { taskId } = await createNativeUsageTask(
      page,
      api,
      seed,
      touch ? "Phone restart native usage" : "Desktop restart native usage",
      touch,
    );
    await waitForUsage(page, seed.workspaceId, "150");
    await openConversationUsage(page, touch, taskId);
    await shot(page, testInfo, `${prefix}-conversation`);
    await page.goto(`/stats/token-usage?workspaceId=${seed.workspaceId}&range=all`);
    await expect(page.getByTestId("token-usage-summary")).toContainText("150", {
      timeout: 15_000,
    });
    await shot(page, testInfo, `${prefix}-stats`);

    await setUsageHistoryInSettings(page, false, touch);
    await shot(page, testInfo, `${prefix}-settings`);
    await backend.restart();
    const hidden = await page.request.get(
      `${backend.baseUrl}/api/v1/workspaces/${seed.workspaceId}/stats/token-usage`,
    );
    expect(hidden.status()).toBe(404);
    await openConversationUsage(page, touch, taskId);
    await shot(page, testInfo, `${prefix}-off`);
    await page.goto(`/stats/token-usage?workspaceId=${seed.workspaceId}`);
    await expect(page).toHaveURL(/\/stats(\?|$)/);
    await expect(page.getByRole("tab", { name: "Token Usage" })).toHaveCount(0);
    await shot(page, testInfo, `${prefix}-stats-off`);

    await setUsageHistoryInSettings(page, true, touch);
    await backend.restart();
    await waitForUsage(page, seed.workspaceId, "150");
    await openConversationUsage(page, touch, taskId);
    await page.goto(`/stats/token-usage?workspaceId=${seed.workspaceId}&range=all`);
    await expect(page.getByTestId("token-usage-summary")).toContainText("150", {
      timeout: 15_000,
    });
    await shot(page, testInfo, `${prefix}-stats-restored`);
  } finally {
    await clearUsageHistoryOverride(api, backend).catch(() => undefined);
    await backend.restart().catch(() => undefined);
  }
}

type CodexUsage = { inputTokens: number; cachedInputTokens: number; outputTokens: number };

async function createCodexFixture(
  backend: BackendContext,
  transcripts: Array<{ id: string; usage: CodexUsage }>,
) {
  const codexHome = path.join(backend.tmpDir, "codex-home");
  const configDir = path.join(backend.tmpDir, "tokscale-config");
  const cacheDir = path.join(backend.tmpDir, "tokscale-cache");
  for (const dir of [codexHome, configDir, cacheDir]) {
    fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  }
  fs.writeFileSync(
    path.join(configDir, "settings.json"),
    JSON.stringify({ scanner: { bucketTimezone: "UTC" } }),
    { mode: 0o600 },
  );
  fs.writeFileSync(
    path.join(configDir, "custom-pricing.json"),
    JSON.stringify({
      models: {
        "gpt-4o-mini": {
          input_cost_per_million_tokens: 10,
          output_cost_per_million_tokens: 20,
          cache_read_input_token_cost_per_million_tokens: 3,
        },
      },
    }),
    { mode: 0o600 },
  );
  const timestamp = new Date();
  for (const transcript of transcripts) {
    const iso = timestamp.toISOString();
    const day = iso.slice(0, 10);
    const directory = path.join(codexHome, "sessions", ...day.split("-"));
    fs.mkdirSync(directory, { recursive: true, mode: 0o700 });
    const filename = `rollout-${iso.slice(0, 19).replaceAll(":", "-")}-${transcript.id.toLowerCase()}.jsonl`;
    const records = [
      {
        timestamp: iso,
        type: "session_meta",
        payload: {
          id: transcript.id.toLowerCase(),
          source: "exec",
          originator: "codex_exec",
          model_provider: "openai",
        },
      },
      {
        timestamp: iso,
        type: "turn.completed",
        model: "gpt-4o-mini",
        usage: {
          input_tokens: transcript.usage.inputTokens,
          cached_input_tokens: transcript.usage.cachedInputTokens,
          output_tokens: transcript.usage.outputTokens,
        },
      },
    ];
    fs.writeFileSync(
      path.join(directory, filename),
      records.map((record) => `${JSON.stringify(record)}\n`).join(""),
      { mode: 0o600 },
    );
  }
  return {
    env: {
      CODEX_HOME: codexHome,
      TOKSCALE_CONFIG_DIR: configDir,
      TOKSCALE_CACHE_DIR: cacheDir,
      TOKSCALE_PRICING_CACHE_ONLY: "true",
      XDG_CACHE_HOME: cacheDir,
      TZ: "UTC",
    },
  };
}

function writeTokscaleFixture(backend: BackendContext, transcriptId: string) {
  const binDir = path.join(backend.tmpDir, "fake-bin");
  fs.mkdirSync(binDir, { recursive: true, mode: 0o700 });
  const scriptPath = path.join(binDir, "tokscale");
  const report = {
    entries: [
      {
        sessionId: transcriptId,
        model: "gpt-4o-mini",
        input: 1250,
        output: 370,
        cacheRead: 50,
        cacheWrite: 0,
        reasoning: 0,
        messageCount: 1,
        cost: 0.02,
      },
    ],
  };
  fs.writeFileSync(
    scriptPath,
    `#!/bin/sh\nset -eu\ncat <<'JSON'\n${JSON.stringify(report)}\nJSON\n`,
    { mode: 0o755 },
  );
  return binDir;
}

async function createScratchWorkspace(api: ApiClient, seed: SeedData, name: string) {
  const workspace = await api.createWorkspace(name);
  const workflow = await api.createWorkflow(workspace.id, `${name} workflow`, "simple");
  const stepsResponse = await api.rawRequest(
    "GET",
    `/api/v1/workflows/${workflow.id}/workflow/steps`,
  );
  expect(stepsResponse.status, await stepsResponse.clone().text()).toBe(200);
  const steps = (
    (await stepsResponse.json()) as {
      steps: Array<{ id: string; position: number; is_start_step: boolean }>;
    }
  ).steps;
  const ordered = steps.sort((left, right) => left.position - right.position);
  const start = ordered.find((step) => step.is_start_step) ?? ordered[0];
  if (!start) throw new Error(`No start step for scratch workspace ${name}`);
  const repository = await api.createRepository(workspace.id, seed.repositoryPath);
  return {
    workspaceId: workspace.id,
    workflowId: workflow.id,
    startStepId: start.id,
    repositoryId: repository.id,
  };
}

type SeededTranscriptTaskContext = {
  api: ApiClient;
  page: Page;
  seed: SeedData;
  backend: BackendContext;
};

async function createSeededTranscriptTask(
  { api, page, seed, backend }: SeededTranscriptTaskContext,
  title: string,
  transcriptId: string,
  adopt: boolean,
  target?: Pick<SeedData, "workspaceId" | "workflowId" | "startStepId" | "repositoryId">,
) {
  const workspaceId = target?.workspaceId ?? seed.workspaceId;
  const task = await api.createTaskWithAgent(workspaceId, title, seed.agentProfileId, {
    description: "/e2e:simple-message",
    workflow_id: target?.workflowId ?? seed.workflowId,
    workflow_step_id: target?.startStepId ?? seed.startStepId,
    repository_ids: [target?.repositoryId ?? seed.repositoryId],
    executor_profile_id: seed.worktreeExecutorProfileId,
  });
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error(`Prepared session was not created for ${title}`);
  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  withDatabase(backend.tmpDir, (db) => {
    const row = db.prepare("SELECT metadata FROM task_sessions WHERE id = ?").get(sessionId) as
      | { metadata?: string }
      | undefined;
    if (!row) throw new Error(`Prepared session ${sessionId} was not found`);
    let metadata: Record<string, unknown> = {};
    try {
      metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    } catch {
      metadata = {};
    }
    const acp =
      metadata.acp && typeof metadata.acp === "object"
        ? (metadata.acp as Record<string, unknown>)
        : {};
    acp.session_id = transcriptId;
    metadata.acp = acp;
    // The packaged reader checks the launch provider before opening a
    // transcript. This fixture explicitly binds its synthetic Codex source.
    db.prepare(
      "UPDATE task_sessions SET metadata = ?, agent_profile_snapshot = ? WHERE id = ?",
    ).run(
      JSON.stringify(metadata),
      JSON.stringify({ agent_name: "codex-acp", agent_display_name: "Codex" }),
      sessionId,
    );
  });
  if (adopt) {
    const adopted = await api.rawRequest(
      "POST",
      `/api/v1/e2e/usage-history/${workspaceId}/adopt-legacy-session`,
      { session_id: sessionId },
    );
    const adoptedText = await adopted.text();
    expect(adopted.status, adoptedText).toBe(200);
    expect(JSON.parse(adoptedText)).toMatchObject({
      status: "adopted",
      source_scope_status: "eligible",
    });
  }
  return { taskId: task.id, sessionId };
}
async function openSessionCost(page: Page, touch: boolean) {
  const trigger = page.locator("#session-cost-action");
  const more = page.getByRole("button", { name: "More actions", exact: true });
  for (let attempt = 0; attempt < 2; attempt += 1) {
    if (await trigger.isVisible().catch(() => false)) {
      await activate(trigger, touch);
      return;
    }
    const waitMs = attempt === 0 ? 15_000 : 30_000;
    if (touch) {
      const moreVisible = await more
        .waitFor({ state: "visible", timeout: waitMs })
        .then(() => true)
        .catch(() => false);
      if (moreVisible) {
        await activate(more, true);
        if (
          await trigger
            .waitFor({ state: "visible", timeout: 15_000 })
            .then(() => true)
            .catch(() => false)
        ) {
          await activate(trigger, touch);
          return;
        }
      }
    } else if (
      await trigger
        .waitFor({ state: "visible", timeout: waitMs })
        .then(() => true)
        .catch(() => false)
    ) {
      await activate(trigger, touch);
      return;
    }
    // A rare mobile reload can leave a blank document before hydration. Reload
    // once and wait for the app shell again instead of spending the test on an
    // empty body.
    if (attempt === 0) {
      await page.reload({ waitUntil: "domcontentloaded" });
    }
  }
  await expect(trigger).toBeVisible({ timeout: 30_000 });
  await activate(trigger, touch);
}

async function uniqueRefreshControl(page: Page) {
  const refresh = page.locator("#session-cost-refresh:visible");
  await expect(refresh).toHaveCount(1, { timeout: 15_000 });
  await expect(refresh).toBeVisible({ timeout: 15_000 });
  return refresh;
}

export function sessionCostPackagePath(): string | undefined {
  return (process.env.SESSION_COST_PACKAGE || process.env.KANDEV_E2E_SESSION_COST_PACKAGE)?.trim();
}

export async function exercisePluginRestartScenario(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  backend: BackendContext;
  touch: boolean;
  testInfo: TestInfo;
  packagePath: string;
}) {
  const { page, api, seed, backend, touch, testInfo, packagePath } = options;
  const prefix = touch ? "phone" : "desktop";
  const seedContext = { api, page, seed, backend };
  const liveTranscript = "11111111-1111-4111-8111-111111111111";
  const preparingTranscript = "22222222-2222-4222-8222-222222222222";
  const usage = { inputTokens: 1250, cachedInputTokens: 50, outputTokens: 370 };
  const codex = await createCodexFixture(backend, [
    { id: liveTranscript, usage },
    { id: preparingTranscript, usage },
  ]);
  const tokscaleFixture = writeTokscaleFixture(backend, liveTranscript);
  let releaseEnv: (() => Promise<void>) | undefined;
  try {
    await clearUsageHistoryOverride(api, backend);
    await installPluginArchive(page, path.resolve(packagePath), SESSION_COST_ID);
    const config = await api.rawRequest("PATCH", `/api/plugins/${SESSION_COST_ID}`, {
      config: {
        collect_statistics: true,
        collection_interval_minutes: 1,
      },
    });
    expect(config.status, await config.text()).toBe(200);
    const backendBin = path.resolve(__dirname, "../../../backend/bin");
    const env = {
      ...codex.env,
      PATH: [tokscaleFixture, path.join(backend.tmpDir, "bin"), backendBin, process.env.PATH || ""]
        .filter(Boolean)
        .join(path.delimiter),
    };
    releaseEnv = await backend.useEnv(env);
    await setUsageHistoryInSettings(page, false, touch);
    await backend.restart();
    const offTask = await createSeededTranscriptTask(
      seedContext,
      touch ? "Phone live cost while off" : "Desktop live cost while off",
      liveTranscript,
      false,
    );
    await page.goto(`/t/${offTask.taskId}`);
    await openSessionCost(page, touch);
    await expect(page.locator("body")).toContainText("Live estimate", { timeout: 20_000 });
    await expect(page.locator("body")).toContainText("$0.02", { timeout: 20_000 });
    await shot(page, testInfo, `${prefix}-live`);

    await setUsageHistoryInSettings(page, true, touch);
    await backend.restart();
    const scratch = await createScratchWorkspace(
      api,
      seed,
      touch ? "Phone preparing workspace" : "Desktop preparing workspace",
    );
    await usageControl(page, scratch.workspaceId, "pause");
    const preparingTask = await createSeededTranscriptTask(
      seedContext,
      touch ? "Phone preparing estimate" : "Desktop preparing estimate",
      preparingTranscript,
      true,
      scratch,
    );
    await page.goto(`/t/${preparingTask.taskId}`);
    await openSessionCost(page, touch);
    await expect(page.locator("body")).toContainText(/Saved usage is preparing\.|Saving…/, {
      timeout: 20_000,
    });
    await shot(page, testInfo, `${prefix}-preparing`);
    await expect(page.locator("body")).toContainText("Live estimate", { timeout: 20_000 });
    await expect(page.locator("body")).toContainText("$0.02", { timeout: 20_000 });
    await shot(page, testInfo, `${prefix}-estimate`);
    await usageControl(page, scratch.workspaceId, "release-reader");
    await usageControl(page, scratch.workspaceId, "resume");
    await waitForWorkspaceProjectionReady(page, scratch.workspaceId);
    await page.reload();
    await openSessionCost(page, touch);
    const refresh = await uniqueRefreshControl(page);
    await expect(refresh).toHaveAccessibleName("Refresh");
    await activate(refresh, touch);
    await expect(page.locator("body")).not.toContainText("Live estimate", { timeout: 30_000 });
    await expect(page.locator("body")).toContainText("$0.02", { timeout: 30_000 });
    await expect(page.locator("body")).not.toContainText("Saved usage is updating.", {
      timeout: 30_000,
    });
    await expect(refresh).toBeEnabled({ timeout: 30_000 });
    await shot(page, testInfo, `${prefix}-ready`);

    // Read the same installed plugin publication through the workflow API and
    // verify the task renders it through the ordinary full-breakdown entry.
    const usageResponse = await page.request.get(
      `/api/v1/tasks/${preparingTask.taskId}/usage/workflow`,
    );
    expect(usageResponse.ok()).toBe(true);
    const workflowUsage = await usageResponse.json();
    expect(workflowUsage.usage_source).toBe("selected");
    // Every turn of the session ran in one step, so the saved day belongs to it.
    const step = workflowUsage.steps.find(
      (entry: { key: string }) => entry.key === scratch.startStepId,
    );
    expect(step?.measure.usage.cost?.subcents).toBe(workflowUsage.totals.usage.cost?.subcents);
    expect(Number(workflowUsage.totals.usage.cost?.subcents)).toBeGreaterThan(0);
    await page.goto(`/t/${preparingTask.taskId}?panel=workflow-usage`);
    const workflowPanel = page.getByTestId(
      touch ? "workflow-usage-surface" : "workflow-usage-panel",
    );
    await expect(workflowPanel.getByTestId("workflow-usage-totals")).toContainText("$0.02");
    await expect(workflowPanel.locator(`[data-step-key="${scratch.startStepId}"]`)).toContainText(
      "$0.02",
    );
    await shot(page, testInfo, `${prefix}-workflow-saved`);
    if (touch) {
      await workflowPanel.getByRole("button", { name: "Back" }).tap();
    } else {
      const usageTab = page.locator(".dv-tab").filter({ hasText: /^Workflow usage$/ });
      await usageTab.hover();
      await usageTab.locator(".dv-default-tab-action").click();
    }
    await expect(workflowPanel).toBeHidden();

    await usageControl(page, scratch.workspaceId, "pause");
    await usageControl(page, scratch.workspaceId, "rebuild");
    await page.reload();
    await openSessionCost(page, touch);
    const actionRoute = "**/api/plugins/kandev-session-cost/actions/session-usage";
    await expect(page.locator("body")).toContainText(
      /Saved usage is updating\.|Updating cost\. Showing the previous result\.|Last saved.*Updating…/,
      {
        timeout: 20_000,
      },
    );
    await shot(page, testInfo, `${prefix}-updating`);
    await usageControl(page, scratch.workspaceId, "resume");
    await waitForWorkspaceProjectionReady(page, scratch.workspaceId);

    await page.route(actionRoute, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          found: false,
          acp_session_id: "",
          report_state: "failed",
          report_error: "saved_unavailable",
          error: "saved usage is temporarily unavailable",
          canonical_pending: false,
          projection_pending: false,
          cost_known: false,
          models: [],
        }),
      }),
    );
    await page.reload();
    await openSessionCost(page, touch);
    await expect(page.locator("body")).toContainText(
      "Saved usage is temporarily unavailable. Try again.",
      { timeout: 20_000 },
    );
    await expect(page.locator("body")).not.toContainText("Saved usage is preparing.");
    const failedRetry = await uniqueRefreshControl(page);
    await expect(failedRetry).toHaveAccessibleName("Retry");
    await shot(page, testInfo, `${prefix}-failed`);
    await page.unroute(actionRoute);
    await activate(failedRetry, touch);
    await expect(page.locator("body")).not.toContainText(
      "Saved usage is temporarily unavailable. Try again.",
      { timeout: 30_000 },
    );
    await expect(page.locator("body")).toContainText("$0.02", { timeout: 30_000 });
    await expect(await uniqueRefreshControl(page)).toHaveAccessibleName("Refresh");

    await page.route(actionRoute, async (route) => {
      await injectLatency(15_000, "exceed the Session Cost action request timeout");
      await route
        .fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            found: false,
            acp_session_id: "",
            report_state: "pending",
            cost_known: false,
            models: [],
          }),
        })
        .catch(() => undefined);
    });
    await page.reload();
    await openSessionCost(page, touch);
    await expect(page.locator("body")).toContainText("The session cost request took too long", {
      timeout: 25_000,
    });
    await shot(page, testInfo, `${prefix}-timeout`);
    await page.unroute(actionRoute);
    const retry = await uniqueRefreshControl(page);
    await expect(retry).toHaveAccessibleName("Retry");
    await activate(retry, touch);
    await expect(page.locator("body")).not.toContainText("The session cost request took too long", {
      timeout: 30_000,
    });
    await expect(page.locator("body")).not.toContainText("Live estimate", { timeout: 30_000 });
    await expect(page.locator("body")).toContainText("$0.02", { timeout: 30_000 });
    await expect(page.locator("body")).not.toContainText("Saved usage is updating.", {
      timeout: 30_000,
    });
    const recoveredRefresh = await uniqueRefreshControl(page);
    await expect(recoveredRefresh).toHaveAccessibleName("Refresh");
    await expect(recoveredRefresh).toBeEnabled({ timeout: 30_000 });
    await shot(page, testInfo, `${prefix}-recovered`);
  } finally {
    await page.request
      .post(`${backend.baseUrl}/api/v1/e2e/usage-history/${seed.workspaceId}/resume`)
      .catch(() => undefined);
    await api.rawRequest("DELETE", `/api/plugins/${SESSION_COST_ID}`).catch(() => undefined);
    await clearUsageHistoryOverride(api, backend).catch(() => undefined);
    if (releaseEnv) await releaseEnv().catch(() => undefined);
    await backend.restart().catch(() => undefined);
  }
}
