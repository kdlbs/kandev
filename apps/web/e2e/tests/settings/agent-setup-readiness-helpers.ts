import { expect, type Page } from "@playwright/test";
import { chmod, mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import type { InstallJob } from "@/lib/api";
import type { HostSetupState } from "@/lib/types/http";
import { waitForHttp, type WsWatcher } from "../../helpers/causal-waits";
import { serializeInlineScriptJSON } from "../../helpers/inline-script-json";

const AGENT_NAME = "claude-acp";
const FALLBACK_RUNTIME_REVISION = "setup-readiness-e2e";

/**
 * Reads the live host-setup revision from the backend without passing through
 * the page route mocks. A login PTY can refresh capabilities and broadcast a
 * new revision, and a probe result carrying the previous revision is correctly
 * discarded as stale.
 */
async function liveRuntimeRevision(origin: string, agentName: string): Promise<string | undefined> {
  try {
    const response = await fetch(`${origin}/api/v1/agents/available`, {
      cache: "no-store",
    } as RequestInit);
    if (!response.ok) return undefined;
    const payload = (await response.json()) as {
      agents?: Array<{ name?: string; host_setup?: { runtime_revision?: string } }>;
    };
    return payload.agents?.find((agent) => agent.name === agentName)?.host_setup?.runtime_revision;
  } catch {
    return undefined;
  }
}

export async function installHostSetupReadinessRoutes(
  page: Page,
  options: { holdProbe?: boolean; agentName?: string } = {},
): Promise<{ probeStarted: Promise<void>; releaseProbe: () => void; markReady: () => void }> {
  const agentName = options.agentName ?? AGENT_NAME;
  // The real backend keeps broadcasting its live host snapshot. Stamp the
  // simulated snapshot ahead of it so the stale-snapshot guard keeps the
  // simulated state instead of flipping the row back to sign-in required.
  const simulatedAt = new Date(Date.now() + 60 * 60 * 1000).toISOString();
  let state: HostSetupState = "sign_in_required";
  let markProbeStarted = () => {};
  const probeStarted = new Promise<void>((resolve) => {
    markProbeStarted = resolve;
  });
  let releaseProbe = () => {};
  const probeGate = options.holdProbe
    ? new Promise<void>((resolve) => {
        releaseProbe = resolve;
      })
    : Promise.resolve();

  await page.route("**/api/v1/agents/available**", async (route) => {
    const response = await route.fetch();
    const payload = (await response.json()) as {
      agents: Array<Record<string, unknown>>;
      total: number;
      tools?: unknown[];
    };
    let foundAgent = false;
    const agents = payload.agents.map((agent) => {
      if (agent.name !== agentName) return agent;
      foundAgent = true;
      const liveRevision = (agent.host_setup as { runtime_revision?: string } | undefined)
        ?.runtime_revision;
      return {
        ...agent,
        available: true,
        matched_path: "/usr/local/bin/claude",
        installation_paths: ["/usr/local/bin/claude"],
        host_setup: hostSetup(state, liveRevision, simulatedAt),
        updated_at: simulatedAt,
        login_command: agent.login_command ?? { cmd: [agentName] },
      };
    });
    if (!foundAgent) throw new Error(`${agentName} is missing from the available-agent catalog`);
    await route.fulfill({ response, json: { ...payload, agents } });
  });

  await page.route("**/api/v1/agents/discovery**", async (route) => {
    const response = await route.fetch();
    const payload = (await response.json()) as {
      agents: Array<Record<string, unknown>>;
      total: number;
    };
    let foundAgent = false;
    const agents = payload.agents.map((agent) => {
      if (agent.name !== agentName) return agent;
      foundAgent = true;
      return {
        ...agent,
        available: true,
        matched_path: "/usr/local/bin/claude",
        installation_paths: ["/usr/local/bin/claude"],
      };
    });
    if (!foundAgent) throw new Error(`${agentName} is missing from agent discovery`);
    await route.fulfill({ response, json: { ...payload, agents } });
  });

  await page.route(`**/api/v1/agent-capabilities/${agentName}/probe`, async (route) => {
    markProbeStarted();
    await probeGate;
    state = "ready";
    const runtimeRevision =
      (await liveRuntimeRevision(new URL(page.url()).origin, agentName)) ??
      FALLBACK_RUNTIME_REVISION;
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        agent_type: agentName,
        status: "ok",
        host_setup: hostSetup(state, runtimeRevision, simulatedAt),
      }),
    });
  });
  return {
    probeStarted,
    releaseProbe,
    markReady: () => {
      state = "ready";
    },
  };
}

