import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { closeModelConfigSheetIfOpen } from "../../helpers/model-config-sheet";
import {
  openTaskSession,
  waitForSessionDone,
  waitForSessionState,
  waitForWorkspacePath,
} from "../../helpers/session";
import { readModelSelectionWarnings } from "../session/model-mismatch-warning-helpers";

const id = "zcode-acp";
const probePath = /\/api\/v1\/agent-models\/zcode-acp\/probe$/;
const target = "account:zai-individual-coding-plan\\GLM-5.3";
const flash = target + "-Flash";
const label = "Z.ai › GLM-5.3";
const catalog = [
  "GLM-5.3-Flash",
  "BigModel › GLM-5.3",
  label,
  "GLM-5.4",
  "Local › editor/sample-v1",
  "Local › editor/sample-v2",
];

type Setup = {
  api: ApiClient;
  backend: BackendContext;
  seed: SeedData;
  page: Page;
  info: TestInfo;
};

export async function exerciseZCodeProfile(setup: Setup) {
  const { api, backend, page, info } = setup;
  watchWs(page);
  const existing = (await api.listAgents()).agents.find((a) => a.name === id);
  const root = fs.mkdtempSync(path.join(backend.tmpDir, "zcode-"));
  const bin = path.join(root, "bin");
  fs.mkdirSync(bin);
  fs.writeFileSync(path.join(root, "package.json"), JSON.stringify({ type: "module" }));
  const source = fs.readFileSync(
    path.resolve(__dirname, "../../helpers/zcode-acp-fixture.mjs"),
    "utf8",
  );
  for (const name of ["zcode", "npx"]) {
    fs.writeFileSync(path.join(bin, name), `#!${process.execPath}\n${source}`, { mode: 0o755 });
  }
  const scenario = (name: string) => fs.writeFileSync(path.join(root, "scenario"), name);
  scenario("initial");
  const release = await backend.useEnv({
    KANDEV_E2E_MOCK: "false",
    KANDEV_MOCK_AGENT: "false",
    KANDEV_MOCK_PROVIDERS: "true",
    AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false",
    PATH: `${bin}${path.delimiter}${process.env.PATH}`,
  });
  const mobile = info.project.name === "mobile-chrome";
  const ctx = {
    ...setup,
    root,
    scenario,
    mobile,
    activate: (control: Locator) => (mobile ? control.tap() : control.click()),
    capture: async (name: string) => {
      await assertNoDocumentHorizontalOverflow(page, name);
      await page.screenshot({ path: info.outputPath(name + ".png") });
    },
  };
  let profileId = "";
  try {
    await page.goto("/settings/agents");
    const available = await api.listAvailableAgents();
    expect(available.agents.map((a) => a.name)).toContain(id);
    await expect
      .poll(
        async () =>
          (await api.listAvailableAgents()).agents.find((a) => a.name === id)?.model_config.status,
        { timeout: 30000 },
      )
      .toBe("ok");
    let agent = (await api.listAgents()).agents.find((a) => a.name === id);
    if (!agent) {
      const response = await api.rawRequest("POST", "/api/v1/agents", { name: id, profiles: [] });
      expect(response.ok, await response.text()).toBe(true);
      agent = (await api.listAgents()).agents.find((a) => a.name === id);
    }
    if (!agent) throw new Error("Missing registered ZCode agent");
    const profile = await api.createAgentProfile(agent.id, "ZCode profile", {
      model: flash,
      auto_approve: false,
    });
    profileId = profile.id;
    await editProfile(ctx, profileId);
    await conversation(ctx, profileId);
    await customModel(ctx, agent.id);
    await checkFailure(ctx, profileId, "missing");
    await checkFailure(ctx, profileId, "rejected");
    await successfulLaunch(ctx, profileId, "retry");
    await checkFailure(ctx, profileId, "auth");
    scenario("signed-in");
    const signedInProbe = waitForHttp(page, "POST", probePath);
    await page.goto(profileRoute(profileId));
    expect((await signedInProbe).ok()).toBe(true);
    await refreshModels(ctx);
    await expect(page.getByTestId("model-config-trigger")).toContainText(label);
    await successfulLaunch(ctx, profileId, "auth-recovered");
    await fallback(ctx, agent.id);
    expect((await api.getAgentProfile(profileId)).model).toBe(target);
  } finally {
    try {
      if (profileId) await api.deleteAgentProfile(profileId, true);
      if (!existing) await api.deleteCustomAgentByName(id);
    } finally {
      await release();
      fs.rmSync(root, { recursive: true, force: true });
    }
  }
}

