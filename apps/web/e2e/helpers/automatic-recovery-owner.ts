import { switchMobileTaskView } from "./mobile-task-views";
import { test, expect } from "../fixtures/test-base";
import { waitForSessionDone } from "./session";
import { SessionPage } from "../pages/session-page";
import type { Page } from "@playwright/test";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import {
  checkRecoveryNoticeAction,
  openRecoveryTechnicalDetails,
  recoveryNoticeAction,
} from "./recovery-notice";

export function automaticRecoveryOwnerScenario() {
  test("automatic recovery has one owner without bootstrap metadata", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Automatic recovery owner",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("fixture session missing");
    const sessionId = task.session_id;
    await waitForSessionDone(apiClient, task.id, sessionId, "automatic recovery fixture settled");
    await apiClient.stopSession({ session_id: sessionId, force: true });
    await apiClient.seedTaskSession(task.id, {
      sessionId,
      state: "FAILED",
      completedAt: new Date().toISOString(),
      agentProfileId: seedData.agentProfileId,
      errorMessage: "Connection interrupted",
      metadata: {},
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: "Earlier recovery history stays available",
    });
    const attempts = await failAutomaticRecovery(testPage, task.id, sessionId);
    await testPage.goto(`/t/${task.id}`);
    await expect
      .poll(() => ({ ...attempts }), { timeout: 15_000 })
      .toMatchObject({ status: 1, resume: 1, restore: 1 });
    const card = testPage.getByTestId("session-recovery-card");
    await expect(card).toHaveCount(1);
    await expect(card).toBeVisible();
    await expect(
      testPage
        .locator('[data-testid="session-recovery-error"]')
        .filter({ has: testPage.locator('[role="alert"]') }),
    ).toHaveCount(0);
    await expect(testPage.getByTestId("ensure-session-error-banner")).toHaveCount(0);
    await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(1);
    await openRecoveryTechnicalDetails(testPage, card);
    await expect(card.locator("pre")).toContainText("Automatic resume transport failed");
    await expect(card.locator("pre")).toContainText("Automatic workspace restore failed");
    await expect(
      testPage.getByText("Earlier recovery history stays available", { exact: true }),
    ).toBeVisible();
    await verifyDependentPanels(testPage, testInfo.project.name === "mobile-chrome");
    await assertNoDocumentHorizontalOverflow(testPage, "automatic recovery owner");
    if (testInfo.project.name === "mobile-chrome") {
      const box = await card.getByTestId("recovery-resume-button").boundingBox();
      expect(box?.height).toBeGreaterThanOrEqual(44);
    }
    await testPage.screenshot({
      path: testInfo.outputPath("automatic-recovery-owner.png"),
      fullPage: true,
    });
    await prCapture.screenshot("automatic-recovery-owner", {
      caption: "One recovery card retains both automatic failure causes.",
    });
    const resume = card.getByTestId("recovery-resume-button");
    if (testInfo.project.name === "mobile-chrome") await resume.tap();
    else await resume.click();
    await expect.poll(() => attempts.manual).toBe(1);
    await expect(resume).toBeDisabled();
    await checkRecoveryNoticeAction(testPage, card, "recovery-fresh-button", (action) =>
      expect(action).toBeDisabled(),
    );
    attempts.finishManual();
    await expect(card.getByTestId("session-recovery-error")).toBeVisible();
    await expect(resume).toBeEnabled();
    await expect(card).toHaveCount(1);
    await restoreWorkspaceFromNotice(
      testPage,
      card,
      attempts,
      sessionId,
      testInfo.project.name === "mobile-chrome",
    );
  });
}

async function restoreWorkspaceFromNotice(
  page: Page,
  card: ReturnType<Page["getByTestId"]>,
  attempts: Awaited<ReturnType<typeof failAutomaticRecovery>>,
  sessionId: string,
  mobile: boolean,
) {
  attempts.allowRestore();
  const restore = await recoveryNoticeAction(page, card, "recovery-restore-workspace-button");
  if (mobile) await restore.tap();
  else await restore.click();
  await expect
    .poll(
      () =>
        page.evaluate((id) => {
          const state = window.__KANDEV_E2E_STORE__!.getState();
          const environment = state.environmentIdBySessionId[id];
          return state.workspaceRestoration.byEnvironmentId[environment]?.status ?? null;
        }, sessionId),
      { timeout: 30_000, message: "the restored workspace becomes available" },
    )
    .toBe("ready");
  await expectAvailablePanels(page, mobile);
}

