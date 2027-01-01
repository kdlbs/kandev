import { expect, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import { createAgentStartupProcessFixture } from "./agent-startup-process-diagnostics";
import {
  captureGatewayRequests,
  routeHeldArchiveResume,
  sessionLaunchRequests,
  waitForTaskUnarchive,
} from "./archived-session-recovery";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import {
  prepareArchiveRecoverySession,
  seedWorktreeRecoveryFixture,
  waitForCascadeArchiveCleanup,
} from "./session-resume-recovery";
import { waitForArchiveCancelledSession, waitForSessionDone } from "./session";
import { selectNavigationTask } from "../tests/task/task-navigation-helpers";
import { SessionPage } from "../pages/session-page";

type ArchiveResumeScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  prCapture: PrAssetCapture;
  testInfo: TestInfo;
  mobile: boolean;
};

/** Prove an archived resume stays quiet while another task remains selected. */
export async function runArchiveResumeScenario({
  page,
  apiClient,
  backend,
  seedData,
  prCapture,
  testInfo,
  mobile,
}: ArchiveResumeScenarioOptions): Promise<void> {
  const suffix = `${mobile ? "mobile" : "desktop"} ${Date.now()}`;
  const archived = await seedWorktreeRecoveryFixture(
    page,
    apiClient,
    seedData,
    `Archive resume A ${suffix}`,
  );
  const archivedSessionId = await prepareArchiveRecoverySession(apiClient, archived);
  await apiClient.archiveTask(archived.task.id);
  await waitForArchiveCancelledSession(
    apiClient,
    archived.task.id,
    archivedSessionId,
    "Wait for task A archive cancellation",
  );
  await waitForCascadeArchiveCleanup(backend.tmpDir, archived.task.id);

  const failureTitle = `Archive resume B ${suffix}`;
  const genuineFailure = await createAgentStartupProcessFixture(
    apiClient,
    backend,
    seedData,
    failureTitle,
    { mode: "generic", startAgent: false },
  );

  try {
    const requests = captureGatewayRequests(page);
    await page.goto("about:blank");
    const heldResume = await routeHeldArchiveResume(page, {
      taskId: archived.task.id,
      sessionId: archivedSessionId,
    });
    await page.goto(`/t/${archived.task.id}`);
    const archivedPage = new SessionPage(page);
    await archivedPage.waitForLoad();
    await expect(page.getByTestId("task-unarchive-button")).toBeVisible();
    await expect(page.getByTestId("failed-session-banner")).toHaveCount(0);

    const unarchiveSettled = waitForTaskUnarchive(page, archived.task.id);
    const unarchiveButton = page.getByTestId("task-unarchive-button");
    if (mobile) await unarchiveButton.tap();
    else await unarchiveButton.click();
    await unarchiveSettled;
    const heldRequest = await heldResume.waitForHeldRequest();
    expect(heldRequest.action).toBe("session.launch");
    expect(heldRequest.payload).toMatchObject({
      task_id: archived.task.id,
      session_id: archivedSessionId,
      intent: "resume",
    });

    await selectNavigationTask(page, failureTitle, mobile);
    await expect(page).toHaveURL(new RegExp(`/t/${genuineFailure.taskId}(?:\\?|$)`));
    const failurePage = new SessionPage(page);
    await failurePage.waitForLoad();
    if (mobile) {
      const picker = page.getByTestId("mobile-task-picker-trigger");
      await expect(picker).toContainText(failureTitle);
      await expect(picker).toBeFocused();
    } else {
      const activeTask = failurePage.activeSidebarTaskItem(failureTitle);
      await expect(activeTask).toBeVisible();
      await expect(activeTask).toBeFocused();
    }

    await apiClient.archiveTask(archived.task.id);
    await waitForArchiveCancelledSession(
      apiClient,
      archived.task.id,
      archivedSessionId,
      "Wait for task A to remain cancelled after the held resume",
    );
    await waitForCascadeArchiveCleanup(backend.tmpDir, archived.task.id);
    heldResume.releaseHeldRequest();
    const conflict = await heldResume.waitForResponse();
    expect(conflict.type).toBe("error");
    expect(conflict.action).toBe("session.launch");
    const conflictPayload = conflict.payload as
      | { code?: string; details?: Record<string, unknown> }
      | undefined;
    expect(conflictPayload?.code).toBe("CONFLICT");
    expect(conflictPayload?.details?.kind).toBe("task_archived");

    const archivedSessions = await apiClient.listTaskSessions(archived.task.id);
    expect(archivedSessions.sessions).toHaveLength(1);
    expect(archivedSessions.sessions[0]).toMatchObject({
      id: archivedSessionId,
      state: "CANCELLED",
      error_message: "task tree archived",
    });
    const preparedFailureSessions = await apiClient.listTaskSessions(genuineFailure.taskId);
    expect(preparedFailureSessions.sessions).toHaveLength(1);
    expect(preparedFailureSessions.sessions[0]).toMatchObject({
      id: genuineFailure.sessionId,
      state: "CREATED",
    });
    await expect(page.getByTestId("toast-message")).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`/t/${genuineFailure.taskId}(?:\\?|$)`));
    if (mobile) {
      await expect(page.getByTestId("mobile-task-picker-trigger")).toBeFocused();
    } else {
      await expect(failurePage.activeSidebarTaskItem(failureTitle)).toBeFocused();
    }
    await assertNoDocumentHorizontalOverflow(page, "archive resume after cleanup wins");
    await page.screenshot({
      path: testInfo.outputPath(`archive-resume-${mobile ? "mobile" : "desktop"}-no-toast.png`),
      fullPage: true,
    });
    await prCapture.screenshot("archived-resume-no-toast", {
      caption: "The active task stays selected and the archived resume shows no failure toast.",
      fullPage: true,
    });

    await page.reload();
    await failurePage.waitForLoad();
    await expect(page).toHaveURL(new RegExp(`/t/${genuineFailure.taskId}(?:\\?|$)`));
    await expect(page.getByTestId("toast-message")).toHaveCount(0);

    requests.length = 0;
    await page.goto(`/t/${archived.task.id}`);
    await archivedPage.waitForLoad();
    await expect(page.getByTestId("task-unarchive-button")).toBeVisible();
    await expect(page.getByTestId("failed-session-banner")).toHaveCount(0);
    expect(sessionLaunchRequests(requests, archivedSessionId)).toHaveLength(0);
    const replayedArchivedSessions = await apiClient.listTaskSessions(archived.task.id);
    expect(replayedArchivedSessions.sessions).toHaveLength(1);
    expect(replayedArchivedSessions.sessions[0]).toMatchObject({
      id: archivedSessionId,
      state: "CANCELLED",
      error_message: "task tree archived",
    });
    await page.screenshot({
      path: testInfo.outputPath(`archive-resume-${mobile ? "mobile" : "desktop"}-archived.png`),
      fullPage: true,
    });
    await prCapture.screenshot("archived-session-replay", {
      caption: "Reload keeps the archived session read-only without a failure toast.",
      fullPage: true,
    });

    requests.length = 0;
    const freshUnarchiveSettled = waitForTaskUnarchive(page, archived.task.id);
    if (mobile) await page.getByTestId("task-unarchive-button").tap();
    else await page.getByTestId("task-unarchive-button").click();
    await freshUnarchiveSettled;
    await expect(page.getByTestId("toast-message")).toHaveCount(1);
    const unarchiveToast = page.getByTestId("toast-message");
    await expect(unarchiveToast).toContainText("Task unarchived");
    await unarchiveToast.getByRole("button", { name: "Dismiss notification" }).click();
    await expect(page.getByTestId("toast-message")).toHaveCount(0);
    await expect
      .poll(
        () =>
          sessionLaunchRequests(requests, archivedSessionId).some(
            (request) => request.payload.intent === "resume",
          ),
        {
          timeout: 60_000,
          message: "Unarchive did not submit a fresh same-session resume",
        },
      )
      .toBe(true);
    await waitForSessionDone(
      apiClient,
      archived.task.id,
      archivedSessionId,
      "Wait for fresh unarchive resume to settle",
      60_000,
    );

    await page.goto(`/t/${genuineFailure.taskId}`);
    await failurePage.waitForLoad();
    const startButton = failurePage.activeChat().getByTestId("task-description-start-button");
    await expect(startButton).toBeVisible();
    const newFailure = genuineFailure.waitForNewFailure(undefined, "unclassified");
    if (mobile) await startButton.tap();
    else await startButton.click();
    await newFailure;

    const failureToast = page.getByTestId("toast-message");
    await expect(failureToast).toHaveCount(1);
    await expect(failureToast).toContainText("Task failed to start");
    await assertNoDocumentHorizontalOverflow(page, "genuine task launch failure");
    await page.screenshot({
      path: testInfo.outputPath(
        `archive-resume-${mobile ? "mobile" : "desktop"}-genuine-failure.png`,
      ),
      fullPage: true,
    });
    await prCapture.screenshot("genuine-launch-failure", {
      caption: "A genuine launch failure remains visible on its own task.",
      fullPage: true,
    });
    const finalFailureSessions = await apiClient.listTaskSessions(genuineFailure.taskId);
    expect(finalFailureSessions.sessions).toHaveLength(1);
    expect(finalFailureSessions.sessions[0]).toMatchObject({
      id: genuineFailure.sessionId,
      state: "FAILED",
    });
  } finally {
    await genuineFailure.dispose();
  }
}
