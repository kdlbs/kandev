import type { Page } from "@playwright/test";
import type { AppState } from "@/lib/state/store";
import { expect, test } from "../fixtures/test-base";
import { waitForTaskSessionsSettled } from "./session-store";
import { waitForSessionDone } from "./session";
import { SessionPage } from "../pages/session-page";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { waitForFiniteAnimations } from "./pr-capture";
import {
  checkRecoveryNoticeAction,
  expectRecoveryNoticeActionAbsent,
  openRecoveryTechnicalDetails,
} from "./recovery-notice";

export function runtimeCleanupFailureScenario() {
  test("runtime cleanup guidance survives reload and a blocked retry", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Resume runtime cleanup", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    const stamp = "cleanup-failure-fixture";
    const occurredAt = new Date().toISOString();
    const message =
      "The previous runtime could not be stopped. Check executor connectivity, then retry Resume.";
    const causes = [{ operation: "resume", code: "runtime_cleanup_failed", prompt_not_sent: true }];
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "FAILED",
      completedAt: new Date().toISOString(),
      agentProfileId: seedData.agentProfileId,
      errorMessage: message,
      metadata: {
        last_agent_error: {
          message,
          stamp,
          scope: "session",
          phase: "bootstrap",
          code: "generic_launch_failure",
          occurred_at: occurredAt,
          attempt_id: "resume-1",
          causes,
        },
      },
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: message,
      createdAt: occurredAt,
      metadata: {
        recovery_actions: true,
        scope: "session",
        error_stamp: stamp,
        failure_kind: "generic_launch_failure",
        phase: "bootstrap",
        causes,
        actions: [
          {
            type: "ws_request",
            label: "Resume session",
            params: {
              method: "session.recover",
              payload: { task_id: task.id, session_id: sessionId, action: "resume" },
            },
          },
        ],
      },
    });
    let rejectRetry: (() => void) | undefined;
    let retryCount = 0;
    await testPage.routeWebSocket(/\/ws$/, (socket) => {
      const server = socket.connectToServer();
      socket.onMessage((data) => {
        if (typeof data !== "string") return server.send(data);
        for (const part of data.split("\n").filter(Boolean)) {
          const frame = JSON.parse(part);
          if (
            frame.type === "request" &&
            frame.action === "session.recover" &&
            frame.payload?.session_id === sessionId
          ) {
            retryCount += 1;
            const inspectionBusy = retryCount > 1;
            rejectRetry = () =>
              socket.send(
                JSON.stringify({
                  id: frame.id,
                  type: "error",
                  action: frame.action,
                  payload: {
                    code: inspectionBusy ? "CONFLICT" : "INTERNAL_ERROR",
                    message: inspectionBusy ? "Recovery inspection is busy" : message,
                    details: inspectionBusy
                      ? { kind: "recovery_inspection_busy" }
                      : {
                          kind: "runtime_cleanup_failed",
                          session_id: sessionId,
                          error_stamp: stamp,
                          attempt_id: "resume-2",
                          causes,
                        },
                  },
                }),
              );
          } else server.send(part);
        }
      });
      server.onMessage((data) => socket.send(data));
    });
    await testPage.goto(`/t/${task.id}`);
    const card = testPage.getByTestId("session-recovery-card");
    await expect(card).toHaveCount(1);
    await expect(card.getByRole("heading", { name: "Resume could not finish" })).toBeVisible();
    await expect(card).toContainText(message);
    await expect(card.locator("pre")).toBeHidden();
    const resume = card.getByTestId("recovery-resume-button");
    await expect(resume).toBeEnabled();
    if (testInfo.project.name === "mobile-chrome")
      expect((await resume.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage, "runtime cleanup guidance");
    await waitForFiniteAnimations(card);
    await prCapture.screenshot("runtime-cleanup", {
      caption: "Cleanup failure keeps the existing session and explains how to retry.",
    });
    await resume.click();
    await expect(resume).toBeDisabled();
    await expect.poll(() => Boolean(rejectRetry)).toBe(true);
    rejectRetry!();
    await expect(resume).toBeEnabled();
    await expect(card).toHaveCount(1);
    await expect(card).toContainText(message);
    await openRecoveryTechnicalDetails(testPage, card);
    await expect(card.locator("pre")).toContainText("runtime_cleanup_failed");
    await expect(card).not.toContainText("already has an agent running");
    rejectRetry = undefined;
    await resume.click();
    await expect(resume).toBeDisabled();
    await expect.poll(() => Boolean(rejectRetry)).toBe(true);
    rejectRetry!();
    await expect(resume).toBeEnabled();
    await expect(card).toContainText(
      "This workspace is still being checked. Try resuming the session again.",
    );
    await expect(card.locator("pre")).toContainText("runtime_cleanup_failed");
    await waitForFiniteAnimations(card);
    await prCapture.screenshot("runtime-cleanup-inspection", {
      caption:
        "Current inspection contention takes precedence while cleanup evidence remains available.",
    });
    await testPage.reload();
    await expect(card.getByRole("heading", { name: "Resume could not finish" })).toBeVisible();
    await expect(card).toHaveCount(1);
    await expect(testPage.getByTestId("session-recovery-history")).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "reloaded cleanup failure");
    const resolvedAt = new Date().toISOString();
    await apiClient.seedTaskSession(task.id, {
      sessionId,
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
      errorMessage: "",
      metadata: {
        last_agent_error: {
          message,
          stamp,
          scope: "session",
          phase: "bootstrap",
          causes,
          occurred_at: occurredAt,
        },
        recovery_resolved_at: resolvedAt,
        recovery_resolutions: [
          { error_stamp: stamp, resolved_at: resolvedAt, attempt_id: "resume-3" },
        ],
      },
    });
    await testPage.reload();
    await expect(card).toHaveCount(0);
    await expect(testPage.locator('[contenteditable="true"]:visible').first()).toBeVisible();
    await expect(testPage.getByTestId("session-recovery-history")).toContainText(message);
  });
}

