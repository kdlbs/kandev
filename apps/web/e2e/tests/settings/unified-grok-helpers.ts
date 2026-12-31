import { openRuntimeUpdates } from "../../helpers/agents-settings-menus";
import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp } from "../../helpers/causal-waits";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";

const CURSOR_SECRET = "synthetic-secret-do-not-copy";
const CURSOR_PROFILE_NAME = "Cursor work";
const GROK_PROFILE_NAME = "Grok migrated";

type FixtureHandle = {
  setUpdateMode: (mode: "fail" | "update_available" | "up_to_date") => void;
  isAuthenticated: () => boolean;
  readTurns: () => Array<{
    args: string[];
    model: string;
    mode: string;
    reasoningEffort: string;
    fast: string;
    text: string;
  }>;
  readTerminalLaunches: () => Array<{
    args: string[];
    cwd: string;
    hasConfigToml: boolean;
    hasLiteralSecret: boolean;
    mcpServers: Array<{ name: string; tools: string[]; error?: string }>;
  }>;
  release: () => Promise<void>;
  cleanup: () => void;
};

async function createGrokFixture(
  backend: BackendContext,
  options: { protocolMode?: "typed" | "legacy"; authenticated?: boolean } = {},
): Promise<FixtureHandle> {
  const root = fs.mkdtempSync(path.join(backend.tmpDir, "grok-fixture-"));
  const bin = path.join(root, "bin");
  fs.mkdirSync(bin);
  const source = fs.readFileSync(
    path.resolve(__dirname, "../../helpers/grok-acp-fixture.mjs"),
    "utf8",
  );
  const grokPath = path.join(bin, "grok");
  fs.writeFileSync(grokPath, `#!${process.execPath}\n${source}`, { mode: 0o755 });
  // Symlink `agent` to `grok` to prove deduplication keeps only one Grok entry.
  fs.symlinkSync(grokPath, path.join(bin, "agent"));
  fs.copyFileSync(grokPath, path.join(bin, "cursor-agent"));
  fs.chmodSync(path.join(bin, "cursor-agent"), 0o755);

  fs.writeFileSync(path.join(root, "update-check-mode"), "fail");
  fs.writeFileSync(path.join(root, "protocol-mode"), options.protocolMode ?? "typed");
  if (options.authenticated) {
    fs.writeFileSync(path.join(root, "authenticated"), "fixture-login");
  }

  const release = await backend.useEnv({
    KANDEV_E2E_MOCK: "false",
    KANDEV_MOCK_AGENT: "false",
    KANDEV_MOCK_PROVIDERS: "true",
    PATH: `${bin}${path.delimiter}${process.env.PATH}`,
  });

  const readJsonl = <T>(name: string): T[] => {
    const file = path.join(root, name);
    if (!fs.existsSync(file)) return [];
    return fs
      .readFileSync(file, "utf8")
      .trim()
      .split("\n")
      .filter(Boolean)
      .map((line) => JSON.parse(line) as T);
  };

  return {
    setUpdateMode: (mode) => fs.writeFileSync(path.join(root, "update-check-mode"), mode),
    isAuthenticated: () => fs.existsSync(path.join(root, "authenticated")),
    readTurns: () => readJsonl("turns.jsonl"),
    readTerminalLaunches: () => readJsonl("terminal-launches.jsonl"),
    release,
    cleanup: () => fs.rmSync(root, { recursive: true, force: true }),
  };
}

async function ensureAgent(api: ApiClient, name: string) {
  let { agents } = await api.listAgents();
  let agent = agents.find((item) => item.name === name);
  if (!agent) {
    const res = await api.rawRequest("POST", "/api/v1/agents", { name, profiles: [] });
    expect(res.ok, await res.text()).toBe(true);
    ({ agents } = await api.listAgents());
    agent = agents.find((item) => item.name === name);
  }
  expect(agent).toBeTruthy();
  return agent!;
}

async function expectNoHorizontalOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}

async function waitForGrokStatus(backend: BackendContext, expected: string) {
  await expect
    .poll(
      async () => {
        const res = await fetch(`${backend.baseUrl}/api/v1/agents/available`);
        const payload = (await res.json()) as {
          agents: Array<{ name: string; model_config: { status?: string } }>;
        };
        return payload.agents.find((a) => a.name === "grok-acp")?.model_config.status;
      },
      { timeout: 30_000 },
    )
    .toBe(expected);
}

