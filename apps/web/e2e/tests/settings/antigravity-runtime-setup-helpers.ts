import type { InstallJob } from "@/lib/api";
import { expect, type Page } from "@playwright/test";
import type {
  ListAgentDiscoveryResponse,
  ListAvailableAgentsResponse,
} from "../../../lib/types/http";
import { waitForHttp } from "../../helpers/causal-waits";
import { serializeInlineScriptJSON } from "../../helpers/inline-script-json";

const AGENT_NAME = "antigravity-acp";
const INSTALL_FAILED_STARTED_AT = "2026-01-01T00:00:00.000Z";
const INSTALL_FAILED_FINISHED_AT = "2026-01-01T00:00:01.000Z";
const INSTALL_SUCCEEDED_STARTED_AT = "2026-01-01T00:00:02.000Z";
const INSTALL_SUCCEEDED_FINISHED_AT = "2026-01-01T00:00:03.000Z";
const POST_INSTALL_CHECKED_AT = "2026-01-01T00:00:04.000Z";
const LOGIN_COMMAND = {
  cmd: ["/opt/antigravity cli/agy", "acp", "--login"],
  variants: {
    "antigravity-cli": ["/opt/antigravity cli/agy", "acp", "--login"],
  },
};

export async function installAntigravityRuntimeFixture(
  page: Page,
  runtimeVariant: "cli" | "standalone",
) {
  let signedIn = false;
  let modelRefreshes = 0;
  let loginVariant: string | undefined;
  let loginStarts = 0;
  let consentPolls = 0;

  const discovery: ListAgentDiscoveryResponse = {
    agents: [
      {
        name: AGENT_NAME,
        supports_mcp: true,
        mcp_config_path: null,
        installation_paths: ["/opt/antigravity"],
        available: true,
        matched_path: "/opt/antigravity/agy_acp_server.par",
      },
    ],
    total: 1,
  };
  const available = (): ListAvailableAgentsResponse => ({
    agents: [
      {
        name: AGENT_NAME,
        display_name: "Antigravity",
        supports_mcp: true,
        mcp_config_path: null,
        installation_paths: ["/opt/antigravity"],
        available: true,
        matched_path: "/opt/antigravity/agy_acp_server.par",
        capabilities: {
          supports_session_resume: true,
          supports_shell: false,
          supports_workspace_only: false,
        },
        model_config: {
          default_model: "",
          runtime_variant: runtimeVariant,
          available_models: signedIn
            ? [{ id: "gemini-2.5-pro", name: "Gemini 2.5 Pro", is_default: true }]
            : [],
          available_modes: [],
          supports_dynamic_models: false,
          status: signedIn ? "ok" : "auth_required",
          error: "",
        },
        login_command: LOGIN_COMMAND,
        updated_at: "2026-11-24T00:00:00Z",
      },
    ],
    tools: [],
    total: 1,
  });

  await page.route("**/settings/agents", async (route) => {
    const response = await route.fetch();
    const html = await response.text();
    const assignment = "window.__KANDEV_BOOT_PAYLOAD__=";
    const payloadStart = html.indexOf(assignment);
    expect(payloadStart).toBeGreaterThanOrEqual(0);
    const jsonStart = payloadStart + assignment.length;
    const scriptEnd = html.indexOf(";</script>", jsonStart);
    expect(scriptEnd).toBeGreaterThan(jsonStart);
    const payload = JSON.parse(html.slice(jsonStart, scriptEnd)) as {
      initialState?: Record<string, unknown>;
    };
    const seeded = {
      ...payload,
      initialState: {
        ...payload.initialState,
        agentDiscovery: { items: discovery.agents, loading: false, loaded: true },
        availableAgents: { items: available().agents, tools: [], loading: false, loaded: true },
      },
    };
    await route.fulfill({
      response,
      body: `${html.slice(0, jsonStart)}${serializeInlineScriptJSON(seeded)}${html.slice(scriptEnd)}`,
    });
  });

  await page.route("**/api/v1/agents/available**", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify(available()),
    }),
  );
  await page.route("**/api/v1/agents/discovery**", (route) =>
    route.fulfill({
      contentType: "application/json",
      body: JSON.stringify(discovery),
    }),
  );
  await page.route(`**/api/v1/agent-login/agents/${AGENT_NAME}/start`, async (route) => {
    loginStarts += 1;
    loginVariant = (route.request().postDataJSON() as { command_variant?: string }).command_variant;
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        session_id: "antigravity-e2e-login",
        agent_id: AGENT_NAME,
        cmd: LOGIN_COMMAND.cmd,
        running: true,
        started_at: "2026-11-24T00:00:00Z",
      }),
    });
  });
  await page.route("**/api/v1/agent-login/sessions/antigravity-e2e-login/**", (route) =>
    route.fulfill({ contentType: "application/json", body: JSON.stringify({ ok: true }) }),
  );
  await page.routeWebSocket(
    /\/api\/v1\/agent-login\/sessions\/antigravity-e2e-login\/stream$/,
    (socket) => {
      socket.onMessage((message) => socket.send(message));
    },
  );
  await page.route(`**/api/v1/agent-models/${AGENT_NAME}**`, async (route) => {
    signedIn = true;
    modelRefreshes += 1;
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        agent_name: AGENT_NAME,
        status: "ok",
        models: [{ id: "gemini-2.5-pro", name: "Gemini 2.5 Pro", is_default: true }],
        modes: [],
        commands: [],
      }),
    });
  });
  await page.route(`**/api/v1/antigravity-acp/login`, async (route) => {
    if (route.request().method() === "POST") {
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({
          attempt_id: "antigravity-e2e-consent",
          state: "waiting_for_browser",
          expires_at: "2026-11-25T00:00:00Z",
          authorization_url: "https://accounts.google.com/example",
        }),
      });
      return;
    }
    await route.fulfill({
      status: 404,
      contentType: "application/json",
      body: JSON.stringify({ error: "no active login" }),
    });
  });
  await page.route(`**/api/v1/antigravity-acp/login/antigravity-e2e-consent`, async (route) => {
    consentPolls += 1;
    if (consentPolls >= 1) signedIn = true;
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        attempt_id: "antigravity-e2e-consent",
        state: "succeeded",
        expires_at: "2026-11-25T00:00:00Z",
      }),
    });
  });

  return {
    loginVariant: () => loginVariant,
    loginStarts: () => loginStarts,
    modelRefreshes: () => modelRefreshes,
    consentPolls: () => consentPolls,
  };
}