export function sessionErrorDetailsScenario() {
  test("details wrap and copy safely", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Recovery diagnostic layout",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("fixture session missing");
    await waitForSessionDone(apiClient, task.id, task.session_id, "diagnostic fixture settled");
    const stamp = "diagnostic-layout-fixture";
    const occurredAt = new Date().toISOString();
    const bootstrapClass = "agentctl_unreachable";
    const diagnostics =
      "Authorization: Bearer synthetic-private-value\n" +
      "Resume: connection refused. 恢復失敗。\n" +
      "Long diagnostic words ".repeat(1000);
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      errorMessage: "Session could not resume",
      sessionId: task.session_id,
      agentProfileId: seedData.agentProfileId,
      metadata: {
        last_agent_error: {
          message: "Session could not resume",
          stamp,
          scope: "session",
          phase: "bootstrap",
          occurred_at: occurredAt,
          code: "generic_launch_failure",
          details: diagnostics,
          causes: [
            { operation: "start", code: "unknown", reason: bootstrapClass },
            {
              operation: "start",
              code: "model_unavailable",
              reason: "requested_not_advertised",
              requested_model: "mock-model",
              prompt_not_sent: true,
              detail: diagnostics,
            },
          ],
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "status",
      content: "Session could not resume",
      createdAt: occurredAt,
      metadata: {
        recovery_actions: true,
        scope: "session",
        error_stamp: stamp,
        error_output: diagnostics,
        actions: [
          {
            type: "ws_request",
            label: "Resume session",
            test_id: "recovery-resume-button",
            params: {
              method: "session.recover",
              payload: { task_id: task.id, session_id: task.session_id, action: "resume" },
            },
          },
          {
            type: "ws_request",
            label: "Start fresh session",
            test_id: "recovery-fresh-button",
            params: {
              method: "session.recover",
              payload: { task_id: task.id, session_id: task.session_id, action: "fresh_start" },
            },
          },
        ],
      },
    });
    await testPage.goto(`/t/${task.id}`);
    await new SessionPage(testPage).waitForLoad();
    const row = testPage.getByTestId("session-recovery-card");
    await expect(row).toHaveCount(1);
    await expect(row.getByRole("heading", { name: "Saved model unavailable" })).toBeVisible();
    await expect(row).toContainText('did not list "mock-model"');
    await expect(row.getByTestId("session-bootstrap-no-prompt")).toHaveText("No prompt was sent.");
    await expect(row.getByTestId("session-recovery-fresh-start-warning")).toContainText(
      "uses your saved selections",
    );
    await testPage.screenshot({
      path: testInfo.outputPath("recovery-collapsed.png"),
      fullPage: true,
    });
    const primary = row.getByTestId("recovery-resume-button");
    await expect(primary).toBeVisible();
    const primaryBox = await primary.boundingBox();
    expect(primaryBox!.height).toBeGreaterThanOrEqual(
      testInfo.project.name === "mobile-chrome" ? 44 : 27,
    );
    if (testInfo.project.name === "chromium") expect(primaryBox!.height).toBeLessThanOrEqual(29);
    await checkRecoveryNoticeAction(testPage, row, "recovery-fresh-button", (action) =>
      expect(action).toBeVisible(),
    );
    await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(1);
    await expect(row.getByRole("button", { name: "More options" })).toHaveCount(0);
    await openRecoveryTechnicalDetails(testPage, row);
    const text = row.locator("pre");
    await expect(text).toContainText("connection refused");
    await expect(text).toContainText(bootstrapClass);
    await expect(row).not.toContainText("synthetic-private-value");
    if (testInfo.project.name === "chromium" && prCapture.capturing) {
      await prCapture.screenshot("bootstrap-class-recovery-details", {
        caption: "Recovery details retain the bounded agentctl failure class.",
        fullPage: true,
      });
    }
    const box = await text.boundingBox();
    expect(box!.width).toBeGreaterThan(150);
    await expect(text).toHaveCSS("overflow-y", "visible");
    await assertNoDocumentHorizontalOverflow(testPage, "recovery details");
    if (testInfo.project.name === "chromium") {
      for (const width of [2048, 767, 768, 769, 1440]) {
        await testPage.setViewportSize({ width, height: 1000 });
        if (!(await text.isVisible())) await openRecoveryTechnicalDetails(testPage, row);
        await expect(text).toBeVisible();
        await expect.poll(async () => (await text.boundingBox())?.width ?? 0).toBeGreaterThan(150);
        await assertNoDocumentHorizontalOverflow(testPage, `recovery at ${width}px`);
      }
    }
    await testPage.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    await assertNoDocumentHorizontalOverflow(testPage, "recovery at 200% text size");
    await testPage.screenshot({
      path: testInfo.outputPath("recovery-large-text.png"),
      fullPage: true,
    });
    await testPage.evaluate(() => {
      document.documentElement.style.fontSize = "";
    });
    await testPage.evaluate(() => {
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (value: string) => {
            (window as unknown as { copiedDiagnostic: string }).copiedDiagnostic = value;
          },
        },
      });
    });
    await row.getByRole("button", { name: "Copy details", exact: true }).click();
    const copied = await testPage.evaluate(
      () => (window as unknown as { copiedDiagnostic: string }).copiedDiagnostic,
    );
    expect(copied).toBe(await text.textContent());
    expect(copied).not.toContain("synthetic-private-value");
    await testPage.screenshot({
      path: testInfo.outputPath("recovery-details.png"),
      fullPage: true,
    });
    if (testInfo.project.name === "mobile-chrome") {
      await testPage.setViewportSize({ width: 1024, height: 900 });
      await expect(primary).toBeVisible();
      expect((await primary.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await checkRecoveryNoticeAction(testPage, row, "recovery-fresh-button", (action) =>
        expect(action).toBeVisible(),
      );
      await assertNoDocumentHorizontalOverflow(testPage, "coarse-pointer tablet recovery");
      await testPage.screenshot({
        path: testInfo.outputPath("recovery-tablet-options.png"),
        fullPage: true,
      });
    }
  });
}

