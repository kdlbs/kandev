import { expect, type Page } from "@playwright/test";
import { openRuntimeUpdates } from "../../helpers/agents-settings-menus";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { waitForHttp } from "../../helpers/causal-waits";
import { installRuntimeUpdateFixture } from "./agent-runtime-update-helpers";

const CLAUDE_PACKAGE = "@agentclientprotocol/claude-agent-acp";
const CODEX_PACKAGE = "@openai/codex";
const NOW = "2026-07-26T12:00:00.000Z";

function interactWith(page: Page, mobile: boolean) {
  return async (testId: string) => {
    if (testId === "runtime-updates-button") {
      await openRuntimeUpdates(page, { touch: mobile });
      return;
    }
    const control = page.getByTestId(testId);
    if (mobile) await control.tap();
    else await control.click();
  };
}

function previewWaits(page: Page) {
  return Promise.all([
    waitForHttp(page, "GET", /\/api\/v1\/agent-update\/claude-acp\/preview$/),
    waitForHttp(page, "GET", /\/api\/v1\/agent-update\/codex-app-server\/preview$/),
  ]);
}

export async function installBulkRuntimeFixture(
  page: Page,
  options: { failCodexPreviewOnce?: boolean; failClaudePreviewOnce?: boolean } = {},
) {
  const runtime = await installRuntimeUpdateFixture(page, {
    statusResponse: [
      {
        update_mode: "pinned",
        agent_name: "claude-acp",
        display_name: "Claude",
        runtime_id: `npm:${CLAUDE_PACKAGE}`,
        owner: "kandev",
        mechanism: "npm_candidate",
        management: "managed",
        source: CLAUDE_PACKAGE,
        available: true,
        enabled: true,
        auto_update_supported: true,
        auto_update: false,
        package: CLAUDE_PACKAGE,
        default_version: "0.64.0",
        active_version: "0.62.0",
        effective_version: "0.62.0",
        current_version: "0.62.0",
        latest_version: "0.64.0",
        checked_at: NOW,
        check_state: "update_available",
      },
      {
        update_mode: "pinned",
        agent_name: "codex-app-server",
        display_name: "Codex",
        runtime_id: `npm:${CODEX_PACKAGE}`,
        owner: "kandev",
        mechanism: "npm_candidate",
        management: "managed",
        source: CODEX_PACKAGE,
        available: true,
        enabled: true,
        auto_update_supported: true,
        auto_update: false,
        package: CODEX_PACKAGE,
        default_version: "2.1.0",
        active_version: "2.0.0",
        effective_version: "2.0.0",
        current_version: "2.0.0",
        latest_version: "2.1.0",
        checked_at: NOW,
        check_state: "update_available",
      },
    ],
  });
  let codexSucceeds = false;
  let claudePosts = 0;
  let codexPosts = 0;
  await page.route("**/api/v1/agents/discovery", (route) =>
    route.fulfill({
      json: {
        agents: [
          {
            name: "claude-acp",
            supports_mcp: true,
            installation_paths: ["claude-agent-acp"],
            available: true,
            matched_path: "/usr/local/bin/claude-agent-acp",
          },
          {
            name: "codex-app-server",
            supports_mcp: true,
            installation_paths: ["codex"],
            available: true,
            matched_path: "/usr/local/bin/codex",
          },
        ],
        total: 2,
      },
    }),
  );
  await page.route("**/api/v1/agents/available", (route) =>
    route.fulfill({
      json: {
        agents: [
          {
            name: "claude-acp",
            display_name: "Claude",
            description: "Claude ACP runtime",
            supports_mcp: true,
            installation_paths: ["claude-agent-acp"],
            available: true,
            matched_path: "/usr/local/bin/claude-agent-acp",
            capabilities: {
              supports_session_resume: true,
              supports_shell: true,
              supports_workspace_only: false,
            },
            model_config: {
              default_model: "claude-sonnet-4-6",
              current_model_id: "claude-sonnet-4-6",
              available_models: [
                {
                  id: "claude-sonnet-4-6",
                  name: "Claude Sonnet 4.6",
                  description: "Claude Sonnet 4.6 model",
                  is_default: true,
                  source: "dynamic",
                },
              ],
              supports_dynamic_models: true,
              status: "ok",
            },
            runtime_update: {
              supported: true,
              update_mode: "pinned",
              package: CLAUDE_PACKAGE,
            },
            updated_at: NOW,
          },
          {
            name: "codex-app-server",
            display_name: "Codex",
            description: "Codex ACP runtime",
            supports_mcp: true,
            installation_paths: ["codex"],
            available: true,
            matched_path: "/usr/local/bin/codex",
            capabilities: {
              supports_session_resume: true,
              supports_shell: true,
              supports_workspace_only: false,
            },
            model_config: {
              default_model: "gpt-5",
              current_model_id: "gpt-5",
              available_models: [
                {
                  id: "gpt-5",
                  name: "GPT-5",
                  description: "GPT-5 model",
                  is_default: true,
                  source: "dynamic",
                },
              ],
              supports_dynamic_models: true,
              status: "ok",
            },
            runtime_update: {
              supported: true,
              update_mode: "pinned",
              package: CODEX_PACKAGE,
            },
            updated_at: NOW,
          },
        ],
        tools: [],
        total: 2,
      },
    }),
  );
  let claudePreviewRequests = 0;
  await page.route("**/api/v1/agent-update/claude-acp/preview**", (route) => {
    claudePreviewRequests += 1;
    if (options.failClaudePreviewOnce && claudePreviewRequests === 1) {
      return route.fulfill({
        status: 503,
        json: { error: "Version registry is temporarily unavailable." },
      });
    }
    return route.fulfill({
      json: {
        update_mode: "pinned",
        agent_name: "claude-acp",
        package: CLAUDE_PACKAGE,
        current_version: "0.62.0",
        default_version: "0.64.0",
        active_version: "0.62.0",
        effective_version: "0.62.0",
        target_version: "0.64.0",
        operation: "update",
        available_versions: [
          { version: "0.64.0", latest: true },
          { version: "0.62.0", latest: false },
        ],
        command: ["npm", "exec"],
        command_string: "npm exec",
        reviewed_runtime: {
          runtime_id: `npm:${CLAUDE_PACKAGE}`,
          package: CLAUDE_PACKAGE,
          current_version: "0.62.0",
          effective_version: "0.62.0",
          active_version: "0.62.0",
          source: "managed",
        },
      },
    });
  });
  let codexPreviewRequests = 0;
  await page.route("**/api/v1/agent-update/codex-app-server/preview**", (route) => {
    codexPreviewRequests += 1;
    if (options.failCodexPreviewOnce && codexPreviewRequests === 1) {
      return route.fulfill({
        status: 503,
        json: { error: "Version registry is temporarily unavailable." },
      });
    }
    return route.fulfill({
      json: {
        update_mode: "pinned",
        agent_name: "codex-app-server",
        package: CODEX_PACKAGE,
        current_version: "2.0.0",
        default_version: "2.1.0",
        active_version: "2.0.0",
        effective_version: "2.0.0",
        target_version: "2.1.0",
        operation: "update",
        available_versions: [
          { version: "2.1.0", latest: true },
          { version: "2.0.0", latest: false },
        ],
        command: ["npm", "exec"],
        command_string: "npm exec",
        reviewed_runtime: {
          runtime_id: `npm:${CODEX_PACKAGE}`,
          package: CODEX_PACKAGE,
          current_version: "2.0.0",
          effective_version: "2.0.0",
          active_version: "2.0.0",
          source: "managed",
        },
      },
    });
  });
  await page.route("**/api/v1/agent-update/claude-acp", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    claudePosts += 1;
    return route.fulfill({
      status: 202,
      json: {
        job_id: "bulk-claude-job",
        agent_name: "claude-acp",
        status: "queued",
        operation: "update",
        target_version: "0.64.0",
        started_at: NOW,
      },
    });
  });
  await page.route("**/api/v1/agent-update/codex-app-server", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    codexPosts += 1;
    if (!codexSucceeds) {
      return route.fulfill({
        status: 409,
        json: { error: "runtime changed after review", code: "runtime_review_changed" },
      });
    }
    return route.fulfill({
      status: 202,
      json: {
        job_id: "bulk-codex-job",
        agent_name: "codex-app-server",
        status: "queued",
        operation: "update",
        target_version: "2.1.0",
        started_at: NOW,
      },
    });
  });
  return {
    ...runtime,
    setCodexSucceeds: (value: boolean) => {
      codexSucceeds = value;
    },
    claudePosts: () => claudePosts,
    codexPosts: () => codexPosts,
    async finishClaude() {
      await runtime.emit("agent.update.finished", {
        job_id: "bulk-claude-job",
        agent_name: "claude-acp",
        status: "succeeded",
        operation: "update",
        target_version: "0.64.0",
        started_at: NOW,
        finished_at: NOW,
      });
    },
    async finishCodex() {
      await runtime.emit("agent.update.finished", {
        job_id: "bulk-codex-job",
        agent_name: "codex-app-server",
        status: "succeeded",
        operation: "update",
        target_version: "2.1.0",
        started_at: NOW,
        finished_at: NOW,
      });
    },
  };
}

