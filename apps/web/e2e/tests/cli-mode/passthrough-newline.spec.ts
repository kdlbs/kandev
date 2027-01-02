import { type Page } from "@playwright/test";
import { expect, test, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { attachShellInputCapture } from "../../helpers/ws-capture";
import { SessionPage } from "../../pages/session-page";

async function createPassthroughTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<SessionPage> {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("mock-agent is not available in the E2E fixture");
  const profile = await apiClient.createAgentProfile(agent.id, "Shift Enter Passthrough", {
    model: "mock-fast",
    auto_approve: true,
    cli_passthrough: true,
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Passthrough newline input",
    profile.id,
    {
      description: "initial prompt",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForPassthroughLoad();
  await session.waitForPassthroughLoaded();
  return session;
}

// @covers AC-CLI-PASSTHROUGH-NEWLINE-001.1 AC-CLI-PASSTHROUGH-NEWLINE-001.3
test("Shift+Enter adds a line in passthrough and keeps shell input unchanged", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const { frames } = attachShellInputCapture(testPage);
  const passthrough = await createPassthroughTask(testPage, apiClient, seedData);
  await passthrough.passthroughTerminal.click();

  const agentStart = frames.length;
  await testPage.keyboard.press("Shift+Enter");
  await expect.poll(() => frames.slice(agentStart).map((frame) => frame.data)).toContain("\x1b\r");
  expect(frames.slice(agentStart).some((frame) => frame.data === "\r")).toBe(false);

  const shellTask = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Shell newline input",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await testPage.goto(`/t/${shellTask.id}`);
  const shell = new SessionPage(testPage);
  await shell.waitForLoad();
  await shell.waitForChatIdle();
  await shell.expectTerminalShellReady();
  await shell.clickTab("Terminal");
  const shellTerminal = shell.terminal.locator(".xterm:visible").first();
  await shellTerminal.click();
  await shellTerminal.locator(".xterm-helper-textarea").focus();

  const shellStart = frames.length;
  await testPage.keyboard.press("Shift+Enter");
  await expect.poll(() => frames.slice(shellStart).map((frame) => frame.data)).toContain("\r");
  expect(frames.slice(shellStart).some((frame) => frame.data === "\x1b\r")).toBe(false);
});