export function uniformRecoveryCases() {
  resolvedFailureScenario();
  for (const scenario of [
    { name: "failed startup", state: "FAILED", kind: "generic" },
    { name: "startup guard", state: "FAILED", kind: "generic" },
    { name: "interrupted waiting", state: "WAITING_FOR_INPUT", kind: "generic" },
    { name: "runtime installation", state: "FAILED", kind: "managed_runtime_npm_resolution" },
    { name: "provider quota", state: "FAILED", kind: "provider_quota_limited" },
  ] as const) {
    test(`one composer recovery owner: ${scenario.name}`, async ({
      testPage,
      apiClient,
      seedData,
    }, testInfo) => {
      const task = await apiClient.createTask(seedData.workspaceId, scenario.name, {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        agent_profile_id: seedData.agentProfileId,
        repository_ids: [seedData.repositoryId],
      });
      const summary = "Session needs recovery";
      const stamp = "uniform-fixture";
      const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
        state: scenario.state,
        ...(scenario.state === "FAILED" ? { completedAt: new Date().toISOString() } : {}),
        agentProfileId: seedData.agentProfileId,
        errorMessage: summary,
        metadata: { last_agent_error: { message: summary, stamp } },
      });
      await apiClient.seedSessionMessage(sessionId, {
        type: "status",
        content: summary,
        metadata: {
          recovery_actions: true,
          error_stamp: stamp,
          failure_kind: scenario.kind,
          provider_name: "OpenCode",
          model_id: "mock-model",
          remediation_url:
            scenario.kind === "provider_quota_limited"
              ? "https://opencode.ai/workspace/demo/go"
              : undefined,
          error_output: "Authorization: Bearer synthetic-private-value\nConnection refused",
        },
      });
      if (scenario.name === "startup guard") {
        await refuseRecoveryWithGuard(testPage, sessionId, [
          "executor_plugin_unavailable",
          "remote_recovery_failed",
        ]);
      }
      await testPage.goto(`/t/${task.id}`);
      const card = testPage.getByTestId("session-recovery-card");
      await expect(card).toBeVisible();
      await expect(card).toHaveCount(1);
      await expect(testPage.locator('[contenteditable="true"]:visible')).toHaveCount(0);
      await expect(
        testPage
          .getByTestId("session-recovery-history")
          .getByRole("button", { name: /Resume|Retry|Start fresh/ }),
      ).toHaveCount(0);
      if (scenario.kind === "generic") {
        await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(1);
        await checkRecoveryNoticeAction(testPage, card, "recovery-fresh-button", (action) =>
          expect(action).toBeVisible(),
        );
      } else if (scenario.kind === "managed_runtime_npm_resolution") {
        await expect(card.getByTestId("managed-runtime-npm-retry-button")).toBeVisible();
        await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(0);
      } else {
        await expect(card).toContainText("OpenCode");
        await testPage.setViewportSize({ width: 320, height: 900 });
        const providerLink = card.getByTestId("remediation-link");
        await expect(providerLink).toHaveAttribute("href", "https://opencode.ai/workspace/demo/go");
        await providerLink.click({ trial: true });
        await expect(card.getByTestId("recovery-resume-button")).toBeVisible();
        await expectRecoveryNoticeActionAbsent(testPage, card, "recovery-fresh-button");
        await expect(card.getByRole("button", { name: /Delete|Archive|Change model/ })).toHaveCount(
          0,
        );
      }
      if (scenario.kind === "provider_quota_limited") {
        await openRecoveryTechnicalDetails(testPage, card);
      } else {
        await openRecoveryTechnicalDetails(testPage, card);
      }
      await expect(card.locator("pre")).toContainText("Connection refused");
      await expect(card).not.toContainText("synthetic-private-value");
      await assertNoDocumentHorizontalOverflow(testPage, scenario.name);
      await testPage.screenshot({
        path: testInfo.outputPath("uniform-recovery.png"),
        fullPage: true,
      });
      if (scenario.name === "startup guard") {
        const recoveryError = card.getByTestId("session-recovery-error");
        await card.getByTestId("recovery-resume-button").click();
        await expect(recoveryError).toBeVisible();
        await expect(recoveryError).toContainText("The executor plugin is unavailable.");
        await expect(card.getByTestId("recovery-resume-button")).toBeEnabled();
        await expectRecoveryNoticeActionAbsent(testPage, card, "recovery-restore-workspace-button");

        await card.getByTestId("recovery-resume-button").click();
        await expect(recoveryError).toContainText("The last recovery attempt failed.");
        await expect(card.getByTestId("recovery-resume-button")).toBeEnabled();
        await assertNoDocumentHorizontalOverflow(testPage, `${scenario.name} failed reasons`);
      }
      await testPage.reload();
      await expect(card).toHaveCount(1);
      if (scenario.name === "startup guard") {
        await expect(card.getByTestId("session-recovery-error")).toHaveCount(0);
      }
    });
  }
}

