import fs from "node:fs";
import path from "node:path";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { openTaskSession, waitForSessionDone, waitForSessionState } from "../../helpers/session";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";

type AcceptedLaunchOptions = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  tmpDir: string;
  testInfo: TestInfo;
  mobile: boolean;
};

/**
 * Holds each Git call that validates the reused workspace. `advance` arms the
 * next hold before it releases the current one, so the launch moves one call at
 * a time.
 */
function holdWorkspaceValidation(tmpDir: string) {
  const gateFile = path.join(tmpDir, "git-delay-ms");
  const gateDir = fs.mkdtempSync(path.join(tmpDir, "accepted-launch-"));
  let step = 0;
  const startedFile = () => path.join(gateDir, `started-${step}`);
  const releaseFile = () => path.join(gateDir, `release-${step}`);
  const arm = () => {
    // Rename so a concurrent Git call never reads a partial configuration.
    const pending = path.join(gateDir, "gate.json");
    fs.writeFileSync(
      pending,
      JSON.stringify({
        startedFile: startedFile(),
        releaseFile: releaseFile(),
        subcommand: "rev-parse",
        requiredArgs: ["--git-common-dir"],
      }),
    );
    fs.renameSync(pending, gateFile);
  };
  arm();
  return {
    held: () => fs.existsSync(startedFile()),
    advance: () => {
      const release = releaseFile();
      step += 1;
      arm();
      fs.writeFileSync(release, "release");
    },
    release: () => {
      fs.rmSync(gateFile, { force: true });
      fs.writeFileSync(releaseFile(), "release");
    },
  };
}

async function createFailingStartProfile(apiClient: ApiClient) {
  const { agents } = await apiClient.listAgents();
  const mockAgent = agents.find((agent) => agent.name === "mock-agent");
  if (!mockAgent) throw new Error("mock-agent is unavailable in the E2E profile");
  return apiClient.createAgentProfile(mockAgent.id, `Accepted launch ${Date.now().toString(36)}`, {
    model: "mock-fast",
    env_vars: [{ key: "E2E_MOCK_AGENT_FAIL_INITIALIZE", value: "true" }],
  });
}

async function localExecutorProfileId(apiClient: ApiClient): Promise<string> {
  const { executors } = await apiClient.listExecutors();
  const profileId = executors.find((executor) => executor.type === "local")?.profiles?.[0]?.id;
  if (!profileId) throw new Error("No local executor profile available in test fixtures");
  return profileId;
}

/**
 * Starts a second agent whose workspace validation is held, then lets its
 * startup fail. The dialog must close while the launch is held, and the new
 * session must own the prompt, the progress, and the failure.
 */
export async function expectAcceptedLaunchLifecycle(options: AcceptedLaunchOptions): Promise<void> {
  const { page, apiClient, seedData, tmpDir, testInfo, mobile } = options;
  const surface = mobile ? "phone" : "desktop";
  const prCapture = new PrAssetCapture(page, testInfo.file);
  const prompt = `Check the accepted launch ${Date.now().toString(36)}`;
  const profile = await createFailingStartProfile(apiClient);
  let gate: ReturnType<typeof holdWorkspaceValidation> | undefined;
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Accepted Launch Task ${surface}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: await localExecutorProfileId(apiClient),
      },
    );
    const firstSessionId = task.session_id;
    if (!firstSessionId) throw new Error("createTaskWithAgent did not return a session_id");
    await waitForSessionDone(apiClient, task.id, firstSessionId, "Waiting for first session");

    const session = await openTaskSession(page, task.id);
    await session.waitForChatIdle({ timeout: 30_000 });
    if (mobile) await session.openMobileNewSessionDialog();
    else await session.openNewSessionDialog();
    await session.newSessionDialogPage.selectProfile(profile.name, mobile);
    await session.newSessionPromptInput().fill(prompt);

    gate = holdWorkspaceValidation(tmpDir);
    const start = session.newSessionStartButton();
    if (mobile) await start.tap();
    else await start.click();

    await expect(session.newSessionDialog()).not.toBeVisible({ timeout: 10_000 });
    // The phone sessions sheet must not keep covering the new session.
    if (mobile) await expect(page.getByTestId("mobile-launch-session")).not.toBeVisible();
    await expect
      .poll(gate.held, { timeout: 30_000, message: "the launch should reach the held command" })
      .toBe(true);
    const { sessions } = await apiClient.listTaskSessions(task.id);
    expect(sessions).toHaveLength(2);
    const launched = sessions.find((entry) => entry.id !== firstSessionId)!;

    const chat = session.activeChat();
    const bubble = chat.getByTestId("user-message-bubble").filter({ hasText: prompt });
    await expect(chat).toHaveAttribute("data-session-id", launched.id);
    await expect(bubble).toHaveCount(1);
    const heldGate = gate;
    const progress = chat.getByTestId("prepare-progress-panel");
    await expect
      .poll(
        async () => {
          if (await progress.isVisible()) return true;
          if (heldGate.held()) heldGate.advance();
          return false;
        },
        { timeout: 30_000, message: "the held preparation should show its progress" },
      )
      .toBe(true);
    await expect(progress).toHaveAttribute("data-status", "preparing");
    await expect(bubble).toHaveCount(1);
    await page.screenshot({ path: testInfo.outputPath(`${surface}-preparing.png`) });
    await prCapture.screenshot(`${surface}-preparing`, {
      caption: `${surface === "phone" ? "Phone" : "Desktop"} session while the accepted launch prepares`,
    });

    gate.release();
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: launched.id,
      expectedState: "FAILED",
      message: "The accepted launch should record its startup failure",
      timeout: 60_000,
    });
    await expect(session.newSessionDialog()).not.toBeVisible();
    const failedSession = (await apiClient.getTaskSession(launched.id)).session;
    expect(failedSession.error_message ?? "").toContain("could not start");
    await expect(chat).toHaveAttribute("data-session-id", launched.id);
    await expect(bubble).toHaveCount(1);
    const recoveryCard = chat.getByTestId("session-recovery-card");
    await expect(recoveryCard).toBeVisible();
    await expect(recoveryCard).toContainText("could not start");
    await expect(session.recoveryFreshButton()).toBeEnabled();
    await expect(session.recoveryRestoreWorkspaceButton()).toBeEnabled();

    await page.reload();
    await session.waitForLoad();
    if (mobile) {
      // A phone reload opens the primary session; desktop restores its open tab.
      await page.getByTestId("mobile-sessions-pill").tap();
      await page.getByTestId(`mobile-session-row-${launched.id}`).tap();
      await expect(page.getByTestId("mobile-launch-session")).not.toBeVisible();
    }
    await expect(chat).toHaveAttribute("data-session-id", launched.id);
    await expect(bubble).toHaveCount(1);
    await expect(recoveryCard).toContainText("could not start", { timeout: 30_000 });
    await expect(session.recoveryFreshButton()).toBeEnabled();
    await expect(session.recoveryRestoreWorkspaceButton()).toBeEnabled();
    await page.screenshot({ path: testInfo.outputPath(`${surface}-failed.png`) });
    await prCapture.screenshot(`${surface}-failed`, {
      caption: `${surface === "phone" ? "Phone" : "Desktop"} session after startup fails`,
    });
  } finally {
    gate?.release();
    await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
    prCapture.flush();
  }
}