type Context = Setup & {
  root: string;
  mobile: boolean;
  scenario: (name: string) => void;
  activate: (control: Locator) => Promise<void>;
  capture: (name: string) => Promise<void>;
};
const profileRoute = (profileId: string) => `/settings/agents/${id}/profiles/${profileId}`;

async function refreshModels({ page, activate }: Context) {
  const refresh = page.getByTestId("profile-refresh-capabilities");
  await expect(refresh).toBeEnabled({ timeout: 15000 });
  const probe = waitForHttp(page, "POST", probePath, {
    predicate: (response) => response.request().postDataJSON().refresh === true,
  });
  await activate(refresh);
  expect((await probe).ok()).toBe(true);
  await expect(refresh).toBeEnabled();
}

async function editProfile(ctx: Context, profileId: string) {
  const { page, api, activate, mobile, capture, scenario } = ctx;
  const probe = waitForHttp(page, "POST", probePath);
  await page.goto(profileRoute(profileId));
  expect((await probe).ok()).toBe(true);
  const selector = page.getByTestId("model-config-trigger");
  await expect(selector).toBeEnabled({ timeout: 15000 });
  await expect(selector).toHaveText("GLM-5.3-Flash");
  if (mobile) await selector.tap();
  else await selector.press("Enter");
  const choice = page.getByRole("option", { name: label, exact: true });
  for (const name of catalog) {
    await expect(page.getByRole("option", { name, exact: true })).toBeVisible();
  }
  if (mobile) {
    await expect(page.getByTestId("model-config-sheet-scroll")).toBeVisible();
    expect((await selector.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  await capture(mobile ? "drawer" : "picker");
  if (mobile) {
    await choice.tap();
  } else {
    const filter = page.getByPlaceholder("Filter models...");
    await filter.fill(label);
    await expect(choice).toHaveAttribute("aria-selected", "true");
    await filter.press("Enter");
  }
  await closeModelConfigSheetIfOpen(page);
  await page.keyboard.press("Escape");
  await expect(selector).toContainText(label);
  await activate(page.getByTestId("profile-fallback-settings-trigger"));
  await activate(page.getByRole("switch", { name: "Require exact model" }));
  await activate(page.getByRole("button", { name: /^Save( changes)?$/i }).first());
  await expect
    .poll(() => api.getAgentProfile(profileId))
    .toMatchObject({ model: target, requireExactModel: true });
  await page.reload();
  await expect(selector).toContainText(label);
  await capture("saved");
  scenario("missing");
  await refreshModels(ctx);
  await expect(selector).toContainText(target, { timeout: 15000 });
  await activate(selector);
  await expect(page.getByRole("option", { name: target, exact: true })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
  await capture("advisory");
  expect((await api.getAgentProfile(profileId)).model).toBe(target);
  await closeModelConfigSheetIfOpen(page);
  await page.keyboard.press("Escape");
  scenario("initial");
  await refreshModels(ctx);
  await expect(selector).toContainText(label);
}

type RecordEntry = {
  method: string;
  sessionId: string;
  model: string;
  cwd: string;
  choice: string;
};
function events(ctx: Context): RecordEntry[] {
  return fs
    .readFileSync(path.join(ctx.root, "events.jsonl"), "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line));
}
async function runTask(
  ctx: Context,
  profileId: string,
  state: string,
  check: (taskId: string, sessionId: string) => Promise<void>,
) {
  const { api, seed } = ctx;
  ctx.scenario(state);
  const task = await api.createTaskWithAgent(seed.workspaceId, "ZCode " + state, profileId, {
    description: "Review this workspace.",
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    repository_ids: [seed.repositoryId],
  });
  try {
    expect(task.session_id).toBeTruthy();
    await check(task.id, task.session_id!);
  } finally {
    await api.deleteTask(task.id);
  }
}

async function conversation(ctx: Context, profileId: string) {
  await runTask(ctx, profileId, "permission", async (taskId, sessionId) => {
    const session = await openTaskSession(ctx.page, taskId);
    const deny = session.activeChat().getByTestId("permission-reject");
    await expect(deny).toBeVisible({ timeout: 20000 });
    await ctx.capture("permission");
    await ctx.activate(deny);
    await expect(session.activeChat()).toContainText("File edit declined");
    await waitForSessionDone(ctx.api, taskId, sessionId, "permission resolved");
    const workspace = await waitForWorkspacePath(ctx.api, taskId, sessionId);
    expect(fs.existsSync(path.join(workspace, "review.txt"))).toBe(false);
    ctx.scenario("followup");
    await session.waitForDirectInput();
    await session.sendMessageViaButton("Second question");
    await expect(session.activeChat()).toContainText("Follow-up received", { timeout: 15000 });
    await waitForSessionDone(ctx.api, taskId, sessionId, "follow-up delivered");
    const log = events(ctx);
    const prompts = log.filter((e) => e.method === "prompt");
    expect(prompts).toHaveLength(2);
    const nativeId = prompts[0].sessionId;
    const methods = log.filter((e) => e.sessionId === nativeId).map((e) => e.method);
    expect(methods[0]).toBe("selected");
    expect(methods.filter((m) => m !== "selected")).toEqual(["prompt", "decision", "prompt"]);
    expect(log.find((e) => e.method === "decision")?.choice).toBe("deny");
    for (const entry of prompts)
      expect(entry).toMatchObject({
        sessionId: nativeId,
        model: target,
        cwd: workspace,
        mode: "build",
        backend: "zcode",
        args: ["server", "--backend", "zcode"],
      });
    await ctx.capture("chat");
  });
}

async function checkFailure(ctx: Context, profileId: string, state: string) {
  const count = () => events(ctx).filter((e) => e.method === "prompt").length;
  const before = count();
  await runTask(ctx, profileId, state, async (taskId, sessionId) => {
    const auth = state === "auth";
    if (!auth)
      await waitForSessionState(ctx.api, {
        taskId,
        sessionId,
        expectedState: "FAILED",
        message: "strict launch failed",
        timeout: 20000,
      });
    const session = await openTaskSession(ctx.page, taskId);
    if (auth) {
      const failureRow = session.activeChat().getByTestId("session-recovery-action-message");
      await expect(failureRow).toHaveAttribute("data-row-kind", "retained-turn-failure", {
        timeout: 15000,
      });
      await ctx.activate(failureRow.getByTestId("turn-error-details-toggle"));
      await expect(failureRow.getByTestId("retained-turn-failure-details")).toContainText(
        /Authentication required|zcode login/i,
      );
    } else {
      await expect(session.activeChat()).toContainText(/Failed to start agent ZCode/i, {
        timeout: 15000,
      });
    }
    expect(count()).toBe(before + Number(auth));
    await ctx.capture(auth ? "auth-error" : state);
  });
}

async function customModel(ctx: Context, agentId: string) {
  const model = "fixture-local\\editor/sample-v1";
  const profile = await ctx.api.createAgentProfile(agentId, "Custom ZCode model", {
    model,
    require_exact_model: true,
  });
  try {
    await successfulLaunch(ctx, profile.id, "custom", model);
  } finally {
    await ctx.api.deleteAgentProfile(profile.id, true);
  }
}

async function successfulLaunch(ctx: Context, profileId: string, state: string, model = target) {
  await runTask(ctx, profileId, state, async (taskId, sessionId) => {
    await waitForSessionDone(ctx.api, taskId, sessionId, "success after recovery", 30000);
    const session = await openTaskSession(ctx.page, taskId);
    await expect(session.activeChat()).toContainText("Task received");
    expect(
      events(ctx)
        .filter((e) => e.method === "prompt")
        .at(-1),
    ).toMatchObject({ model });
    await ctx.capture(state);
  });
}

async function fallback(ctx: Context, agentId: string) {
  const profile = await ctx.api.createAgentProfile(agentId, "Compatible ZCode", {
    model: target,
    require_exact_model: false,
    auto_fallback: false,
  });
  try {
    await runTask(ctx, profile.id, "missing", async (taskId, sessionId) => {
      await waitForSessionDone(ctx.api, taskId, sessionId, "compatible default", 30000);
      const session = await openTaskSession(ctx.page, taskId);
      const warning = session
        .activeChat()
        .getByText("The executor could not use the saved model selection.");
      await expect(warning).toBeVisible();
      await ctx.page.reload();
      await expect(warning).toBeVisible();
      expect(await readModelSelectionWarnings(ctx.api, sessionId)).toHaveLength(1);
      expect(
        events(ctx)
          .filter((e) => e.method === "prompt")
          .at(-1),
      ).toMatchObject({ model: flash });
      await ctx.capture("fallback");
    });
  } finally {
    await ctx.api.deleteAgentProfile(profile.id, true);
  }
}
