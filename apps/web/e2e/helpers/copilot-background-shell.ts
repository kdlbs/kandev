import { randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../fixtures/test-base";
import { SessionPage } from "../pages/session-page";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

/** A Copilot turn that posts its final message while a shell keeps it open. */
export function registerCopilotBackgroundShellTest() {
  // @covers AC-AGENTS-AGENT-STALL-RECOVERY-001.3
  // @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1
  // @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2
  // @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.4
  test("a background shell explains the open Copilot turn", async ({
    backend,
    testPage,
    apiClient,
    seedData,
    isMobile,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const releaseEnvironment = await backend.useEnv({
      KANDEV_E2E_MOCK_COPILOT: "true",
      KANDEV_E2E_PROMPT_STALL_TIMEOUT: "1s",
    });
    const releasePath = path.join(backend.tmpDir, `copilot-shell-${randomUUID()}.release`);
    let profileId: string | undefined;
    let taskId: string | undefined;
    try {
      const { agents } = await apiClient.listAgents();
      const copilot = agents.find((agent) => agent.name === "copilot-acp");
      if (!copilot) throw new Error("The mock Copilot agent is unavailable");
      const profile = await apiClient.createAgentProfile(copilot.id, "Copilot background shell", {
        model: "mock-fast",
        auto_fallback: false,
        env_vars: [{ key: "E2E_MOCK_COPILOT_BACKGROUND_SHELL_RELEASE", value: releasePath }],
      });
      profileId = profile.id;
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Copilot background shell",
        profile.id,
        {
          description: "/e2e:copilot-background-shell",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      taskId = task.id;
      const sessionId = task.session_id;
      if (!sessionId) throw new Error("The Copilot task has no session ID");

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const chat = session.activeChat();
      const notice = chat.getByTestId("running-action-notice");
      const chip = testPage.getByTestId("background-work-chip");
      const expectOpenTurn = async () => {
        await expect(chat.getByText("All requested work is pushed.", { exact: true })).toBeVisible({
          timeout: 45_000,
        });
        await expect(notice).toHaveCount(1);
        await expect(notice).toContainText("Still waiting on a background command.");
        await expect(chip).toHaveCount(1);
        await expect(chip).toContainText("1");
      };
      await expectOpenTurn();
      await testPage.reload();
      await session.waitForLoad();
      await expectOpenTurn();
      expect((await apiClient.getTaskSession(sessionId)).session.state).toBe("RUNNING");
      if (isMobile) {
        const cancelBox = await notice.getByTestId("stall-cancel-turn-button").boundingBox();
        expect(Math.round(cancelBox!.height)).toBeGreaterThanOrEqual(44);
      }
      await assertNoDocumentHorizontalOverflow(testPage);
      await prCapture.screenshot(`${isMobile ? "phone" : "desktop"}-copilot-background-shell`, {
        caption: "The notice and Background count explain a Copilot turn that is still open.",
      });

      if (isMobile) await chip.tap();
      else await chip.click();
      await expect(testPage.getByTestId("background-work-summary-list")).toContainText(
        /check-remote|Check the remote/,
      );
      if (isMobile) await testPage.getByTestId("background-work-summary-close").tap();
      else await testPage.keyboard.press("Escape");
      await expect(testPage.getByTestId("background-work-summary-list")).toHaveCount(0);

      // Leave the desktop popover open so the job fails while it holds focus.
      if (!isMobile) {
        await chip.click();
        await expect(testPage.getByTestId("background-work-summary-list")).toBeVisible();
      }
      fs.writeFileSync(releasePath, "release");
      if (!isMobile) {
        await expect(testPage.getByTestId("background-work-summary-list")).toHaveCount(0, {
          timeout: 30_000,
        });
        await expect(chat.locator(".tiptap.ProseMirror")).toBeFocused();
      }
      await expect(
        chat.getByText("The remote check failed with exit code 3.", { exact: true }),
      ).toBeVisible();
      const { messages } = await apiClient.listSessionMessages(sessionId);
      const shellCall = messages.find(
        (message) => message.metadata?.tool_call_id === "copilot-shell-launch",
      );
      expect(shellCall?.metadata).toMatchObject({
        status: "error",
        normalized: { shell_exec: { output: { exit_code: 3 } } },
      });
      const shellGroup = chat.getByTestId("activity-toggle").filter({ hasText: "Ran 1 command" });
      await expect(shellGroup).toHaveCount(1);
      await shellGroup.click();
      await expect(chat.getByTestId("tool-execute-exit-code")).toHaveText("Exit code 3");
      await prCapture.screenshot(`${isMobile ? "phone" : "desktop"}-copilot-shell-exit`, {
        caption: "The Copilot shell's reported exit code appears on its original chat card.",
      });
      await session.waitForChatIdle({ timeout: 30_000 });
      await expect(notice).toHaveCount(0);
      await expect(chip).toHaveCount(0);
      await expect(testPage.getByTestId("background-work-summary-list")).toHaveCount(0);
      await prCapture.screenshot(`${isMobile ? "phone" : "desktop"}-failed-job-no-chip`, {
        caption:
          "After the job fails, the chat card keeps the result and the composer has no chip.",
      });
      expect((await apiClient.listSessionTurns(sessionId)).turns).toHaveLength(1);
    } finally {
      fs.writeFileSync(releasePath, "release");
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
      fs.rmSync(releasePath, { force: true });
      await releaseEnvironment();
    }
  });
}
