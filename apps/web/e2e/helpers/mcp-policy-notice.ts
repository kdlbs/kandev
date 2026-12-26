import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

async function openPolicyNotice(page: Page) {
  const more = page.getByTestId("phone-composer-more");
  const trigger = page.getByTestId("mcp-status-trigger");
  const badge = page.getByTestId("mcp-policy-badge");
  await expect(badge).toBeVisible();
  await expect(page.getByTestId("mcp-policy-notice")).toHaveCount(0);
  if (await more.isVisible()) {
    await expect(more).toHaveAccessibleDescription(/MCP Policy/);
    await more.tap();
    await expect(trigger.getByTestId("mcp-policy-row-warning")).toBeVisible();
  } else {
    await expect(trigger).toHaveAccessibleDescription(/MCP Policy/);
  }
  await trigger.click();
  const notice = page.getByTestId("mcp-server-explorer").getByTestId("mcp-policy-notice");
  await expect(notice).toBeVisible();
  return notice;
}

export async function checkMcpPolicyNotice(page: Page, api: ApiClient, seed: SeedData) {
  const { executors } = await api.listExecutors();
  const local = executors.find(({ type }) => type === "local" || type === "local_pc");
  if (!local) throw new Error("Missing local executor");
  const denied = "transport-" + "docs".repeat(18);
  const previous = await api.getMCPSelections("profile", seed.agentProfileId, seed.workspaceId);
  const profile = await api.createExecutorProfile(local.id, {
    name: "Restricted MCP",
    mcp_policy: JSON.stringify({ allow_sse: false, denylist_servers: [denied] }),
  });
  const definitions = [];
  try {
    for (const name of [denied, "atlas-docs", "provider-http"]) {
      definitions.push(
        await api.createMCPServer(seed.workspaceId, {
          runtime_name: name,
          display_name: name,
          source: "custom",
          execution_mode: "remote",
          transport: name === "provider-http" ? "streamable_http" : "sse",
          configuration: {
            url: "https://private.invalid/fixture",
            headers: { "X-Test": "header-canary" },
          },
        }),
      );
    }
    await api.replaceMCPSelections(
      "profile",
      seed.agentProfileId,
      seed.workspaceId,
      definitions.map((item) => item.id),
    );
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Check MCP policy",
      seed.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
        executor_profile_id: profile.id,
      },
    );
    await page.goto(`/t/${task.id}`);
    const chat = new SessionPage(page);
    await chat.waitForLoad();
    await chat.waitForChatIdle({ timeout: 30_000 });
    const notice = await openPolicyNotice(page);
    await expect(notice.getByRole("listitem").filter({ hasText: denied })).toContainText(
      "Blocked server name",
    );
    await expect(notice.getByRole("listitem").filter({ hasText: "atlas-docs" })).toContainText(
      "Blocked transport",
    );
    await expect(notice).toContainText("MCP Policy in the executor profile");
    await expect(notice).not.toContainText(/provider-http|private.invalid|header-canary/);
    await assertNoDocumentHorizontalOverflow(page);
    expect(await notice.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    await page.getByTestId("mcp-explorer-close").click();
    await expect(notice).toHaveCount(0);
    await chat.sendMessageViaButton("/e2e:simple-message");
    await expect(
      page.getByText("This is a simple mock response for e2e testing.", { exact: true }),
    ).toHaveCount(2);
    await expect(page.getByTestId("mcp-policy-badge")).toHaveCount(1);
    await page.reload();
    await chat.waitForLoad();
    await openPolicyNotice(page);
    await expect(notice).toHaveCount(1);
    await expect(notice).toContainText("atlas-docs");
  } finally {
    await api.replaceMCPSelections(
      "profile",
      seed.agentProfileId,
      seed.workspaceId,
      previous.definition_ids,
    );
    await api.deleteExecutorProfile(profile.id);
    for (const definition of definitions) {
      await api.deleteMCPServer(seed.workspaceId, definition.id, definition.revision);
    }
  }
}
