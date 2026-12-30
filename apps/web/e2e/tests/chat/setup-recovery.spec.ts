import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  createMcpRecoveryFixture,
  destroyMcpRecoveryTerminals,
  E2E_MCP_SERVER_ID,
  installAgentMcpRecoveryRoutes,
} from "../../helpers/agent-mcp-preparation";
import {
  FRESH_REMOTE_FAILURE_ERROR,
  FRESH_REMOTE_FAILURE_PREPARE_OUTPUT,
  seedFailedSiblingSession,
  seedFreshRemoteFailureTask,
} from "../../helpers/remote-failure-fixture";
import { waitForSessionDone, waitForWorkspacePath } from "../../helpers/session";

import { openQuickChatSetup, selectAgentIfNeeded } from "./quick-chat-helpers";
import { checkRecoveryNoticeAction } from "../../helpers/recovery-notice";

test.describe("Setup recovery UX (desktop)", () => {
  test("shows authentication warning with amber styling and recovery actions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const fixture = await createMcpRecoveryFixture(
      apiClient,
      seedData,
      "Agent MCP Warning Desktop",
    );
    await installAgentMcpRecoveryRoutes(testPage, {
      sessionId: fixture.sessionId,
      taskEnvironmentId: fixture.taskEnvironmentId,
      terminalId: fixture.authenticationTerminalId,
    });

    try {
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();

      const preparation = testPage.getByTestId("prepare-progress-panel");
      await expect(preparation).toHaveAttribute("data-status", "completed_with_warnings");
      await expect(preparation).toHaveAttribute("data-expanded", "true");

      await expect(preparation).toContainText(`Verify connection: ${E2E_MCP_SERVER_ID}`);
      await expect(preparation.getByTestId("prepare-step-warning-icon")).toBeVisible();

      const actions = preparation.getByTestId("agent-mcp-recovery-actions");
      await expect(actions).toBeVisible();
      const authMessage = actions.getByText("Authentication is required.");
      await expect(authMessage).toBeVisible();
      await expect(authMessage).toHaveClass(/text-amber-700/);

      await expect(actions.getByTestId("agent-mcp-authenticate")).toBeVisible();
      await expect(actions.getByTestId("agent-mcp-retry")).toBeVisible();
    } finally {
      await destroyMcpRecoveryTerminals(apiClient, fixture);
    }
  });

  test("displays inline error on pre-session setup failure", async ({ testPage }) => {
    await testPage.route("**/quick-chat*", async (route) => {
      if (route.request().method() !== "POST") {
        await route.continue();
        return;
      }
      await route.fulfill({
        status: 400,
        contentType: "application/json",
        body: JSON.stringify({
          error: "Invalid repository configuration",
          error_code: "quick_chat_creation_rejected",
        }),
      });
    });

    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage);
    const openingPrompt = "Keep this request available for retry.";
    const prompt = dialog.getByTestId("task-description-input");
    await prompt.fill(openingPrompt);
    const send = dialog.getByTestId("quick-chat-send");
    await expect(send).toBeEnabled({ timeout: 10_000 });

    await send.click();

    const setupError = dialog.getByTestId("quick-chat-setup-error");
    await expect(setupError).toBeVisible({ timeout: 10_000 });
    await expect(setupError).toContainText("Invalid repository configuration");
    await expect(prompt).toHaveValue(openingPrompt);
    await expect(send).toBeEnabled();
  });

  test("retains a real quick chat without changing selection after a delayed response", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(90_000);
    const accepted = Promise.withResolvers<{ task_id: string; session_id: string }>();
    const release = Promise.withResolvers<void>();
    const deleted: string[] = [];
    testPage.on("request", (request) => {
      if (request.method() === "DELETE") deleted.push(request.url());
    });
    await testPage.route("**/quick-chat", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const response = await route.fetch();
      expect(response.ok()).toBe(true);
      accepted.resolve(await response.json());
      await release.promise;
      await route.fulfill({ response });
    });
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage);
    await dialog.getByTestId("task-description-input").fill("Prepare a short implementation plan.");
    await dialog.getByTestId("quick-chat-send").click();
    const created = await accepted.promise;
    try {
      // The real backend announces the persisted session before HTTP completes.
      await expect(
        dialog.locator(`[data-tab-reference="conversation:${created.session_id}"]`),
      ).toHaveCount(1);
      await dialog.getByTestId("quick-chat-add-menu-trigger").click();
      await testPage.getByTestId("quick-chat-new-agent").click();
      const response = testPage.waitForResponse(
        (r) => r.url().endsWith("/quick-chat") && r.request().method() === "POST",
      );
      release.resolve();
      await response;
      await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible();
      await expect(
        dialog.locator(`[data-tab-reference="conversation:${created.session_id}"]`),
      ).toHaveCount(1);
      expect(deleted.some((url) => url.endsWith(`/tasks/${created.task_id}`))).toBe(false);
      expect(
        (await apiClient.listTaskSessions(created.task_id)).sessions.some(
          (row) => row.id === created.session_id,
        ),
      ).toBe(true);
      await testPage.reload();
      const modifier = process.platform === "darwin" ? "Meta" : "Control";
      await testPage.keyboard.press(`${modifier}+Shift+q`);
      await expect(
        testPage
          .getByRole("dialog", { name: "Quick Chat" })
          .locator(`[data-tab-reference="conversation:${created.session_id}"]`),
      ).toHaveCount(1);
    } finally {
      release.resolve();
    }
  });

  test("retains a persisted setup error and its recovery controls after reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const { settings } = await apiClient.getUserSettings();
    await apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: true });
    try {
      const failure = "The agent could not start.";
      let created!: { task_id: string; session_id: string };
      await testPage.route("**/quick-chat", async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        const response = await route.fetch();
        expect(response.ok()).toBe(true);
        created = await response.json();
        await expect
          .poll(
            async () =>
              (await apiClient.listTaskSessions(created.task_id)).sessions.find(
                (row) => row.id === created.session_id,
              )?.state,
            { timeout: 30_000 },
          )
          .toMatch(/WAITING_FOR_INPUT|COMPLETED/);
        expect(
          await apiClient.stopSession({ session_id: created.session_id, force: true }),
        ).toEqual({
          success: true,
        });
        await expect
          .poll(
            async () =>
              (
                await apiClient.wsRequest<{ is_agent_running: boolean }>("task.session.status", {
                  task_id: created.task_id,
                  session_id: created.session_id,
                })
              ).is_agent_running,
            { message: "a synthetic bootstrap failure must not retain a live mock runtime" },
          )
          .toBe(false);
        const occurredAt = new Date().toISOString();
        await apiClient.seedTaskSession(created.task_id, {
          state: "FAILED",
          completedAt: occurredAt,
          sessionId: created.session_id,
          agentProfileId: seedData.agentProfileId,
          errorMessage: failure,
          metadata: {
            last_agent_error: {
              message: failure,
              occurred_at: occurredAt,
              code: "generic_launch_failure",
              phase: "bootstrap",
              scope: "session",
              stamp: "retained-setup-e2e",
            },
          },
        });
        await apiClient.seedSessionMessage(created.session_id, {
          type: "status",
          content: failure,
          createdAt: occurredAt,
          metadata: {
            recovery_actions: true,
            scope: "session",
            error_stamp: "retained-setup-e2e",
            actions: [
              {
                type: "ws_request",
                label: "Resume session",
                icon: "refresh",
                test_id: "recovery-resume-button",
                params: {
                  method: "session.recover",
                  payload: {
                    task_id: created.task_id,
                    session_id: created.session_id,
                    action: "resume",
                  },
                },
              },
            ],
          },
        });
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "failed to start session", ...created }),
        });
      });
      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage);
      await dialog.getByTestId("task-description-input").fill("Keep this request for recovery.");
      const retainedResponse = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/quick-chat") && response.request().method() === "POST",
      );
      await dialog.getByTestId("quick-chat-send").click();
      expect((await retainedResponse).status()).toBe(500);
      await expect(
        dialog.getByTestId("session-recovery-action-message").getByText(failure, { exact: true }),
      ).toBeVisible();
      await expect(
        dialog.getByTestId("session-recovery-action-message").getByTestId("recovery-resume-button"),
      ).toBeVisible();
      await testPage.reload();
      const modifier = process.platform === "darwin" ? "Meta" : "Control";
      await testPage.keyboard.press(`${modifier}+Shift+q`);
      await expect
        .poll(
          async () =>
            (await apiClient.listTaskSessions(created.task_id)).sessions.find(
              (row) => row.id === created.session_id,
            )?.state,
          {
            timeout: 30_000,
            message: "the persisted setup failure should remain failed after reload",
          },
        )
        .toBe("FAILED");
      await expect(
        dialog.getByTestId("session-recovery-action-message").getByText(failure, { exact: true }),
      ).toBeVisible();
      await expect(
        dialog.getByTestId("session-recovery-action-message").getByTestId("recovery-resume-button"),
      ).toBeVisible();
      const sessions = (await apiClient.listTaskSessions(created.task_id)).sessions;
      expect(sessions).toHaveLength(1);
      expect(sessions[0].id).toBe(created.session_id);
      expect(sessions[0].state).toBe("FAILED");
    } finally {
      await apiClient.saveUserSettings({
        prevent_auto_start_agent_on_open: settings.prevent_auto_start_agent_on_open === true,
      });
    }
  });

  test("renders an ANSI-free deduplicated prepare failure with one recovery surface", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const fixture = await seedFreshRemoteFailureTask({
      apiClient,
      backend,
      seedData,
      title: `Fresh remote setup failure ${Date.now()}`,
      withSiblingSession: true,
    });
    try {
      await testPage.goto(`/t/${fixture.taskId}?sessionId=${fixture.sessionId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();

      const panel = session.activeChat().getByTestId("prepare-progress-panel");
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel).toHaveAttribute("data-status", "failed");
      await panel.getByRole("button", { name: /show preparation details/i }).click();
      const panelText = (await panel.textContent()) ?? "";
      expect(panelText).not.toContain("\u001b");
      expect(panelText).not.toContain("[36m");
      expect(panelText).toContain("Installing backend dependencies...");
      expect(panelText).toContain(FRESH_REMOTE_FAILURE_ERROR);
      const errorBoxes = panel.locator("pre").filter({ hasText: FRESH_REMOTE_FAILURE_ERROR });
      await expect(errorBoxes).toHaveCount(1);

      const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
      await expect(recoveryCard).toBeVisible({ timeout: 30_000 });
      await expect(recoveryCard).toContainText(
        "Environment setup failed before the agent started. Retry setup to provision a new sandbox.",
      );
      await expect(recoveryCard).not.toContainText("restore the workspace in read-only mode");
      await checkRecoveryNoticeAction(testPage, recoveryCard, "recovery-fresh-button", (action) =>
        expect(action).toContainText("Retry setup"),
      );
      await checkRecoveryNoticeAction(testPage, recoveryCard, "recovery-fresh-button", (action) =>
        expect(action).not.toHaveAttribute("title", /Starting fresh uses the same workspace/),
      );
      await expect(testPage.getByTestId("session-recovery-history")).toHaveCount(0);
      await expect(testPage.getByText(/Saved messages haven't been checked/i)).toHaveCount(0);
      await expect(testPage.getByTestId("remote-continuity-warning")).toHaveCount(0);

      const cloudButton = testPage.getByTestId("executor-settings-button");
      await expect(cloudButton).toBeVisible();
      if (fixture.siblingSessionId) {
        const siblingTab = session.sessionTabBySessionId(fixture.siblingSessionId);
        await expect(siblingTab).toBeVisible({ timeout: 15_000 });
        await siblingTab.click();
        await expect(cloudButton).toBeVisible();
        await session.sessionTabBySessionId(fixture.sessionId).click();
        await expect(cloudButton).toBeVisible();
      }
      await expect(testPage.getByText(FRESH_REMOTE_FAILURE_PREPARE_OUTPUT)).toBeVisible();
      await testPage.screenshot({
        path: testInfo.outputPath("fresh-remote-setup-failure-desktop.png"),
        fullPage: true,
      });
    } finally {
      await fixture.cleanup();
    }
  });

  test("keeps task Files populated when the selected sibling session failed", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Shared environment files ${Date.now()}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("shared environment fixture has no session");
    try {
      await waitForSessionDone(apiClient, task.id, task.session_id, "initial mock session");
      const workspacePath = await waitForWorkspacePath(apiClient, task.id, task.session_id);
      const env = await apiClient.getTaskEnvironment(task.id);
      if (!env?.id) throw new Error("shared environment fixture has no environment");
      const failedSiblingId = await seedFailedSiblingSession({
        apiClient,
        backend,
        seedData,
        taskId: task.id,
        environmentId: env.id,
        workspacePath,
      });

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const failedTab = session.sessionTabBySessionId(failedSiblingId);
      await expect(failedTab).toBeVisible({ timeout: 15_000 });
      await failedTab.click();
      await expect(session.files).toBeVisible({ timeout: 15_000 });
      await expect(session.files.getByTestId("workspace-unavailable")).toHaveCount(0);
      await expect(session.files.getByTestId("file-tree-node").first()).toBeVisible({
        timeout: 30_000,
      });

      await testPage.goto(`/t/${task.id}?sessionId=${failedSiblingId}`);
      const reopened = new SessionPage(testPage);
      await reopened.waitForLoad();
      await expect(reopened.files).toBeVisible({ timeout: 15_000 });
      await expect(reopened.files.getByTestId("workspace-unavailable")).toHaveCount(0);
      await expect(reopened.files.getByTestId("file-tree-node").first()).toBeVisible({
        timeout: 30_000,
      });
      await expect(testPage.getByTestId("last-agent-error-notice")).toHaveCount(0);
      await testPage.screenshot({
        path: testInfo.outputPath("shared-environment-failed-sibling-desktop.png"),
        fullPage: true,
      });
    } finally {
      await apiClient.deleteTask(task.id).catch(() => undefined);
    }
  });
});