async function verifyDependentPanels(page: Page, mobile: boolean) {
  await expectDependentSentence(
    page,
    mobile,
    "Files",
    "files-panel",
    "Files appear when the session resumes.",
  );
  await expectDependentSentence(
    page,
    mobile,
    "Changes",
    "changes-panel",
    "Changes appear when the session resumes.",
  );
  await expectDependentSentence(
    page,
    mobile,
    "Terminal",
    "terminal-panel",
    "The terminal appears when the session resumes.",
  );
  if (mobile) await switchMobileTaskView(page, "Chat");
  else await new SessionPage(page).clickSessionChatTab();
  await expect(page.getByTestId("session-recovery-card")).toBeVisible();
}

async function expectAvailablePanels(page: Page, mobile: boolean) {
  await openPanel(page, mobile, "Files");
  const files = page.locator('[data-testid="files-panel"]:visible');
  await expect(files.getByTestId("workspace-unavailable")).toHaveCount(0);
  await expect(files.getByTestId("file-tree-node").first()).toBeVisible({ timeout: 30_000 });
  await openPanel(page, mobile, "Changes");
  const changes = page.locator(
    `[data-testid="${mobile ? "mobile-changes-panel" : "changes-panel"}"]:visible`,
  );
  await expect(changes.getByTestId("workspace-unavailable")).toHaveCount(0);
  await expect
    .poll(
      async () =>
        (await changes.getByTestId("changes-file-name").count()) > 0 ||
        (await changes.getByTestId("commit-toggle").count()) > 0 ||
        (await changes.getByText("Your changed files will appear here", { exact: true }).count()) >
          0,
      {
        timeout: 30_000,
        message: "the Changes panel shows content or an authoritative empty state",
      },
    )
    .toBe(true);
  await openPanel(page, mobile, "Terminal");
  const terminal = page.locator('[data-testid="terminal-panel"]:visible');
  await expect(terminal.getByTestId("workspace-unavailable")).toHaveCount(0);
  await expect(terminal.locator(".xterm")).toBeVisible({ timeout: 30_000 });
  if (mobile) await switchMobileTaskView(page, "Chat");
  else await new SessionPage(page).clickSessionChatTab();
  await expect(page.getByTestId("session-recovery-card")).toBeVisible();
}

async function openPanel(page: Page, mobile: boolean, view: string) {
  if (mobile) await switchMobileTaskView(page, view);
  else await new SessionPage(page).clickTab(view);
}

async function expectDependentSentence(
  page: Page,
  mobile: boolean,
  view: string,
  panelTestId: string,
  sentence: string,
) {
  await openPanel(page, mobile, view);
  const resolvedTestId =
    mobile && panelTestId === "changes-panel" ? "mobile-changes-panel" : panelTestId;
  const panel = page.locator(`[data-testid="${resolvedTestId}"]:visible`);
  await expect(panel).toBeVisible();
  const notice = panel.getByTestId("workspace-unavailable");
  await expect(notice).toHaveText(sentence);
  await expect(notice.getByRole("link")).toHaveCount(0);
  await expect(notice.getByRole("button")).toHaveCount(0);
  await expect(notice.getByText("Technical details")).toHaveCount(0);
  await expect(notice.locator("svg")).toHaveCount(0);
}

export async function failAutomaticRecovery(page: Page, taskId: string, sessionId: string) {
  const attempts = {
    resume: 0,
    restore: 0,
    status: 0,
    manual: 0,
    allowRestore: () => {},
    finishManual: () => {},
  };
  let restoreAllowed = false;
  attempts.allowRestore = () => {
    restoreAllowed = true;
  };
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message !== "string") return server.send(message);
      for (const part of message.split("\n").filter(Boolean)) {
        const frame = JSON.parse(part);
        if (frame.type !== "request" || frame.payload?.session_id !== sessionId) {
          server.send(part);
          continue;
        }
        let payload;
        if (frame.action === "session.recover") {
          attempts.manual++;
          attempts.finishManual = () =>
            socket.send(
              JSON.stringify({
                id: frame.id,
                type: "response",
                action: frame.action,
                payload: { success: false, error: "Manual resume transport failed" },
              }),
            );
          continue;
        } else if (frame.action === "task.session.status") {
          attempts.status++;
          payload = {
            task_id: taskId,
            session_id: sessionId,
            state: "FAILED",
            is_agent_running: false,
            is_resumable: true,
            needs_resume: true,
            auto_resume_allowed: true,
          };
        } else if (frame.action === "session.launch") {
          const restore = frame.payload.intent === "restore_workspace";
          if (restore) attempts.restore++;
          else attempts.resume++;
          if (restore && restoreAllowed) {
            server.send(part);
            continue;
          }
          payload = {
            success: false,
            task_id: taskId,
            session_id: sessionId,
            state: "FAILED",
            error: restore
              ? "Automatic workspace restore failed"
              : "Automatic resume transport failed",
          };
        } else {
          server.send(part);
          continue;
        }
        socket.send(
          JSON.stringify({ id: frame.id, type: "response", action: frame.action, payload }),
        );
      }
    });
    server.onMessage((message) => socket.send(message));
  });
  return attempts;
}
