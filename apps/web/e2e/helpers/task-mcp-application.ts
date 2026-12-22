import { expect, type Page, type TestInfo } from "@playwright/test";
import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import type { BuiltinMCPSessionView } from "@/lib/types/builtin-mcp";
import { SessionPage } from "../pages/session-page";
import { openComposerMCP } from "./mcp-composer";
import { activate, builtinView, chooseBuiltin } from "./builtin-mcp-management";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

// Native provider continuity is proved separately by the pinned backend conformance test.
// This test drives saved intent through the real backend and injects later receipt views.
export async function checkTaskMCPApplication(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  touch: boolean,
  info: TestInfo,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "MCP application status",
    seed.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  await page.goto(`/t/${task.id}`);
  const sessionPage = new SessionPage(page);
  await sessionPage.waitForLoad();
  await sessionPage.waitForChatIdle({ timeout: 30_000 });
  await openComposerMCP(page);
  const explorer = page.getByTestId("mcp-server-explorer");
  await activate(explorer.getByTestId("mcp-customize-tab"), touch);
  await activate(explorer.getByTestId("builtin-mcp-package-configuration"), touch);
  await chooseBuiltin(page, "configuration", "On", touch);
  const progress = page.getByTestId("mcp-composer-progress");
  await checkSavingProgress(page, task.id, touch);
  await expect
    .poll(
      async () => (await builtinView(api, "tasks", task.id)).preferences?.packages.configuration,
    )
    .toBe("on");
  const feedback = explorer.getByTestId("builtin-mcp-application");
  await expect(feedback).toHaveAttribute("data-state", "pending");
  await expect(feedback.getByRole("status")).toContainText("Saved");
  const { sessions } = await api.listTaskSessions(task.id);
  const session = sessions.find((s) => s.is_primary)!;
  const response = await api.rawRequest("GET", `/api/v1/task-sessions/${session.id}/mcp-built-in`);
  const saved: BuiltinMCPSessionView = await response.json();
  expect(saved.application).toBeDefined();
  let current = applicationView(saved, "starting");
  let retries = 0;
  await page.route(`**/api/v1/task-sessions/${session.id}/mcp-built-in`, (route) =>
    route.fulfill({ json: current }),
  );
  await page.route(`**/api/v1/task-sessions/${session.id}/mcp-built-in/retry`, async (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({
      version: 1,
      request_id: saved.application!.request_id,
      expected_row_version: current.application!.row_version,
    });
    retries++;
    current = applicationView(saved, "verifying");
    await route.fulfill({ json: current });
  });
  await page.keyboard.press("Escape");
  await expect(progress).toHaveAttribute("data-phase", "restarting", { timeout: 10000 });
  await expect(explorer).toBeHidden();
  await expect(progress).toContainText("queue");
  if (!touch) {
    await expect(page.getByTestId("mcp-status-trigger")).toBeFocused();
    await expect(page.getByTestId("mcp-status-popover").first()).toBeHidden();
  }
  const editor = await sessionPage.composerReady();
  await editor.fill("Draft during the MCP update");
  await expect(page.getByTestId("mcp-progress-marker")).toBeVisible();
  if (touch) {
    await page.setViewportSize({ width: 320, height: 760 });
    const box = (await progress.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(44);
    expect(box.x + box.width).toBeLessThanOrEqual(320);
    expect(await progress.evaluate((button) => button.scrollHeight <= button.clientHeight)).toBe(
      true,
    );
    await assertNoDocumentHorizontalOverflow(page, "MCP composer progress");
  }
  await page
    .getByTestId("chat-input-area")
    .screenshot({ path: info.outputPath("mcp-progress.png") });
  current = applicationView(saved, "failed");
  await expect(progress).toHaveAttribute("data-phase", "failed");
  await activate(progress, touch);
  await expect(explorer.getByTestId("mcp-connections-tab")).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(feedback).toHaveAttribute("data-state", "failed");
  await checkRetry(page, touch, info);
  await expect(progress).toHaveAttribute("data-phase", "verifying");
  expect(retries).toBe(1);
  current = applicationView(saved, "applied");
  await expect(progress).toHaveAttribute("data-phase", "applied");
  await expect(progress).toHaveCount(0, { timeout: 6000 });
  await expect(editor).toContainText("Draft during the MCP update");
  await openComposerMCP(page);
  await expect(feedback).toHaveAttribute("data-state", "applied");
  await expect(feedback).toContainText("saved settings");
  await expect(explorer.getByTestId("builtin-mcp-application-retry")).toHaveCount(0);
  await activate(explorer.getByTestId("mcp-connections-tab"), touch);
  const configuration = explorer.getByRole("button", { name: /kandev-configuration/ });
  await activate(configuration, touch);
  await expect(explorer).toContainText("get_settings_kandev");
  await assertNoDocumentHorizontalOverflow(page, "MCP application applied catalog");
  await explorer.screenshot({ path: info.outputPath("mcp-application-applied.png") });
  if (!touch) {
    await page.keyboard.press("Escape");
    const trigger = page.getByTestId("mcp-status-trigger");
    await expect(trigger).toBeFocused();
    const catalog = page.getByTestId("mcp-tooltip-server-kandev-configuration").first();
    await page.mouse.move(0, 0);
    await trigger.blur();
    await trigger.hover();
    await expect(catalog).toBeVisible();
    await page.mouse.move(0, 0);
    await expect(catalog).toBeHidden();
    await trigger.focus();
    await expect(catalog).toBeVisible();
  }
  expect((await builtinView(api, "tasks", task.id)).preferences?.packages.configuration).toBe("on");
  current = {
    ...current,
    provider_binding: { ...current.provider_binding!, catalog: {}, catalog_unverified: true },
  };
  await page.reload();
  await sessionPage.waitForLoad();
  await openComposerMCP(page);
  await activate(explorer.getByTestId("mcp-connections-tab"), touch);
  await expect(feedback).toContainText("Installed tools are unverified");
  await expect(explorer).not.toContainText("get_settings_kandev");
  await expect(explorer).toContainText("Delivered, connection unverified");
  await assertNoDocumentHorizontalOverflow(page, "MCP configuration accepted");
  await explorer.screenshot({ path: info.outputPath("mcp-unverified.png") });
}
function applicationView(
  saved: BuiltinMCPSessionView,
  stage: "starting" | "failed" | "verifying" | "applied",
): BuiltinMCPSessionView {
  const applied = stage === "applied";
  const manifest = saved.desired!;
  const catalog = Object.fromEntries(
    manifest.packages.map((id) => [
      id === "core" ? "kandev" : `kandev-${id}`,
      [id === "configuration" ? "get_settings_kandev" : "step_complete_kandev"],
    ]),
  );
  return {
    ...saved,
    provider_available: applied,
    can_retry_application: stage === "failed",
    application: { ...saved.application!, stage },
    provider_binding: applied
      ? {
          session_id: saved.session_id,
          manifest,
          catalog,
          accepted_at: "2026-11-16T21:00:00Z",
          scope: {
            binding_id: "receipt-current",
            execution_id: saved.execution_id!,
            helper_id: "helper",
            process_generation: 2,
            harness_generation: 1,
            profile_digest: "a".repeat(64),
          },
        }
      : undefined,
  };
}

async function checkSavingProgress(page: Page, taskId: string, touch: boolean) {
  const explorer = page.getByTestId("mcp-server-explorer");
  const progress = page.getByTestId("mcp-composer-progress");
  const release = Promise.withResolvers<void>();
  const savePath = `**/tasks/${taskId}/mcp-built-in/preferences`;
  await page.route(
    savePath,
    async (route) => {
      await release.promise;
      await route.continue();
    },
    { times: 1 },
  );
  try {
    await activate(explorer.getByTestId("builtin-mcp-save"), touch);
    await page.keyboard.press("Escape");
    await expect(progress).toHaveAttribute("data-phase", "saving");
    await expect(explorer).toBeHidden();
    await activate(progress, touch);
  } finally {
    release.resolve();
  }
}

async function checkRetry(page: Page, touch: boolean, info: TestInfo) {
  const explorer = page.getByTestId("mcp-server-explorer");
  const feedback = explorer.getByTestId("builtin-mcp-application");
  const retry = explorer.getByTestId("builtin-mcp-application-retry");
  if (touch) {
    for (const width of [320, 393, 767, 768, 900]) {
      await page.setViewportSize({ width, height: 852 });
      if (!(await explorer.isVisible())) await openComposerMCP(page);
      await expect(retry).toBeVisible();
      await expect
        .poll(() => retry.evaluate((element) => element.getBoundingClientRect().height))
        .toBeGreaterThanOrEqual(44);
      await assertNoDocumentHorizontalOverflow(page, `MCP application Retry ${width}`);
    }
    await page.setViewportSize({ width: 393, height: 852 });
    if (!(await explorer.isVisible())) await openComposerMCP(page);
    await expect(retry).toBeVisible();
  }
  await explorer.screenshot({ path: info.outputPath("mcp-application-failed.png") });
  if (touch) {
    await activate(retry, touch);
    await expect(feedback).toHaveAttribute("data-state", "applying");
    await page.keyboard.press("Escape");
  } else {
    await page.keyboard.press("Escape");
    await activate(
      page.getByTestId("chat-input-area").getByRole("button", { name: "Retry", exact: true }),
      touch,
    );
  }
}
