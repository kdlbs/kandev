import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";

const resumeMessage =
  "You were stopped because disk space ran low. Space is available again. Check the state of any command that was running, then continue.";

test.describe("low disk automatic continuation", () => {
  test.describe.configure({ retries: 0 });

  test("continues the same conversation once after storage recovers", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(240_000);
    const capacityPath = path.join(backend.tmpDir, `low-disk-capacity-${Date.now()}.json`);
    const writeCapacity = (availableBytes: number) =>
      fs.writeFileSync(
        capacityPath,
        JSON.stringify({ total_bytes: 1_073_741_824, available_bytes: availableBytes }),
      );
    writeCapacity(1_073_741_824);

    try {
      const { agents } = await apiClient.listAgents();
      const mockAgent = agents.find((agent) => agent.name === "mock-agent");
      if (!mockAgent) throw new Error("mock-agent is not available in the e2e profile");
      const profile = await apiClient.createAgentProfile(mockAgent.id, "Low disk resume fixture", {
        model: "mock-fast",
        cli_passthrough: false,
        env_vars: [{ key: "E2E_MOCK_AGENT_DISK_CAPACITY_FILE", value: capacityPath }],
      });

      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Low disk resume",
        profile.id,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      const session = await openTaskSession(testPage, task.id);
      await expect(session.chat.getByText("simple mock response", { exact: false })).toBeVisible({
        timeout: 45_000,
      });
      await session.waitForChatIdle({ timeout: 30_000 });

      const interruptedPrompt = "/slow 12s";
      await session.sendMessage(interruptedPrompt);
      await expect(session.chat.getByText("Running slow response", { exact: false })).toBeVisible({
        timeout: 20_000,
      });
      writeCapacity(61 * 1024 * 1024);

      const { sessions } = await apiClient.listTaskSessions(task.id);
      const sessionId = sessions[0]?.id;
      if (!sessionId) throw new Error("task session was not created");
      await expect
        .poll(
          async () => {
            const { session: current } = await apiClient.getTaskSession(sessionId);
            return current.metadata?.low_disk_resume !== undefined;
          },
          { timeout: 35_000 },
        )
        .toBe(true);
      writeCapacity(1_073_741_824);

      await expect(session.chat.getByText(resumeMessage, { exact: true })).toBeVisible({
        timeout: 130_000,
      });
      await expect(session.chat.getByText(resumeMessage, { exact: true })).toHaveCount(1);
      await expect(session.chat.getByText(interruptedPrompt, { exact: true })).toHaveCount(1);
      await session.waitForChatIdle({ timeout: 30_000 });

      await testPage.reload();
      await session.waitForLoad();
      await expect(session.chat.getByText(resumeMessage, { exact: true })).toHaveCount(1);
      await expect(session.chat.getByText(interruptedPrompt, { exact: true })).toHaveCount(1);
    } finally {
      fs.rmSync(capacityPath, { force: true });
    }
  });
});