function resolvedFailureScenario() {
  test("resolved runtime failure does not own recovery for a still-failed session", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Resolved runtime failure", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "FAILED",
      completedAt: new Date().toISOString(),
      agentProfileId: seedData.agentProfileId,
      errorMessage: "Connection lost",
      metadata: {
        last_agent_error: {
          message: "Runtime installation failed",
          stamp: "resolved-runtime",
          occurred_at: "2026-09-20T10:00:00Z",
        },
        recovery_resolved_at: "2026-09-20T11:00:00Z",
        recovery_resolutions: [
          {
            error_stamp: "resolved-runtime",
            resolved_at: "2026-09-20T11:00:00Z",
            attempt_id: "resume-1",
          },
        ],
      },
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: "Runtime installation failed",
      createdAt: "2026-09-20T10:00:00Z",
      metadata: {
        recovery_actions: true,
        error_stamp: "resolved-runtime",
        failure_kind: "managed_runtime_npm_resolution",
      },
    });
    await testPage.goto(`/t/${task.id}`);
    const banner = testPage.getByTestId("failed-session-banner");
    await expect(banner).toBeVisible();
    await expect(testPage.getByTestId("session-recovery-card")).toHaveCount(0);
    await expect(testPage.getByTestId("managed-runtime-npm-retry-button")).toHaveCount(0);
    await expect(testPage.locator('[contenteditable="true"]:visible')).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "resolved runtime recovery");
  });
}

