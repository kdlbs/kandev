import { expect, type Page, type Response } from "@playwright/test";
import type {
  Agent,
  ListAvailableAgentsResponse,
  ModelConfig,
} from "../../../lib/types/http-agents";
import { openProfileRow } from "../../helpers/agent-profile-page";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const opencodeAgentName = "opencode-acp";
const opencodeModelId = "opencode-go/test-model";

export type OpenCodeSavedLoginFixture = {
  agentName: string;
  profileId: string;
};

export async function createOpenCodeSavedLoginFixture(
  apiClient: ApiClient,
): Promise<OpenCodeSavedLoginFixture> {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("mock-agent is missing from the E2E agent catalog");

  const profile = await apiClient.createAgentProfile(agent.id, "OpenCode saved login warning", {
    model: opencodeModelId,
    env_vars: [{ key: "OPENCODE_API_KEY", value: "e2e-placeholder-key" }],
  });
  return { agentName: opencodeAgentName, profileId: profile.id };
}

export async function installOpenCodeSavedLoginProbe(page: Page, agentName: string) {
  const modelConfig: ModelConfig = {
    default_model: opencodeModelId,
    available_models: [{ id: opencodeModelId, name: "OpenCode Go test model", is_default: true }],
    current_model_id: opencodeModelId,
    available_modes: [{ id: "build", name: "Build" }],
    current_mode_id: "build",
    available_commands: [],
    config_options: [],
    supports_dynamic_models: true,
    status: "ok",
  };

  await page.route("**/api/v1/agents**", async (route) => {
    const { pathname } = new URL(route.request().url());
    if (
      route.request().method() !== "GET" ||
      (pathname !== "/api/v1/agents" && pathname !== "/api/v1/agents/available")
    ) {
      await route.continue();
      return;
    }

    const response = await route.fetch();
    if (pathname === "/api/v1/agents/available") {
      const body = (await response.json()) as ListAvailableAgentsResponse;
      await route.fulfill({
        response,
        json: {
          ...body,
          agents: body.agents.map((agent) =>
            agent.name === "mock-agent"
              ? {
                  ...agent,
                  name: agentName,
                  display_name: "OpenCode",
                  model_config: modelConfig,
                }
              : agent,
          ),
        },
      });
      return;
    }

    const body = (await response.json()) as { agents: Agent[]; total: number };
    await route.fulfill({
      response,
      json: {
        ...body,
        agents: body.agents.map((agent) =>
          agent.name === "mock-agent"
            ? {
                ...agent,
                name: agentName,
                profiles: agent.profiles.map((profile) => ({
                  ...profile,
                  agent_display_name: "OpenCode",
                  agentDisplayName: "OpenCode",
                })),
              }
            : agent,
        ),
      },
    });
  });

  const probePattern = new RegExp(`/api/v1/agent-models/${agentName}/probe$`);
  await page.route(probePattern, async (route) => {
    const request = route.request().postDataJSON() as { refresh?: boolean } | undefined;
    const refresh = request?.refresh === true;
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        agent_name: agentName,
        status: "ok",
        models: [{ id: opencodeModelId, name: "OpenCode Go test model" }],
        current_model_id: opencodeModelId,
        modes: [{ id: "build", name: "Build" }],
        current_mode_id: "build",
        context_revision: refresh ? "saved-login-refresh" : "saved-login-initial",
        error: null,
        ...(refresh ? {} : { overridden_env_key: "OPENCODE_API_KEY" }),
      }),
    });
  });

  await page.route(new RegExp(`/api/v1/agent-models/${agentName}/resolve$`), async (route) => {
    const request = route.request().postDataJSON() as { model: string };
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        agent_name: agentName,
        model: request.model,
        status: "ok",
        config_options: [],
        error: null,
      }),
    });
  });
}

export async function exerciseOpenCodeSavedLoginWarning(
  page: Page,
  fixture: OpenCodeSavedLoginFixture,
  isPhone: boolean,
  capture?: { capturing: boolean; screenshot: (name: string) => Promise<void> },
) {
  const probePattern = new RegExp(`/api/v1/agent-models/${fixture.agentName}/probe$`);
  const initialProbe = page.waitForResponse((response) => isProbe(response, probePattern, false));
  await page.goto(`/settings/agents/${fixture.agentName}/profiles/${fixture.profileId}`);
  await initialProbe;

  const warning = page.getByTestId("opencode-saved-login-warning");
  await expect(page.getByTestId("profile-name-input")).toBeVisible();
  await expect(warning).toBeVisible();
  await expect(warning).toContainText("OpenCode can use your saved login instead of this key");
  await expect(warning).toContainText("OPENCODE_API_KEY");
  await expect(warning).toContainText("XDG_DATA_HOME");
  await expect
    .poll(() =>
      warning
        .locator("code")
        .evaluateAll((names) => names.map((name) => name.getClientRects().length)),
    )
    .toEqual([1, 1]);
  if (capture?.capturing)
    await capture.screenshot("opencode-saved-login-warning", { fullPage: isPhone });
  if (isPhone) await assertNoDocumentHorizontalOverflow(page, "OpenCode saved-login warning");

  await page.getByTestId("profile-name-input").fill("OpenCode saved login warning edited");
  const save = page.getByRole("button", { name: /^Save(?: changes)?$/i }).first();
  await expect(save).toBeEnabled();
  await expect(warning).toBeVisible();

  await openProfileRow(page, "profile-env-vars-row", { touch: isPhone });
  const envRow = page.getByTestId("env-var-row-0");
  await expect(envRow).toHaveCount(1);
  await envRow.getByRole("textbox").first().fill("OPENCODE_API_KEY_FOR_ANOTHER_ACCOUNT");
  await expect(warning).toHaveCount(0);

  const refreshedProbe = page.waitForResponse((response) => isProbe(response, probePattern, true));
  const refresh = page.getByTestId("profile-refresh-capabilities");
  if (isPhone) await refresh.tap();
  else await refresh.click();
  await refreshedProbe;
  await expect(warning).toHaveCount(0);
  if (isPhone)
    await assertNoDocumentHorizontalOverflow(page, "OpenCode saved-login warning refresh");
}

function isProbe(response: Response, pattern: RegExp, refresh: boolean) {
  if (!pattern.test(new URL(response.url()).pathname) || response.request().method() !== "POST") {
    return false;
  }
  try {
    return (
      ((response.request().postDataJSON() as { refresh?: boolean }).refresh === true) === refresh
    );
  } catch {
    return false;
  }
}