export async function pushReadyAvailableAgents(page: Page) {
  await page.evaluate(async () => {
    const store = (
      window as Window & {
        __KANDEV_E2E_STORE__?: {
          getState: () => {
            setAvailableAgents: (agents: unknown[], tools?: unknown[]) => void;
          };
        };
      }
    ).__KANDEV_E2E_STORE__;
    if (!store) throw new Error("E2E app store is unavailable");
    const response = await fetch("/api/v1/agents/available", { cache: "no-store" });
    if (!response.ok) throw new Error(`available agents failed: ${response.status}`);
    const payload = (await response.json()) as { agents?: unknown[]; tools?: unknown[] };
    store.getState().setAvailableAgents(payload.agents ?? [], payload.tools ?? []);
  });
}

export async function restartWithMockClaudeCLI(backend: {
  tmpDir: string;
  restart: (envOverrides?: Record<string, string>) => Promise<void>;
}) {
  const binDirectory = path.join(backend.tmpDir, "agent-setup-mock-bin");
  const claudePath = path.join(binDirectory, "claude");
  await mkdir(binDirectory, { recursive: true });
  await writeFile(
    claudePath,
    [
      "#!/bin/sh",
      "sleep 2",
      `printf '%s\\n' '${JSON.stringify({ loggedIn: false, authMethod: "none", apiProvider: "firstParty" })}'`,
      "exit 1",
      "",
    ].join("\n"),
  );
  await chmod(claudePath, 0o755);
  const existingPath = process.env.PATH ?? "";
  const mockAgentBin = path.resolve(process.cwd(), "../backend/bin");
  await backend.restart({
    KANDEV_MOCK_PROVIDERS: AGENT_NAME,
    PATH: [binDirectory, mockAgentBin, existingPath].filter(Boolean).join(path.delimiter),
  });
}

export async function allowAgentSetupGatewayAccess(page: Page, appOrigin: string) {
  await page.context().grantPermissions(["local-network-access"], { origin: appOrigin });
}

export async function installAgentSetupInstallTransitionRoutes(page: Page) {
  const agentName = AGENT_NAME;
  const assignment = "window.__KANDEV_BOOT_PAYLOAD__=";
  let installed = false;
  let availableUpdatedAt = "2026-11-29T00:00:00.000Z";
  let staleCheckedAt = "";

  await page.route("**/settings/agents/browse**", async (route) => {
    const response = await route.fetch();
    const html = await response.text();
    const payloadStart = html.indexOf(assignment);
    if (payloadStart < 0) throw new Error("Settings shell has no boot payload");
    const jsonStart = payloadStart + assignment.length;
    const scriptEnd = html.indexOf(";</script>", jsonStart);
    if (scriptEnd < 0) throw new Error("Settings shell boot payload is incomplete");
    const payload = JSON.parse(html.slice(jsonStart, scriptEnd)) as {
      initialState?: Record<string, unknown>;
    };
    const initialAgent = setupAvailableAgent(false, "unverified", availableUpdatedAt);
    const seededPayload = {
      ...payload,
      initialState: {
        ...payload.initialState,
        availableAgents: {
          items: [initialAgent],
          tools: [],
          loading: false,
          loaded: true,
        },
      },
    };
    await route.fulfill({
      response,
      body: `${html.slice(0, jsonStart)}${serializeInlineScriptJSON(seededPayload)}${html.slice(scriptEnd)}`,
    });
  });

  await page.route("**/api/v1/agents/available**", async (route) => {
    const updatedAt = availableUpdatedAt;
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        agents: [setupAvailableAgent(installed, "unverified", updatedAt)],
        tools: [],
        total: 1,
      }),
    });
  });

  await page.route("**/api/v1/agents/discovery**", async (route) => {
    const agents = installed
      ? [
          {
            name: agentName,
            supports_mcp: false,
            mcp_config_path: null,
            installation_paths: ["/usr/local/bin/claude"],
            available: true,
            matched_path: "/usr/local/bin/claude",
          },
        ]
      : [];
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ agents, total: agents.length }),
    });
  });

  return {
    prepareStaleAvailableSnapshot: () => {
      installed = true;
      staleCheckedAt = new Date().toISOString();
      availableUpdatedAt = staleCheckedAt;
    },
    readStaleCheckedAt: () => staleCheckedAt,
  };
}