async function setupInstallCatalog(page: Page) {
  const installed = new Set(["cursor-acp"]);
  const jobs = new Map<string, InstallJob>();
  const catalog = [
    ["cursor-acp", "Cursor"],
    ["grok-acp", "Grok"],
    ["gemini", "Gemini"],
    ["codex-acp", "Codex", "npm install -g @openai/codex"],
    ["opencode-acp", "OpenCode"],
    ["copilot-acp", "GitHub Copilot", "npm install -g @github/copilot"],
    ["antigravity-acp", "Antigravity"],
    ["claude-acp", "Claude"],
  ];
  await page.route("**/api/v1/agents/available**", (route) => {
    const agents = catalog.map(([name, display_name, install_script]) => ({
      name,
      display_name,
      available: installed.has(name),
      supports_local_install: !install_script,
      install_script,
      installation_paths: [],
      capabilities: {},
      host_setup:
        name === "claude-acp" && jobs.get(name)?.status === "succeeded"
          ? {
              state: "sign_in_required",
              reason_code: "not_signed_in",
              scope: "kandev_server",
              checked_at: POST_INSTALL_CHECKED_AT,
            }
          : undefined,
      model_config: {
        status: installed.has(name) ? "auth_required" : "not_installed",
        available_models: [],
        available_modes: [],
      },
    }));
    return route.fulfill({ json: { agents, tools: [], total: agents.length } });
  });
  await page.route("**/api/v1/agents/discovery**", (route) =>
    route.fulfill({ json: { agents: [], total: 0 } }),
  );
  await page.route("**/api/v1/agent-install/*", (route) => {
    const name = new URL(route.request().url()).pathname.split("/").pop()!;
    if (name === "jobs") return route.fulfill({ json: { jobs: [...jobs.values()] } });
    expect(route.request().method()).toBe("POST");
    const failed = name === "claude-acp" && !jobs.has(name);
    if (!failed) installed.add(name);
    const job = {
      job_id: name + (failed ? "-1" : "-2"),
      agent_name: name,
      status: failed ? "failed" : "succeeded",
      started_at: failed ? INSTALL_FAILED_STARTED_AT : INSTALL_SUCCEEDED_STARTED_AT,
      finished_at: failed ? INSTALL_FAILED_FINISHED_AT : INSTALL_SUCCEEDED_FINISHED_AT,
      error: failed ? "Download failed" : "",
    };
    jobs.set(name, job);
    return route.fulfill({ json: job });
  });
}