async function checkDiscoveryAndUpdateRetry({
  page,
  isMobile,
  fixture,
  capture,
}: {
  page: Page;
  isMobile: boolean;
  fixture: FixtureHandle;
  capture: PrAssetCapture;
}) {
  const activate = (target: Locator) => (isMobile ? target.tap() : target.click());
  await page.goto("/settings/agents");
  const grokCard = page.getByTestId("agent-group-grok-acp");
  const cursorCard = page.getByTestId("agent-group-cursor-acp");
  await expect(grokCard).toHaveCount(1);
  await expect(cursorCard).toHaveCount(1);
  // A signed-out agent's profiles are collapsed by default, and the migration action lives in them.
  const cursorToggle = page.getByTestId("collapse-agent-cursor-acp");
  if ((await cursorToggle.getAttribute("aria-expanded")) === "false") await activate(cursorToggle);
  await expect(grokCard.getByTestId("agent-recommended-badge")).toHaveCount(0);
  await expect(cursorCard.getByTestId("agent-legacy-badge")).toBeVisible();
  await expect(page.getByTestId("agent-group-agent")).toHaveCount(0);

  const grokBox = await grokCard.boundingBox();
  const cursorBox = await cursorCard.boundingBox();
  expect(grokBox).not.toBeNull();
  expect(cursorBox).not.toBeNull();
  expect(grokBox!.y).toBeLessThan(cursorBox!.y);
  await expectNoHorizontalOverflow(page);
  await cursorCard.getByTestId("agent-legacy-badge").scrollIntoViewIfNeeded();
  await capture.screenshot("setup", {
    caption: "Grok above legacy Cursor with a single deduplicated entry",
  });

  await openRuntimeUpdates(page, { touch: isMobile });
  const overview = page.getByTestId(isMobile ? "runtime-manager-drawer" : "runtime-manager-dialog");
  await expect(overview).toBeVisible();
  const grokDetails = overview.getByTestId("runtime-details-grok-acp");
  if (!(await grokDetails.isVisible())) {
    const collapsedGroups = overview.locator("details:not([open]) > summary");
    const count = await collapsedGroups.count();
    for (let i = 0; i < count; i += 1) {
      await activate(collapsedGroups.nth(0));
      if (await grokDetails.isVisible()) break;
    }
  }
  await expect(grokDetails).toBeVisible();
  await activate(grokDetails);

  const guidance = page.getByTestId(
    isMobile ? "runtime-guidance-drawer-grok-acp" : "runtime-guidance-dialog-grok-acp",
  );
  await expect(guidance).toBeVisible();
  const retry = guidance.getByTestId("grok-update-retry");
  await expect(retry).toBeVisible();
  if (isMobile) expect((await retry.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await expectNoHorizontalOverflow(page);
  await capture.screenshot("error", {
    caption: "Unknown Grok update check offers manual Retry",
  });

  fixture.setUpdateMode("update_available");
  const retryResponse = waitForHttp(page, "POST", /\/api\/v1\/agent-update\/grok-acp\/retry$/);
  await activate(retry);
  await retryResponse;

  await expect(guidance.getByTestId("grok-update-guidance")).toContainText(
    "Update channel: unified",
  );
  await expect(guidance.getByTestId("grok-update-guidance")).toContainText("grok update");
  await expect(guidance).toContainText("2.0.30");
  await expect(guidance).toContainText("Version at last check: 2.0.25");
  await expect(guidance.getByTestId("grok-update-retry")).toHaveCount(0);
  await expectNoHorizontalOverflow(page);
  await capture.screenshot("recovered", {
    caption: "Retrying recovers unified Grok 2.0.25 and manual update guidance",
  });

  await activate(
    guidance
      .locator('[data-slot="dialog-footer"], [data-slot="drawer-footer"]')
      .getByRole("button", { name: "Close", exact: true }),
  );
  await expect(guidance).toBeHidden();
}

async function checkMigrationAndSignIn({
  page,
  backend,
  api,
  isMobile,
  fixture,
  capture,
  cursorProfileId,
}: {
  page: Page;
  backend: BackendContext;
  api: ApiClient;
  isMobile: boolean;
  fixture: FixtureHandle;
  capture: PrAssetCapture;
  cursorProfileId: string;
}) {
  const activate = (target: Locator) => (isMobile ? target.tap() : target.click());
  const beforeCancel = await api.listAgents();
  const grokIdsBefore = (
    beforeCancel.agents.find((a) => a.name === "grok-acp")?.profiles ?? []
  ).map((p) => p.id);
  const createBtn = page.getByTestId(`create-grok-profile-${cursorProfileId}`);
  await createBtn.scrollIntoViewIfNeeded();
  await expect(createBtn).toBeVisible();
  await activate(createBtn);

  await expect(page).toHaveURL(
    new RegExp(`/settings/agents/grok-acp\\?mode=create&from=${cursorProfileId}`),
  );
  const panel = page.getByTestId("grok-migration-panel");
  await expect(panel).toContainText(CURSOR_PROFILE_NAME);
  await expect(panel.getByTestId("grok-migration-omitted")).toContainText("--force");
  await expect(panel.getByTestId("grok-migration-omitted")).toContainText("Environment variables");
  await expect(panel).not.toContainText(CURSOR_SECRET);
  await expectNoHorizontalOverflow(page);
  await capture.screenshot("draft", {
    caption: "Migration draft lists omitted Cursor settings without copying secrets",
  });

  // Cancel must not create any Grok profile or alter the Cursor profile.
  const cancel = panel.getByTestId("grok-migration-cancel");
  if (isMobile) expect((await cancel.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await activate(cancel);
  await expect(page).toHaveURL(/\/settings\/agents$/);

  const afterCancel = await api.listAgents();
  const grokIdsAfter = (afterCancel.agents.find((a) => a.name === "grok-acp")?.profiles ?? []).map(
    (p) => p.id,
  );
  expect(grokIdsAfter).toEqual(grokIdsBefore);

  // Sign in via Grok's real device-auth login dialog.
  const authIcon = page.getByTestId("host-setup-sign-in-grok-acp");
  await expect(authIcon).toBeVisible({ timeout: 15_000 });
  await activate(authIcon);
  await expect.poll(() => fixture.isAuthenticated(), { timeout: 20_000 }).toBe(true);
  await activate(page.getByRole("button", { name: "Done", exact: true }));
  await waitForGrokStatus(backend, "ok");

  // Reopen the migration draft, confirm grok-4.5 matched and fast omitted, and save.
  await activate(page.getByTestId(`create-grok-profile-${cursorProfileId}`));
  const activePanel = page.getByTestId("grok-migration-panel");
  await expect(activePanel.getByTestId("grok-migration-omitted")).toContainText("fast", {
    timeout: 15_000,
  });
  await expect(activePanel).not.toContainText(CURSOR_SECRET);

  await page.getByTestId("profile-name-input").fill(GROK_PROFILE_NAME);
  const save = page.getByRole("button", { name: /^Save( profile| changes)?$/i }).first();
  await expect(save).toBeEnabled({ timeout: 10_000 });
  await activate(save);

  await expect
    .poll(
      async () => {
        const { agents } = await api.listAgents();
        return agents
          .find((a) => a.name === "grok-acp")
          ?.profiles.find((p) => p.name === GROK_PROFILE_NAME);
      },
      { timeout: 15_000 },
    )
    .toBeTruthy();

  const { agents } = await api.listAgents();
  const grokProfile = agents
    .find((a) => a.name === "grok-acp")!
    .profiles.find((p) => p.name === GROK_PROFILE_NAME)!;
  expect(grokProfile.id).not.toBe(cursorProfileId);
  expect(grokProfile.model).toBe("grok-4.5");
  expect(grokProfile.autoApprove).toBe(false);
  expect(grokProfile.cliPassthrough).toBe(false);
  expect(grokProfile.envVars ?? []).toHaveLength(0);
  expect((grokProfile.cliFlags ?? []).some((flag) => flag.flag === "--force" && flag.enabled)).toBe(
    false,
  );

  // Original Cursor profile must remain intact.
  const cursorProfile = await api.getAgentProfile(cursorProfileId);
  expect(cursorProfile.model).toBe("grok-4.5[effort=high,fast=true]");
  expect(cursorProfile.autoApprove).toBe(true);
  expect(cursorProfile.envVars?.some((env) => env.key === "CURSOR_SECRET_TOKEN")).toBe(true);

  await page.goto("/settings/agents");
  await page.reload();
  await expect(page.getByText(GROK_PROFILE_NAME, { exact: true })).toBeVisible();
  await expect(page.getByText(CURSOR_PROFILE_NAME, { exact: true })).toBeVisible();
  await page.getByText(CURSOR_PROFILE_NAME, { exact: true }).scrollIntoViewIfNeeded();
  await expectNoHorizontalOverflow(page);
  await capture.screenshot("saved", {
    caption: "Both the new Grok profile and original Cursor profile persist after reload",
  });

  return grokProfile.id;
}

async function checkUnavailableMigration(
  page: Page,
  api: ApiClient,
  capture: PrAssetCapture,
  cursorProfileId: string,
  isMobile: boolean,
): Promise<string> {
  const activate = (target: Locator) => (isMobile ? target.tap() : target.click());
  await activate(page.getByTestId(`create-grok-profile-${cursorProfileId}`));
  const panel = page.getByTestId("grok-migration-panel");
  await expect(panel.getByRole("alert")).toContainText("Choose a replacement model");
  const name = "Grok replacement";
  await page.getByTestId("profile-name-input").fill(name);
  const save = page.getByRole("button", { name: /^Save( profile| changes)?$/i }).first();
  await expect(save).toBeDisabled();
  const picker = page.getByTestId("profile-capabilities-model-row").getByRole("button").first();
  await picker.scrollIntoViewIfNeeded();
  await expect(picker).toContainText("Select a model");
  await expect(picker).not.toContainText("Grok 4.7");
  await expect(page.getByTestId("model-discovery-note")).toHaveCount(0);
  await expectNoHorizontalOverflow(page);
  await capture.screenshot("unavailable", {
    caption: "The draft requires a replacement for a model Grok does not offer",
  });

  await activate(picker);
  await activate(page.getByRole("option", { name: /Grok 4\.7/ }));
  await page.keyboard.press("Escape");
  await expect(picker).toContainText("Grok 4.7");
  await expect(save).toBeEnabled();
  await activate(save);

  let saved: { id: string; model: string } | undefined;
  await expect
    .poll(async () => {
      const { agents } = await api.listAgents();
      saved = agents.find((a) => a.name === "grok-acp")?.profiles.find((p) => p.name === name);
      return saved?.model;
    })
    .toBe("grok-4.7");
  await page.goto("/settings/agents");
  await expect(page.getByText(name, { exact: true })).toBeVisible();
  return saved!.id;
}

export async function exerciseUnifiedGrokJourney({
  page,
  backend,
  api,
  info,
  capture,
  seed,
}: {
  page: Page;
  backend: BackendContext;
  api: ApiClient;
  info: TestInfo;
  capture: PrAssetCapture;
  seed: SeedData;
}) {
  const isMobile = info.project.name === "mobile-chrome";
  const fixture = await createGrokFixture(backend);
  const createdTaskIds: string[] = [];
  const createdProfileIds: string[] = [];
  try {
    const cursorAgent = await ensureAgent(api, "cursor-acp");
    const cursorProfile = await api.createAgentProfile(cursorAgent.id, CURSOR_PROFILE_NAME, {
      model: "grok-4.5[effort=high,fast=true]",
      auto_approve: true,
      cli_flags: [{ description: "Run everything", flag: "--force", enabled: true }],
      env_vars: [{ key: "CURSOR_SECRET_TOKEN", value: CURSOR_SECRET }],
    });
    createdProfileIds.push(cursorProfile.id);

    await waitForGrokStatus(backend, "auth_required");
    await checkDiscoveryAndUpdateRetry({ page, isMobile, fixture, capture });

    const grokProfileId = await checkMigrationAndSignIn({
      page,
      backend,
      api,
      isMobile,
      fixture,
      capture,
      cursorProfileId: cursorProfile.id,
    });
    createdProfileIds.push(grokProfileId);
    const unavailableProfile = await api.createAgentProfile(cursorAgent.id, "Cursor custom model", {
      model: "cursor-only-model",
    });
    createdProfileIds.push(unavailableProfile.id);
    await page.reload();
    createdProfileIds.push(
      await checkUnavailableMigration(page, api, capture, unavailableProfile.id, isMobile),
    );

    // Chat turn and session reload history persistence.
    const chatTask = await api.createTaskWithAgent(
      seed.workspaceId,
      "Grok chat verification",
      grokProfileId,
      {
        description: "Reply with the active model and mode.",
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    createdTaskIds.push(chatTask.id);
    expect(chatTask.session_id).toBeTruthy();
    await waitForAgentMessage(api, chatTask.session_id!, "Grok fixture reply: grok-4.5", 30_000);
    await waitForSessionDone(
      api,
      chatTask.id,
      chatTask.session_id!,
      "Grok chat turn settles",
      30_000,
    );

    await page.goto(`/t/${chatTask.id}`);
    await expect(page.getByText("Grok fixture reply: grok-4.5").first()).toBeVisible({
      timeout: 15_000,
    });
    await page.reload();
    await expect(page.getByText("Grok fixture reply: grok-4.5").first()).toBeVisible({
      timeout: 15_000,
    });
    await expectNoHorizontalOverflow(page);
    await capture.screenshot("chat", {
      caption: "Grok chat reply persists across reload",
    });

    // Terminal passthrough launch with approval off then explicitly enabled.
    const grokAgent = await ensureAgent(api, "grok-acp");
    for (const alwaysApprove of [false, true]) {
      const termProfile = await api.createAgentProfile(
        grokAgent.id,
        `Grok terminal ${alwaysApprove ? "approved" : "safe"}`,
        {
          model: "grok-4.7",
          cli_passthrough: true,
          cli_flags: alwaysApprove
            ? [{ description: "Always approve", flag: "--always-approve", enabled: true }]
            : [],
        },
      );
      createdProfileIds.push(termProfile.id);
      const beforeCount = fixture.readTerminalLaunches().length;
      const termTask = await api.createTaskWithAgent(
        seed.workspaceId,
        `Grok terminal ${alwaysApprove ? "on" : "off"}`,
        termProfile.id,
        {
          description: "Inspect terminal launch flags.",
          workflow_id: seed.workflowId,
          workflow_step_id: seed.startStepId,
          repository_ids: [seed.repositoryId],
          executor_profile_id: seed.worktreeExecutorProfileId,
        },
      );
      createdTaskIds.push(termTask.id);
      await page.goto(`/t/${termTask.id}`);
      try {
        await expect
          .poll(() => fixture.readTerminalLaunches().length, { timeout: 30_000 })
          .toBeGreaterThan(beforeCount);
      } catch (err) {
        const logTail = fs.existsSync(backend.logPath)
          ? fs
              .readFileSync(backend.logPath, "utf8")
              .split("\n")
              .filter((line) => /grok|passthrough|worktree|unsafe|failed to start/i.test(line))
              .slice(-15)
              .join("\n")
          : "(no backend log)";
        throw new Error(`Terminal launch not recorded.\n${logTail}`, { cause: err });
      }
      const launch = fixture.readTerminalLaunches().at(-1)!;
      expect(launch.args).toContain("--model");
      expect(launch.args).toContain("grok-4.7");
      expect(launch.hasConfigToml).toBe(true);
      expect(launch.hasLiteralSecret).toBe(false);
      expect(
        launch.mcpServers.flatMap((server) => server.tools),
        JSON.stringify(launch.mcpServers),
      ).toContainEqual(expect.stringMatching(/_kandev$/));
      if (alwaysApprove) expect(launch.args).toContain("--always-approve");
      else expect(launch.args).not.toContain("--always-approve");
    }

    const terminal = page.getByTestId("passthrough-terminal");
    await expect(terminal).toBeVisible({ timeout: 15_000 });
    await expect(terminal.getByTestId("passthrough-loading")).toBeHidden({ timeout: 15_000 });
    await capture.screenshot("terminal", {
      caption: "Grok terminal session verifies model and explicit approval flag",
    });
  } finally {
    for (const id of createdTaskIds) {
      await api.deleteTask(id).catch(() => undefined);
    }
    for (const id of createdProfileIds) {
      await api.deleteAgentProfile(id, true).catch(() => undefined);
    }
    await fixture.release();
    fixture.cleanup();
  }
}

export async function exerciseGrokLegacyProtocol({
  page,
  backend,
  api,
  seed,
}: {
  page: Page;
  backend: BackendContext;
  api: ApiClient;
  seed: SeedData;
}) {
  const fixture = await createGrokFixture(backend, { protocolMode: "legacy", authenticated: true });
  const createdTaskIds: string[] = [];
  const createdProfileIds: string[] = [];
  try {
    await waitForGrokStatus(backend, "ok");
    const grokAgent = await ensureAgent(api, "grok-acp");
    const profile = await api.createAgentProfile(grokAgent.id, "Grok legacy protocol", {
      model: "grok-4.5",
      mode: "ask",
    });
    createdProfileIds.push(profile.id);
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Grok legacy protocol task",
      profile.id,
      {
        description: "Confirm legacy model and mode responses work.",
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    createdTaskIds.push(task.id);
    expect(task.session_id).toBeTruthy();
    await waitForAgentMessage(api, task.session_id!, "Grok fixture reply: grok-4.5 (ask)", 30_000);
    await waitForSessionDone(api, task.id, task.session_id!, "Legacy Grok turn settles", 30_000);
    await page.goto(`/t/${task.id}`);
    await expect(page.getByText("Grok fixture reply: grok-4.5 (ask)").first()).toBeVisible({
      timeout: 15_000,
    });
  } finally {
    for (const id of createdTaskIds) {
      await api.deleteTask(id).catch(() => undefined);
    }
    for (const id of createdProfileIds) {
      await api.deleteAgentProfile(id, true).catch(() => undefined);
    }
    await fixture.release();
    fixture.cleanup();
  }
}