export async function expectBulkManager(page: Page, mobile: boolean, approvalEnabled = true) {
  const surface = page.getByTestId(mobile ? "runtime-manager-drawer" : "runtime-manager-dialog");
  await expect(surface).toBeVisible();
  await expect(page.getByTestId("runtime-updates-count")).toHaveText("2");
  if (approvalEnabled) await expect(page.getByTestId("runtime-bulk-approve")).toBeEnabled();
  return surface;
}

export async function checkBulkPreviewRecovery(
  page: Page,
  mobile: boolean,
  captureOverview?: () => Promise<void>,
) {
  const runtime = await installBulkRuntimeFixture(page, { failCodexPreviewOnce: true });
  await page.goto("/settings/agents");
  const interact = interactWith(page, mobile);
  const initialPreviews = previewWaits(page);
  await interact("runtime-updates-button");
  await initialPreviews;
  const surface = await expectBulkManager(page, mobile);
  await expect(surface.getByTestId("runtime-bulk-preview-warning")).toHaveCount(0);
  const warning = surface.getByTestId("runtime-preview-failure-codex-app-server");
  await expect(warning).toContainText("Couldn't check this update:");
  await expect(warning).toContainText("Version registry is temporarily unavailable.");
  await expect(warning.getByTestId("runtime-manage-versions-codex-app-server")).toBeVisible();
  await expect(page.getByTestId("runtime-update-codex-app-server")).toHaveCount(0);
  await expect(page.getByTestId("runtime-bulk-select-codex-app-server")).toBeDisabled();
  await expect(page.getByTestId("runtime-bulk-approve")).toHaveText("Update selected (1)");
  const retry = warning.getByTestId("runtime-preview-retry-codex-app-server");
  await expect(retry).toHaveText("Retry check");
  if (mobile) {
    await waitForFiniteAnimations(surface);
    expect((await retry.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)).toBe(false);
  if (captureOverview) {
    await waitForFiniteAnimations(surface);
    await captureOverview();
  }

  const retriedPreviews = previewWaits(page);
  await interact("runtime-preview-retry-codex-app-server");
  await retriedPreviews;
  await expect(warning).toHaveCount(0);
  await expect(page.getByTestId("runtime-bulk-select-codex-app-server")).toBeEnabled();
  await expect(page.getByTestId("runtime-bulk-approve")).toHaveText("Update all (2)");
  expect(runtime.claudePosts()).toBe(0);
  expect(runtime.codexPosts()).toBe(0);
  await interact("runtime-bulk-approve");
  await expect.poll(() => runtime.claudePosts()).toBe(1);
  await expect.poll(() => runtime.codexPosts()).toBe(1);
}

export async function checkBulkPreviewGroupRecovery(
  page: Page,
  mobile: boolean,
  captureOverview?: () => Promise<void>,
) {
  const runtime = await installBulkRuntimeFixture(page, {
    failClaudePreviewOnce: true,
    failCodexPreviewOnce: true,
  });
  await page.goto("/settings/agents");
  const interact = interactWith(page, mobile);
  const initialPreviews = previewWaits(page);
  await interact("runtime-updates-button");
  await initialPreviews;
  const surface = await expectBulkManager(page, mobile, false);
  const warning = surface.getByTestId("runtime-bulk-preview-warning");
  await expect(warning).toContainText("Couldn't prepare 2 updates for bulk updating.");
  await expect(warning).toContainText("Checking does not install updates.");
  await expect(page.getByTestId("runtime-preview-failure-codex-app-server")).toHaveCount(0);
  await expect(page.getByTestId("runtime-preview-failure-claude-acp")).toHaveCount(0);
  await expect(page.getByTestId("runtime-preview-retry-codex-app-server")).toHaveCount(0);
  await expect(page.getByTestId("runtime-preview-retry-claude-acp")).toHaveCount(0);
  await expect(surface.getByTestId("runtime-manager-row-codex-app-server")).toContainText(
    "Version registry is temporarily unavailable.",
  );
  await expect(page.getByTestId("runtime-bulk-select-codex-app-server")).toBeDisabled();
  await expect(page.getByTestId("runtime-bulk-select-claude-acp")).toBeDisabled();
  await expect(page.getByTestId("runtime-bulk-approve")).toBeDisabled();
  const retry = warning.getByTestId("runtime-bulk-retry-preview");
  await expect(retry).toHaveText("Retry checks");
  if (mobile) {
    await waitForFiniteAnimations(surface);
    expect((await retry.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)).toBe(false);
  if (captureOverview) {
    await waitForFiniteAnimations(surface);
    await captureOverview();
  }

  const retriedPreviews = previewWaits(page);
  await interact("runtime-bulk-retry-preview");
  await retriedPreviews;
  await expect(warning).toHaveCount(0);
  await expect(page.getByTestId("runtime-bulk-select-codex-app-server")).toBeEnabled();
  await expect(page.getByTestId("runtime-bulk-select-claude-acp")).toBeEnabled();
  await expect(page.getByTestId("runtime-bulk-approve")).toHaveText("Update all (2)");
  expect(runtime.claudePosts()).toBe(0);
  expect(runtime.codexPosts()).toBe(0);
}
