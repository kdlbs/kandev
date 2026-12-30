import fs from "node:fs";
import path from "node:path";
import { expect } from "@playwright/test";
import type { Page, Request, TestInfo } from "@playwright/test";
import type { AgentProfile, TaskSession } from "../../lib/types/http";
import type { SessionCatalogRecord } from "../../lib/types/session-catalog";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { WsWatcher } from "./causal-waits";
import type { GatewayTrafficFrame } from "./ws-traffic";
import { dwell, watchWs } from "./causal-waits";
import { attachGatewayTrafficCapture } from "./ws-traffic";
import { readMockACPTrace } from "./transient-turn-runtime-continuity";
import { SessionPage } from "../pages/session-page";
import { DatabaseSync } from "./node-sqlite";

export type CatalogVariant =
  | "baseline"
  | "new-choices"
  | "newer-choices"
  | "empty"
  | "mode-only"
  | "unsupported";
type WireChoice = { value: string; name: string; description?: string };
type WireOption = {
  id: string;
  name: string;
  category: string;
  type: "select";
  currentValue: string;
  options: WireChoice[] | { group: string; name: string; options: WireChoice[] }[];
};

// Long enough to overflow one phone line, so the trailing refresh marker of a
// host-only row is clipped unless the description wraps.
export const CATALOG_NEW_MODEL_DESCRIPTION =
  "Fresh catalog model advertised after the saved profile changed its inputs";
export const CATALOG_PLAN_DESCRIPTION = "Plans the change before editing.";

function catalogModelChoices(variant: CatalogVariant): WireOption["options"] {
  if (variant === "empty") return [];
  if (variant === "new-choices" || variant === "newer-choices")
    return [
      {
        group: "fresh-models",
        name: "Fresh models",
        options: [
          {
            value: variant === "newer-choices" ? "catalog-newer" : "catalog-new",
            name: variant === "newer-choices" ? "Catalog newer model" : "Catalog new model",
            description: CATALOG_NEW_MODEL_DESCRIPTION,
          },
          { value: "mock-fast", name: "Mock Fast" },
        ],
      },
    ];
  return [
    { value: "mock-fast", name: "Mock Fast" },
    { value: "mock-smart", name: "Mock Smart" },
  ];
}

function catalogModeChoices(variant: CatalogVariant) {
  if (variant === "empty") return [];
  if (variant === "new-choices" || variant === "newer-choices")
    return [
      { id: "default", name: "Default" },
      { id: "catalog-plan", name: "Catalog plan", description: CATALOG_PLAN_DESCRIPTION },
    ];
  return [
    { id: "default", name: "Default" },
    { id: "plan-mock", name: "Plan Mock" },
  ];
}

export type SessionCatalogScenario = {
  taskId: string;
  sessionId: string;
  profile: AgentProfile;
  agentName: string;
  catalogPath: string;
  tracePath: string;
  nativeId: string;
  session: SessionPage;
  wire: WsWatcher;
  traffic: { frames: GatewayTrafficFrame[] };
  httpMutations: string[];
};

export type SessionCatalogBrowserContext = {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  backend: BackendContext;
  touch: boolean;
  testInfo: TestInfo;
};

export async function makeCatalogScenarioIdle(
  context: Pick<SessionCatalogBrowserContext, "page" | "api" | "backend">,
  sessionId: string,
): Promise<void> {
  const { page, api, backend } = context;
  const { session } = await api.getTaskSession(sessionId);
  expect(session.agent_execution_id).toBeTruthy();
  const db = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { timeout: 5000 });
  try {
    const result = db
      .prepare("UPDATE task_sessions SET state = ? WHERE id = ? AND state = ?")
      .run("IDLE", sessionId, "WAITING_FOR_INPUT");
    expect(result.changes).toBe(1);
  } finally {
    db.close();
  }
  expect((await api.getTaskSession(sessionId)).session).toMatchObject({
    state: "IDLE",
    agent_execution_id: session.agent_execution_id,
  });
  await page.reload();
}

export function writeSessionCatalogFile(file: string, variant: CatalogVariant): void {
  if (variant === "unsupported") {
    fs.writeFileSync(file, "{}");
    return;
  }
  const configOptions: WireOption[] = [];
  if (variant !== "mode-only")
    configOptions.push({
      id: "model",
      name: "Model",
      category: "model",
      type: "select",
      currentValue: "mock-fast",
      options: catalogModelChoices(variant),
    });
  const modes = catalogModeChoices(variant);
  configOptions.push({
    id: "mode",
    name: "Mode",
    category: "mode",
    type: "select",
    currentValue: "default",
    options: modes.map((mode) => ({
      value: mode.id,
      name: mode.name,
      ...("description" in mode ? { description: mode.description } : {}),
    })),
  });
  configOptions.push({
    id: "effort",
    name: "Effort",
    category: "thought_level",
    type: "select",
    currentValue: "medium",
    options: [
      { value: "low", name: "Low" },
      { value: "medium", name: "Medium" },
      { value: "high", name: "High" },
    ],
  });
  fs.writeFileSync(
    file,
    JSON.stringify({ configOptions, modes: { currentModeId: "default", availableModes: modes } }),
  );
}

