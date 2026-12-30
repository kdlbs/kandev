import { expect, type Page } from "@playwright/test";
import type { AgentUpdateStatus } from "../../../lib/api/domains/agent-update-api";
import { agentMenuTrigger } from "../../helpers/agents-settings-menus";
import { installRuntimeUpdateFixture } from "./agent-runtime-update-helpers";

export const LOCAL_PATH = `/opt/homebrew/${"long-installation-directory/".repeat(10)}bin/copilot`;

export async function installCodexIdentityFixture(page: Page) {
  await installRuntimeUpdateFixture(page, {
    agentName: "codex-acp",
    displayName: "Codex",
    packageName: "@agentclientprotocol/codex-acp",
    currentVersion: "2.14.0",
    defaultVersion: "2.14.0",
    latestVersion: "2.14.0",
  });
  await page.route("**/api/v1/agents/discovery", (route) =>
    route.fulfill({
      json: {
        agents: [
          {
            name: "codex-acp",
            supports_mcp: true,
            installation_paths: ["codex"],
            available: true,
            matched_path: "/opt/homebrew/bin/codex",
            cli_version: "0.177.1",
          },
        ],
        total: 1,
      },
    }),
  );
}

export async function installIdentityFixture(page: Page, native = false) {
  const status: AgentUpdateStatus = {
    update_mode: "pinned",
    agent_name: "copilot-acp",
    display_name: "Copilot",
    runtime_id: native ? "native:copilot" : "npm:@github/copilot",
    owner: native ? "external" : "kandev",
    mechanism: native ? "native" : "npm_candidate",
    management: native ? "manual" : "managed",
    source: native ? "native" : "managed",
    package: "@github/copilot",
    default_version: "1.0.88",
    effective_version: "1.0.89",
    current_version: "1.0.70",
    available: true,
    enabled: true,
    auto_update: false,
    auto_update_supported: !native,
    check_state: "unknown",
  };
  const runtime = await installRuntimeUpdateFixture(page, {
    agentName: "copilot-acp",
    displayName: "Copilot",
    packageName: "@github/copilot",
    currentVersion: "1.0.88",
    defaultVersion: "1.0.88",
    statusResponse: [status],
  });
  const agent = {
    name: "copilot-acp",
    display_name: "Copilot",
    supports_mcp: true,
    installation_paths: ["copilot"],
    available: true,
    matched_path: LOCAL_PATH,
    cli_version: "1.0.70",
    capabilities: {
      supports_session_resume: true,
      supports_shell: true,
      supports_workspace_only: false,
    },
    model_config: {
      default_model: "gpt-5",
      available_models: [{ id: "gpt-5", name: "GPT-5" }],
      status: "ok",
    },
    runtime_update: {
      supported: true,
      update_mode: "pinned",
      package: "@github/copilot",
      effective_version: "1.0.88",
      managed_fallback: native,
    },
  };
  for (const endpoint of ["discovery", "available"]) {
    await page.route(`**/api/v1/agents/${endpoint}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ agents: [agent], total: 1 }),
      }),
    );
  }
  return runtime;
}

export async function expectCompactCard(page: Page) {
  const card = page.getByTestId("agent-group-copilot-acp");
  const trigger = agentMenuTrigger(page, "copilot-acp");
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAccessibleName("Actions for Copilot");
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await expect(card.getByTestId("session-runtime-copilot-acp")).toHaveCount(0);
  await expect(card.getByTestId("agent-diagnostics-copilot-acp")).toHaveCount(0);
  return trigger;
}

export async function expectRuntimeDetails(page: Page, native: boolean) {
  const surface = page.getByRole("dialog", { name: "Copilot runtime details" });
  await expect(surface).toBeVisible();
  const summary = surface.getByTestId("session-runtime-copilot-acp");
  await expect(summary).toContainText(native ? "Native CLI" : "Managed by Kandev");
  if (!native) await expect(summary).toContainText("@github/copilot · 1.0.89");
  await expect(summary).not.toContainText("1.0.70");
  await expect(summary).toContainText("For new sessions");

  const diagnostics = surface.getByTestId("agent-diagnostics-copilot-acp");
  await expect(diagnostics).toContainText(LOCAL_PATH);
  await expect(diagnostics.getByTestId("cli-version-copilot-acp")).toHaveText("1.0.70");
  expect(await diagnostics.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(
    true,
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  return surface;
}