export async function exerciseInstallCatalog(
  page: Page,
  capture: (state: string) => Promise<void>,
) {
  await setupInstallCatalog(page);
  await page.addInitScript(() => localStorage.removeItem("kandev.onboarding.completed"));
  const viewport = page.viewportSize();
  await page.goto("/");
  const dialog = page.getByRole("dialog");
  if (viewport && viewport.width < 640) {
    await expect(page.getByTestId("mobile-kanban-layout")).toBeVisible();
    await expect(dialog).toHaveCount(0);
    await page.setViewportSize({ width: 768, height: 851 });
  }
  const installMore = dialog.getByTestId("onboarding-install-more-trigger");
  if ((await installMore.getAttribute("aria-expanded")) !== "true") await installMore.click();
  await expect(dialog.getByText("Antigravity", { exact: true })).toBeVisible();
  await expect(dialog.getByText("Cursor", { exact: true })).toBeVisible();
  await expect(dialog.getByText("Gemini", { exact: true })).toHaveCount(0);
  const browse = dialog.getByRole("link", { name: "Install agents" });
  await expect(browse).toBeVisible();
  await browse.click({ trial: true });
  await capture("onboarding");
  await browse.click();
  await expect(page).toHaveURL(/\/settings\/agents\/browse$/);
  if (viewport) await page.setViewportSize(viewport);
  await page.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
  await page.goto("/settings/agents/browse?agent=gemini");
  const cards = page.locator('[data-testid^="install-card-"] h4');
  await expect(cards).toHaveText([
    "Claude",
    "Codex",
    "OpenCode",
    "GitHub Copilot",
    "Antigravity",
    "Grok",
  ]);
  const agy = page.getByTestId("install-card-antigravity-acp");
  const install = agy.getByRole("button", { name: "Install Antigravity CLI" });
  await expect(install).toBeVisible();
  if ((page.viewportSize()?.width ?? 0) < 640)
    expect((await install.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await expect(agy.getByTestId("antigravity-cli-setup-guide")).toHaveAttribute(
    "href",
    "https://antigravity.google/docs/cli",
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  if (viewport && viewport.width < 640) await install.scrollIntoViewIfNeeded();
  await capture("browse");
  const failure = waitForHttp(page, "POST", /\/api\/v1\/agent-install\/claude-acp$/);
  await page.getByTestId("install-button-claude-acp").click();
  await failure;
  await expect(page.getByRole("alert").filter({ hasText: "Download failed" })).toBeVisible();
  await page.reload();
  const retry = page.getByRole("button", { name: "Retry", exact: true });
  await expect(retry).toBeVisible();
  await capture("retry");
  const retried = waitForHttp(page, "POST", /\/api\/v1\/agent-install\/claude-acp$/);
  const retryRefresh = waitForHttp(page, "GET", /\/api\/v1\/agents\/available$/);
  await retry.click();
  await Promise.all([retried, retryRefresh]);
  await expect(cards).toHaveText([
    "Codex",
    "OpenCode",
    "GitHub Copilot",
    "Antigravity",
    "Grok",
    "Claude",
  ]);
  await expect(page.getByTestId("host-setup-status-claude-acp")).toBeVisible();
  const installed = waitForHttp(page, "POST", /\/api\/v1\/agent-install\/antigravity-acp$/);
  const installRefresh = waitForHttp(page, "GET", /\/api\/v1\/agents\/available$/);
  await install.click();
  await Promise.all([installed, installRefresh]);
  await expect(cards).toHaveText(["Codex", "OpenCode", "GitHub Copilot", "Grok", "Claude"]);
  await page.reload();
  await expect(cards).toHaveText(["Codex", "OpenCode", "GitHub Copilot", "Grok"]);
  await installAntigravityRuntimeFixture(page, "cli");
  await page.goto("/settings/agents");
  await expect(page.getByTestId("host-setup-sign-in-antigravity-acp")).toBeVisible();
  await capture("installed");
}