export async function completeAgentSetupInstallTransition(
  page: Page,
  watcher: WsWatcher,
  transition: Awaited<ReturnType<typeof installAgentSetupInstallTransitionRoutes>>,
  install: () => Promise<void>,
): Promise<InstallJob> {
  const postResponse = waitForHttp(page, "POST", /\/api\/v1\/agent-install\/claude-acp$/);
  const availableRefresh = waitForHttp(page, "GET", /\/api\/v1\/agents\/available(?:\?.*)?$/, {
    predicate: async (response) => {
      const payload = (await response.json()) as {
        agents?: Array<{ name?: string; host_setup?: { checked_at?: string } }>;
      };
      const expectedStaleAt = transition.readStaleCheckedAt();
      return (
        Boolean(expectedStaleAt) &&
        (payload.agents?.some(
          (agent) => agent.name === AGENT_NAME && agent.host_setup?.checked_at === expectedStaleAt,
        ) ??
          false)
      );
    },
  });
  const installFinished = watcher.waitForEvent("agent.install.finished", {
    where: (payload) => payload.agent_name === AGENT_NAME,
  });
  let finishedAt = 0;
  const readinessUpdate = watcher.waitForEvent("agent.available.updated", {
    where: (payload) => hasFreshSetupEvidence(payload, finishedAt),
  });

  transition.prepareStaleAvailableSnapshot();
  await install();
  const enqueueResponse = await postResponse;
  expect(enqueueResponse.status()).toBe(202);
  const enqueuedJob = (await enqueueResponse.json()) as InstallJob;
  const finishEvent = await installFinished;
  const finishedJob = finishEvent.payload as unknown as InstallJob;
  expect(finishedJob.job_id).toBe(enqueuedJob.job_id);
  finishedAt = Date.parse(finishedJob.finished_at ?? "");
  expect(Number.isFinite(finishedAt)).toBe(true);

  expect((await availableRefresh).ok()).toBe(true);
  await expect(page.getByTestId(`host-setup-status-${AGENT_NAME}`)).toContainText(
    "Checking sign-in",
  );

  const update = await readinessUpdate;
  expect(hasFreshSetupEvidence(update.payload, finishedAt)).toBe(true);
  return finishedJob;
}

function hasFreshSetupEvidence(payload: Record<string, unknown>, after: number): boolean {
  if (!Number.isFinite(after)) return false;
  const agents = payload.agents;
  if (!Array.isArray(agents)) return false;
  const agent = agents.find(
    (candidate) => candidate && typeof candidate === "object" && candidate.name === AGENT_NAME,
  ) as { host_setup?: { checked_at?: string } } | undefined;
  const checkedAt = Date.parse(agent?.host_setup?.checked_at ?? "");
  return Number.isFinite(checkedAt) && checkedAt > after;
}

function setupAvailableAgent(available: boolean, setupState: HostSetupState, updatedAt: string) {
  return {
    name: AGENT_NAME,
    display_name: "Claude Code",
    description: "Anthropic's coding agent",
    install_script: "install claude",
    supports_mcp: false,
    mcp_config_path: null,
    installation_paths: available ? ["/usr/local/bin/claude"] : [],
    available,
    matched_path: available ? "/usr/local/bin/claude" : null,
    capabilities: {
      supports_session_resume: false,
      supports_shell: true,
      supports_workspace_only: false,
    },
    model_config: {
      default_model: "",
      available_models: [],
      available_modes: [],
      current_mode_id: "",
      supports_dynamic_models: false,
      status: available ? "auth_required" : "not_installed",
      error: "",
    },
    permission_settings: {},
    login_command: { cmd: ["claude"] },
    host_setup: {
      state: setupState,
      reason_code: setupState === "sign_in_required" ? "not_signed_in" : "unverified",
      scope: "kandev_server",
      runtime_revision: "install-transition-runtime",
      checked_at: updatedAt,
    },
    updated_at: updatedAt,
  };
}

function hostSetup(state: HostSetupState, runtimeRevision?: string, checkedAt?: string) {
  return {
    state,
    reason_code: state === "ready" ? "verified" : "not_signed_in",
    scope: "kandev_server",
    runtime_revision: runtimeRevision ?? FALLBACK_RUNTIME_REVISION,
    checked_at: checkedAt ?? "2026-11-29T00:00:00Z",
  };
}

/**
 * Waits for the backend's own Codex revision before mocking the flow. The app
 * closes an open Codex sign-in when the runtime revision changes, so a page
 * that starts on the fallback revision would lose its dialog mid-test.
 */
export async function mockCodexLogin(page: Page, appOrigin: string) {
  await expect
    .poll(() => liveRuntimeRevision(appOrigin, "codex-acp"), { timeout: 30_000 })
    .toBeTruthy();
  await installHostSetupReadinessRoutes(page, { agentName: "codex-acp" });
  let approved = false;
  let cancelled = false;
  const path = "**/api/v1/codex/login";
  await page.route(path, (route) => {
    const { agent, method } = route.request().postDataJSON();
    expect(agent).toBe("codex-acp");
    return route.fulfill({
      json: {
        attempt_id: method,
        state: "waiting",
        url: "https://auth.openai.com/codex/device",
        code: method === "device" ? "TEST-CODE" : undefined,
      },
    });
  });
  await page.route(path + "/*", (route) => {
    const method = route.request().url().split("/").pop();
    if (route.request().method() === "DELETE") cancelled = true;
    return route.fulfill({
      json: {
        attempt_id: method,
        state: approved ? "succeeded" : "waiting",
        url: "https://auth.openai.com/codex/device",
        code: method === "device" ? "TEST-CODE" : undefined,
      },
    });
  });
  return {
    approve: () => {
      approved = true;
    },
    cancelled: () => cancelled,
  };
}
