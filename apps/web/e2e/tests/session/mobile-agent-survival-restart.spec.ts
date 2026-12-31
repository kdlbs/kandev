import { verifyAutomaticRestartReconciliation } from "../../helpers/restart-reconciliation";
// Filename starts with "mobile-" so this runs on the mobile-chrome project.
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { attachMessageAddCapture } from "../../helpers/ws-capture";
import { attachGatewayTrafficCapture } from "../../helpers/ws-traffic";
import {
  captureSilentRestartSnapshot,
  countSessionMessageAdds,
  expectRestartConversationIdentity,
} from "../../helpers/silent-restart-recovery";
import { SessionPage } from "../../pages/session-page";
import { mockTurnGate } from "../../helpers/mock-turn-gate";

test.use({ trace: "retain-on-failure" });
// The mobile surface uses the same recovery state as desktop. This test keeps
// the touch path in the real session chat while proving that backend restart
// does not replace a surviving worktree agent or expose a recovery action.
test.describe("mobile: agent survival across backend restart", () => {
  test.describe.configure({ retries: 0 });

  test("a worktree session's in-flight turn survives a graceful backend restart", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const traffic = attachGatewayTrafficCapture(testPage);
    const messageAdds = attachMessageAddCapture(testPage);

    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_AGENT_SURVIVAL: "true",
    });

    const turn = mockTurnGate(backend.tmpDir, "Slow response complete");

    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Mobile Agent Survival Restart Task",
        seedData.agentProfileId,
        {
          description: turn.prompt,
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
          executor_profile_id: seedData.worktreeExecutorProfileId,
        },
      );

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await expect(session.chat.getByText(/Started agent|Resumed agent/i)).toBeVisible({
        timeout: 30_000,
      });
      await expect(
        session.chat
          .locator("[data-agent-message-body]")
          .getByText("Queue blocking turn started", { exact: true }),
      ).toBeVisible({
        timeout: 30_000,
      });
      const liveSessionID = (await apiClient.listTaskSessions(task.id)).sessions.find(
        (item) => item.is_primary,
      )?.id;
      expect(liveSessionID).toBeTruthy();
      const beforeRestart = await captureSilentRestartSnapshot(apiClient, task.id, liveSessionID!);
      expect(beforeRestart.agentExecutionId).toBeTruthy();
      const messageAddsBeforeRestart = countSessionMessageAdds(
        messageAdds.frames,
        task.id,
        liveSessionID!,
      );

      await backend.restart();
      await testPage.reload();
      await session.waitForLoad();

      const reattachedTask = await apiClient.getTask(task.id);
      expect(reattachedTask.state).toBe("IN_PROGRESS");
      const reattachedSessions = await apiClient.listTaskSessions(task.id);
      const reattachedSession = reattachedSessions.sessions.find((item) => item.is_primary);
      expect(reattachedSession?.id).toBe(liveSessionID);
      expect(reattachedSession?.state).toBe("RUNNING");
      await expectRestartConversationIdentity({
        page: testPage,
        api: apiClient,
        taskId: task.id,
        snapshot: beforeRestart,
        traffic: traffic.frames,
        expectedState: "RUNNING",
        executionDisposition: "preserved",
      });
      expect(countSessionMessageAdds(messageAdds.frames, task.id, liveSessionID!)).toBe(
        messageAddsBeforeRestart,
      );

      await expect(session.chat.getByText(/Started agent|Resumed agent/i)).toHaveCount(1);
      await session.expectRecoveryActionAbsent("recovery-fresh-button");
      await expect(session.recoveryResumeButton()).toHaveCount(0);
      await turn.release();
      const completion = session.chat
        .locator("[data-agent-message-body]")
        .getByText("Slow response complete", { exact: false });
      await expect(completion).toBeVisible({
        timeout: 30_000,
      });
      await session.waitForChatIdle({ timeout: 15_000 });
      await expect(completion).toHaveCount(1);

      await session.sendMessageViaButton("/e2e:simple-message");
      await session.expectChatResponseVisible("simple mock response", 0, { timeout: 30_000 });
      await session.waitForChatIdle({ timeout: 45_000 });
      expect(countSessionMessageAdds(messageAdds.frames, task.id, liveSessionID!)).toBe(
        messageAddsBeforeRestart + 1,
      );
      await assertNoDocumentHorizontalOverflow(testPage, "mobile agent survival recovery");
    } finally {
      try {
        await turn.release();
      } finally {
        await releaseFeature();
      }
    }
  });
});

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.4
test("slow native restore preserves the conversation and accepts a new instruction", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  await verifyAutomaticRestartReconciliation(testPage, apiClient, seedData, backend, "40s");
});