export function recoveryDraftScenario() {
  test("preserves draft across a blocked composer and recovered session", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Recovery draft continuity",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("fixture session missing");
    await waitForSessionDone(apiClient, task.id, task.session_id, "draft fixture settled");
    await testPage.goto(`/t/${task.id}`);
    const editor = testPage.locator('[contenteditable="true"]:visible').first();
    await editor.fill("Keep this unsent draft");
    await testPage
      .getByTestId("session-chat")
      .locator('input[type="file"]')
      .setInputFiles({
        name: "recovery-draft.txt",
        mimeType: "text/plain",
        buffer: Buffer.from("Preserve this attachment"),
      });
    await expect(testPage.getByText("recovery-draft.txt", { exact: false })).toBeVisible();
    await waitForTaskSessionsSettled(testPage, task.id);
    await setDraftSessionError(testPage, task.session_id, "Connection lost");
    const card = testPage.getByTestId("session-recovery-card");
    await expect(card).toBeVisible();
    await expect(editor).toHaveCount(0);
    await setDraftSessionError(testPage, task.session_id, "", "STARTING");
    await expect(card.getByTestId("recovery-resume-button")).toBeDisabled();
    await testPage.screenshot({
      path: testInfo.outputPath("recovery-pending.png"),
      fullPage: true,
    });
    await card.focus();
    await setDraftSessionError(testPage, task.session_id, "");
    await expect(card).toHaveCount(0);
    await expect(editor).toContainText("Keep this unsent draft");
    await expect(editor).toBeFocused();
    await expect(testPage.getByText("recovery-draft.txt", { exact: false })).toBeVisible();
  });
}

// The seed endpoint persists snapshots; this transition explicitly exercises the live UI store.
async function setDraftSessionError(
  page: Page,
  sessionId: string,
  error: string,
  nextState: "WAITING_FOR_INPUT" | "STARTING" = "WAITING_FOR_INPUT",
) {
  await page.evaluate(
    ({ sessionId, error, nextState }) => {
      const store = (window as Window & { __KANDEV_E2E_STORE__?: { getState: () => AppState } })
        .__KANDEV_E2E_STORE__;
      if (!store) throw new Error("E2E store bridge missing");
      const state = store.getState();
      const current = state.taskSessions.items[sessionId];
      if (!current) throw new Error("Session not loaded");
      state.setTaskSession({
        ...current,
        state: nextState,
        error_message: error,
        metadata: error
          ? { last_agent_error: { message: error, stamp: "draft-interruption" } }
          : {},
      });
    },
    { sessionId, error, nextState },
  );
}

type SessionRecoveryGuardReason = "executor_plugin_unavailable" | "remote_recovery_failed";

export async function refuseRecoveryWithGuard(
  page: Page,
  sessionId: string,
  reasons: (SessionRecoveryGuardReason | undefined)[],
) {
  let attempt = 0;
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message !== "string") return server.send(message);
      for (const part of message.split("\n").filter(Boolean)) {
        const frame = JSON.parse(part);
        if (
          frame.type === "request" &&
          frame.action === "session.recover" &&
          frame.payload?.session_id === sessionId
        ) {
          const reason = reasons[Math.min(attempt++, reasons.length - 1)];
          socket.send(
            JSON.stringify({
              id: frame.id,
              type: "error",
              action: frame.action,
              payload: {
                code: "CONFLICT",
                message: "Session recovery is in progress",
                details: {
                  kind: "session_recovery_in_progress",
                  retryable: true,
                  session_id: sessionId,
                  ...(reason === undefined ? {} : { reason }),
                },
              },
            }),
          );
        } else server.send(part);
      }
    });
    server.onMessage((message) => socket.send(message));
  });
}