export async function createSessionCatalogScenario(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  backend: BackendContext,
): Promise<SessionCatalogScenario> {
  const fixtureRoot = fs.mkdtempSync(path.join(backend.tmpDir, "session-catalog-"));
  const catalogPath = path.join(fixtureRoot, "catalog.json");
  const tracePath = path.join(fixtureRoot, "acp.jsonl");
  writeSessionCatalogFile(catalogPath, "baseline");
  fs.writeFileSync(tracePath, "");
  const { agents } = await api.listAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("Mock agent is required for catalog refresh");
  const profile = await api.createAgentProfile(agent.id, "Session catalog refresh", {
    model: "mock-fast",
    mode: "default",
    config_options: { effort: "high" },
    auto_fallback: false,
    env_vars: [
      { key: "MOCK_AGENT_SESSION_CATALOG_FILE", value: catalogPath },
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
    ],
  });
  const wire = watchWs(page);
  const traffic = attachGatewayTrafficCapture(page);
  const httpMutations: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (
      request.method() === "POST" &&
      /\/api\/v1\/task-sessions\/[^/]+\/(set-model|set-mode|set-config-option|resolve-model-config)$/.test(
        url.pathname,
      )
    ) {
      httpMutations.push(url.pathname);
    }
  });
  const { executors } = await api.listExecutors();
  const local = executors.find(
    (executor) => executor.type === "local" || executor.type === "local_pc",
  );
  const executorProfile = local?.profiles?.[0];
  if (!local || !executorProfile)
    throw new Error("Catalog candidates require a concrete Local executor profile");
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Session catalog refresh",
    profile.id,
    {
      description: "/e2e:simple-message",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
      executor_profile_id: executorProfile.id,
    },
  );
  if (!task.session_id) throw new Error("Catalog fixture has no session");
  const sessionId = task.session_id;
  await expect
    .poll(async () => (await api.getTaskSession(sessionId)).session.state, {
      timeout: 30000,
      message: "Wait for the catalog fixture's initial turn",
    })
    .toBe("WAITING_FOR_INPUT");
  const environment = await api.getTaskEnvironment(task.id);
  expect(environment?.executor_type).toBe(local.type);
  expect(environment?.executor_profile_id).toBe(executorProfile.id);
  const nativeId = readMockACPTrace(tracePath).find(
    (event) => event.event === "prompt",
  )?.session_id;
  if (!nativeId) throw new Error("Catalog fixture has no observed native conversation");
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  return {
    taskId: task.id,
    sessionId,
    profile,
    agentName: agent.name,
    catalogPath,
    tracePath,
    nativeId,
    session,
    wire,
    traffic,
    httpMutations,
  };
}

export function catalogRecord(session: TaskSession): SessionCatalogRecord | undefined {
  return session.metadata?.profile_catalog_refresh as SessionCatalogRecord | undefined;
}

export async function refreshSavedSessionCatalog(api: ApiClient, profileId: string): Promise<void> {
  const response = await api.rawRequest(
    "POST",
    `/api/v1/agent-profiles/${profileId}/model-catalog/refresh`,
  );
  expect(response.status).toBe(200);
  const result = await response.json();
  expect(result.status).toBe("ok");
  expect(result.publication).toEqual({ status: "published" });
}

export async function openCatalogProfilePage(
  page: Page,
  fixture: SessionCatalogScenario,
): Promise<Page> {
  const settings = await page.context().newPage();
  await settings.goto(`/settings/agents/${fixture.agentName}/profiles/${fixture.profile.id}`);
  await expect(settings.getByTestId("profile-capability-status")).toHaveAttribute(
    "data-status",
    "ready",
    { timeout: 20000 },
  );
  return settings;
}

export async function clickSavedCatalogRefresh(settings: Page, profileId: string): Promise<void> {
  const response = settings.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      response.url().endsWith(`/api/v1/agent-profiles/${profileId}/model-catalog/refresh`),
  );
  await settings.getByTestId("profile-refresh-capabilities").click();
  const refreshed = await response;
  expect(refreshed.request().postData()).toBeNull();
  expect(refreshed.status()).toBe(200);
  expect((await refreshed.json()).publication).toEqual({ status: "published" });
}

// An unsaved launch-input edit refreshes only its own draft probe. It never
// reaches the saved-profile publication endpoint or any open session, and
// Reset restores the saved baseline for the following saved refresh.
export async function verifyDirtyCatalogRefreshUnpublished(
  page: Page,
  settings: Page,
  api: ApiClient,
  fixture: SessionCatalogScenario,
): Promise<void> {
  const before = (await api.getTaskSession(fixture.sessionId)).session;
  const publications: string[] = [];
  const observePublication = (request: Request) => {
    if (request.method() === "POST" && request.url().endsWith("/model-catalog/refresh")) {
      publications.push(request.url());
    }
  };
  settings.context().on("request", observePublication);
  try {
    const traceRow = settings.getByTestId("env-var-row-1").locator("input");
    await expect(traceRow.nth(0)).toHaveValue("E2E_MOCK_AGENT_ACP_TRACE_FILE");
    const draftTrace = `${fixture.tracePath}.draft`;
    await traceRow.nth(1).fill(draftTrace);
    const status = settings.getByTestId("profile-capability-status");
    await expect(status).toHaveAttribute("data-status", "stale");
    const probe = settings.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        response.url().endsWith(`/api/v1/agent-models/${fixture.agentName}/probe`) &&
        response.request().postDataJSON()?.refresh === true,
    );
    await settings.getByTestId("profile-refresh-capabilities").click();
    const probed = await probe;
    expect(probed.status()).toBe(200);
    const body = probed.request().postDataJSON();
    expect(body.profile_id).toBe(fixture.profile.id);
    expect(body.launch_settings.env_vars).toContainEqual({
      key: "E2E_MOCK_AGENT_ACP_TRACE_FILE",
      value: draftTrace,
    });
    await expect(status).toHaveAttribute("data-status", "ready", { timeout: 20000 });
    await dwell(
      page,
      2000,
      "negative-assertion",
      "a draft probe publishes no session event; prove no notice or catalog change arrives",
    );
    expect(publications).toEqual([]);
    await expect(page.getByTestId("session-catalog-refresh-notice")).toHaveCount(0);
    const after = (await api.getTaskSession(fixture.sessionId)).session;
    expect(catalogRecord(after)).toEqual(catalogRecord(before));
    expect(after.agent_execution_id).toBe(before.agent_execution_id);
    expect(after.metadata?.runtime_config).toEqual(before.metadata?.runtime_config);
    await settings
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Reset", exact: true })
      .click();
    await expect(traceRow.nth(1)).toHaveValue(fixture.tracePath);
    await expect(status).toHaveAttribute("data-status", "ready", { timeout: 20000 });
    const saved = await api.getAgentProfile(fixture.profile.id);
    expect(saved.envVars?.find((item) => item.key === "E2E_MOCK_AGENT_ACP_TRACE_FILE")?.value).toBe(
      fixture.tracePath,
    );
  } finally {
    settings.context().off("request", observePublication);
  }
}

export function catalogMutationFrames(frames: GatewayTrafficFrame[]): GatewayTrafficFrame[] {
  return frames.filter(
    (frame) =>
      frame.direction === "sent" &&
      frame.activationSource !== "session_focus" &&
      [
        "session.stop",
        "session.launch",
        "session.set_model",
        "session.set_mode",
        "session.set_config_option",
        "message.add",
        "message.queue.add",
      ].includes(frame.action ?? ""),
  );
}

export function assertCatalogNativeRetained(
  fixture: SessionCatalogScenario,
  expectedPrompts = 1,
): void {
  const events = readMockACPTrace(fixture.tracePath);
  const loads = events.filter(
    (event) => event.event === "session_load" && event.session_id === fixture.nativeId,
  );
  expect(loads.length).toBeGreaterThan(0);
  const resumedProcesses = new Set(loads.map((event) => event.process_id));
  expect(
    events.filter(
      (event) => event.event === "session_new" && resumedProcesses.has(event.process_id),
    ),
  ).toEqual([]);
  expect(
    events.filter((event) => event.event === "prompt" && event.session_id === fixture.nativeId),
  ).toHaveLength(expectedPrompts);
}

// Fresh task-side helpers are separate processes that only initialize with
// the read-only probe extension: no session, load, prompt or setting.
export function assertCatalogProbeHelpersOnly(fixture: SessionCatalogScenario): void {
  const events = readMockACPTrace(fixture.tracePath);
  const helpers = new Set(
    events.filter((event) => event.event === "catalog_probe").map((event) => event.process_id),
  );
  expect(helpers.size).toBeGreaterThan(0);
  expect(
    events
      .filter((event) => helpers.has(event.process_id))
      .map((event) => event.event)
      .filter((event) => event !== "initialize" && event !== "catalog_probe"),
  ).toEqual([]);
}

export async function cleanupSessionCatalogScenario(
  api: ApiClient,
  fixture: SessionCatalogScenario,
): Promise<void> {
  await api.deleteTask(fixture.taskId);
  await api.deleteAgentProfile(fixture.profile.id, true);
}
