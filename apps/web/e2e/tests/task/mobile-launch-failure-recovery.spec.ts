// Filename starts with "mobile-" so this runs in the mobile-chrome project.
import {
  pointSeedRepositoryAtFailingOrigin,
  pointSeedRepositoryAtUnresolvedOrigin,
  resetSeedRepositoryCheckout,
  restoreSeedRepositoryOrigin,
  test,
  expect,
} from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { ApiClient } from "../../helpers/api-client";
import { mobileTaskHeader, switchMobileTaskView } from "../../helpers/mobile-task-views";
import { waitForSessionDone, waitForWorkspacePath } from "../../helpers/session";
import { readTranscriptScrollState, setTranscriptScrollTop } from "../../helpers/transcript-scroll";
import {
  assertContributionFetchRecovery,
  CONTRIBUTION_FETCH_FAILURE,
  FRESH_REMOTE_FAILURE_ERROR,
  FRESH_REMOTE_FAILURE_PREPARE_OUTPUT,
  seedFailedSiblingSession,
  seedFreshRemoteFailureTask,
} from "../../helpers/remote-failure-fixture";
import { SessionPage } from "../../pages/session-page";
import {
  checkRecoveryNoticeAction,
  openRecoveryTechnicalDetails,
} from "../../helpers/recovery-notice";

test.use({ trace: "retain-on-failure" });

async function taskLaunchError(apiClient: ApiClient, workspaceId: string, taskId: string) {
  const { tasks } = await apiClient.listTasks(workspaceId);
  const summary = tasks.find((candidate) => candidate.id === taskId)?.status_summary;
  const legacy = summary?.active_error;
  return (
    summary?.task_error ??
    (legacy && !legacy.session_id && legacy.scope !== "session" ? legacy : null)
  );
}

async function waitForLaunchError(apiClient: ApiClient, workspaceId: string, taskId: string) {
  await expect
    .poll(
      async () => {
        const error = await taskLaunchError(apiClient, workspaceId, taskId);
        return Boolean(error?.stamp && error.category === "base_branch_missing");
      },
      { timeout: 60_000, message: "waiting for the mobile launch-error projection" },
    )
    .toBe(true);
}

test.describe("mobile task launch failure recovery", () => {
  test("shows a safe contribution fetch failure after reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    const fixture = await seedFreshRemoteFailureTask({
      apiClient,
      backend,
      seedData,
      title: "Mobile contribution fetch failure",
      prepareError: CONTRIBUTION_FETCH_FAILURE,
    });
    try {
      await assertContributionFetchRecovery(testPage, fixture, true);
      await testPage.screenshot({ path: testInfo.outputPath("contribution-fetch-phone.png") });
    } finally {
      await fixture.cleanup();
    }
  });

  test("uses the phone branch sheet and keeps recovery controls reachable", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(150_000);
    resetSeedRepositoryCheckout(seedData, backend.tmpDir);

    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      `Mobile missing base recovery ${Date.now()}`,
    );
    const waiting = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0);
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.updateWorkflowStep(review.id, {
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    await apiClient.updateRepository(seedData.repositoryId, {
      default_branch: "mobile-default-branch-that-no-longer-exists",
      pull_before_worktree: false,
    });
    const task = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile missing base branch recovery fixture",
      {
        description: "/e2e:simple-message",
        workflow_id: workflow.id,
        workflow_step_id: waiting.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
        repositories: [
          {
            repository_id: seedData.repositoryId,
            base_branch: "mobile-branch-that-no-longer-exists",
          },
        ],
      },
    );
    const storedTask = await apiClient.getTask(task.id);
    const taskRepository = storedTask.repositories?.[0];
    if (!taskRepository) throw new Error("mobile fixture did not create a task repository row");

    pointSeedRepositoryAtUnresolvedOrigin(seedData, backend.tmpDir);

    try {
      await apiClient.moveTask(task.id, workflow.id, review.id);
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await waitForLaunchError(apiClient, seedData.workspaceId, task.id);

      const sharedError = testPage.getByTestId("task-shared-error");
      await expect(sharedError).toBeVisible({ timeout: 30_000 });
      const fixedHeader = mobileTaskHeader(testPage);
      await expect(fixedHeader).toBeVisible();
      const [headerBox, errorBox] = await Promise.all([
        fixedHeader.boundingBox(),
        sharedError.boundingBox(),
      ]);
      expect(headerBox).not.toBeNull();
      expect(errorBox).not.toBeNull();
      if (!headerBox || !errorBox) throw new Error("mobile shared-error geometry is unavailable");
      expect(errorBox.y).toBeGreaterThanOrEqual(headerBox.y + headerBox.height);
      await testPage.getByTestId("task-shared-error-details").tap();
      const card = testPage.getByTestId("task-launch-error-entry");
      await expect(card).toHaveCount(1);
      await expect(testPage.getByTestId("last-agent-error-notice")).toHaveCount(0);
      await expect(testPage.getByTestId("prepare-progress-panel")).toHaveCount(0);
      await expect(testPage.getByTestId("missing-branch-recovery")).toHaveCount(0);
      await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(0);
      const actionButtons = card.locator("button[data-testid^='task-launch-']");
      await expect(actionButtons).not.toHaveCount(0);
      for (const button of await actionButtons.all()) {
        await expect(button).toBeVisible();
        await expect(button).toBeInViewport();
        const box = await button.boundingBox();
        expect(box).not.toBeNull();
        expect(box!.height).toBeGreaterThanOrEqual(44);
      }

      restoreSeedRepositoryOrigin(seedData);
      await testPage.reload();
      await session.waitForLoad();
      await expect(testPage.getByTestId("task-shared-error")).toBeVisible();
      await testPage.getByTestId("task-shared-error-details").tap();
      await testPage.getByTestId("task-launch-pick_base_branch-button").tap();
      await expect(testPage.getByTestId("task-launch-branch-picker-mobile")).toBeVisible({
        timeout: 30_000,
      });
      const pickerScroll = testPage.getByTestId("task-launch-branch-picker-scroll");
      await expect(pickerScroll).toBeVisible();
      await expect
        .poll(async () => pickerScroll.evaluate((node) => getComputedStyle(node).overflowY))
        .toBe("auto");

      const branchOption = testPage.getByTestId("task-launch-branch-picker-option-main");
      await expect(branchOption).toBeVisible({ timeout: 30_000 });
      await expect(branchOption).toBeInViewport();
      await expect(pickerScroll.getByRole("option").first()).toHaveAttribute(
        "data-testid",
        "task-launch-branch-picker-option-main",
      );
      const optionBox = await branchOption.boundingBox();
      expect(optionBox).not.toBeNull();
      expect(optionBox!.height).toBeGreaterThanOrEqual(44);
      await branchOption.tap();
      await expect(testPage.getByTestId("task-launch-branch-picker-mobile")).toHaveCount(0);

      await expect
        .poll(async () => (await apiClient.getTask(task.id)).repositories?.[0]?.base_branch, {
          timeout: 60_000,
          message: "waiting for mobile row-scoped recovery",
        })
        .toBe("main");
      await expect
        .poll(() => taskLaunchError(apiClient, seedData.workspaceId, task.id), {
          timeout: 60_000,
          message: "waiting for the mobile launch error to clear",
        })
        .toBeNull();

      expect(taskRepository.id).toBe((await apiClient.getTask(task.id)).repositories?.[0]?.id);
      await assertNoDocumentHorizontalOverflow(testPage, "mobile launch recovery");
      await testPage.screenshot({
        path: testInfo.outputPath("missing-base-recovery-mobile.png"),
        fullPage: true,
      });
    } finally {
      restoreSeedRepositoryOrigin(seedData);
      resetSeedRepositoryCheckout(seedData, backend.tmpDir);
      await apiClient.updateRepository(seedData.repositoryId, {
        default_branch: "main",
        pull_before_worktree: true,
      });
    }
  });

  test("starts from the local base when origin refresh fails on the phone", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(150_000);
    resetSeedRepositoryCheckout(seedData, backend.tmpDir);

    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Mobile local base refresh",
    );
    const waiting = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0);
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.updateWorkflowStep(review.id, {
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    const task = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile local base refresh fallback fixture",
      {
        description: "/e2e:simple-message",
        workflow_id: workflow.id,
        workflow_step_id: waiting.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
        repositories: [{ repository_id: seedData.repositoryId, base_branch: "main" }],
      },
    );

    pointSeedRepositoryAtFailingOrigin(seedData, backend.tmpDir);
    try {
      await apiClient.moveTask(task.id, workflow.id, review.id);
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await expect
        .poll(
          async () => {
            const { sessions } = await apiClient.listTaskSessions(task.id);
            return sessions.some((item) =>
              ["RUNNING", "WAITING_FOR_INPUT", "IDLE", "COMPLETED"].includes(item.state),
            );
          },
          { timeout: 60_000, message: "waiting for the mobile local-base session to launch" },
        )
        .toBe(true);

      await expect
        .poll(() => taskLaunchError(apiClient, seedData.workspaceId, task.id), {
          timeout: 30_000,
          message: "waiting for the mobile local-base launch error to remain clear",
        })
        .toBeNull();
      await expect(testPage.getByTestId("task-launch-error-entry")).toHaveCount(0);

      await assertNoDocumentHorizontalOverflow(testPage, "mobile local-base recovery");
      await testPage.screenshot({
        path: testInfo.outputPath("local-base-refresh-mobile.png"),
        fullPage: true,
      });
    } finally {
      restoreSeedRepositoryOrigin(seedData);
      resetSeedRepositoryCheckout(seedData, backend.tmpDir);
    }
  });

  test("retains session failure history with stacked touch controls", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Mobile bootstrap recovery presentation ${Date.now()}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("mobile bootstrap recovery fixture has no session");
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "Waiting for mobile bootstrap recovery fixture to settle",
    );
    await apiClient.seedAgentMessages(task.session_id, 40, "mobile bootstrap history");

    const failureStamp = "mobile-bootstrap-presentation-e2e";
    const failureCreatedAt = new Date().toISOString();
    const longDetails = Array.from(
      { length: 12 },
      (_, index) => `agent_bootstrap; diagnostic_line=${index + 1}; cause=permission_denied`,
    ).join("\n");
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      errorMessage: "The agent could not start.",
      sessionId: task.session_id,
      agentProfileId: seedData.agentProfileId,
      metadata: {
        last_agent_error: {
          message: "The agent could not start.",
          occurred_at: failureCreatedAt,
          agent_execution_id: "mobile-bootstrap-execution-e2e",
          execution_id: "650e8400-e29b-41d4-a716-446655440002",
          phase: "bootstrap",
          attempt_id: "resume-1",
          code: "generic_launch_failure",
          details: longDetails,
          scope: "session",
          stamp: failureStamp,
          causes: [
            {
              operation: "resume",
              code: "permission_denied",
              detail: "The required contribution access was denied.",
            },
          ],
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "status",
      content: "Agent startup failed: The agent could not start.",
      createdAt: failureCreatedAt,
      metadata: {
        recovery_actions: true,
        scope: "session",
        error_stamp: failureStamp,
        error_output: longDetails,
        phase: "bootstrap",
        attempt_id: "resume-1",
        execution_id: "650e8400-e29b-41d4-a716-446655440002",
        causes: [
          {
            operation: "resume",
            code: "permission_denied",
            detail: "The required contribution access was denied.",
          },
        ],
        actions: [
          {
            type: "ws_request",
            label: "Resume session",
            icon: "refresh",
            test_id: "recovery-resume-button",
            params: {
              method: "session.recover",
              payload: { task_id: task.id, session_id: task.session_id, action: "resume" },
            },
          },
          {
            type: "ws_request",
            label: "Start fresh session",
            icon: "player-play",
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
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const failureText = "Agent startup failed: The agent could not start.";
    const failureRows = testPage.getByTestId("session-recovery-history");
    await expect(failureRows).toHaveCount(0, { timeout: 30_000 });
    const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
    await expect(recoveryCard).toBeVisible({ timeout: 30_000 });
    await expect(recoveryCard).toContainText("Required contribution access was denied.");
    await openRecoveryTechnicalDetails(testPage, recoveryCard);
    const detailsPanel = recoveryCard.locator("details");
    await expect(detailsPanel).toHaveAttribute("open", "");
    await expect(detailsPanel).toContainText("Attempt: resume-1");
    await expect(detailsPanel).toContainText("Phase: bootstrap");
    await openRecoveryTechnicalDetails(testPage, recoveryCard);
    await expect(testPage.getByTestId("task-shared-error")).toHaveCount(0);
    const transcript = session.activeChat().locator(".chat-message-list").first();
    await expect
      .poll(async () => (await readTranscriptScrollState(transcript)).scrollOwnerCount)
      .toBe(1);
    const initialScroll = await readTranscriptScrollState(transcript);
    expect(initialScroll.scrollHeight).toBeGreaterThan(initialScroll.clientHeight);
    expect(initialScroll.scrollTop).toBeGreaterThan(0);

    for (const testId of ["recovery-resume-button", "recovery-fresh-button"]) {
      await checkRecoveryNoticeAction(testPage, testPage, testId, async (button) => {
        await expect(button).toBeVisible();
        await expect(button).toBeInViewport();
        const box = await button.boundingBox();
        expect(box).not.toBeNull();
        expect(box!.height).toBeGreaterThanOrEqual(44);
      });
    }

    await prCapture.screenshot("active-recovery-mobile", {
      caption: "Mobile chat shows the failure summary alongside the recovery actions.",
      fullPage: true,
    });
    await openRecoveryTechnicalDetails(testPage, recoveryCard);
    await expect(detailsPanel).toHaveAttribute("open", "");
    await expect(detailsPanel).toContainText("Attempt: resume-1");
    await expect(detailsPanel).toContainText("Phase: bootstrap");
    await expect(detailsPanel).toContainText("The required contribution access was denied.");
    const expandedScroll = await readTranscriptScrollState(transcript);
    expect(expandedScroll.scrollOwnerCount).toBe(1);
    expect(expandedScroll.scrollHeight).toBeGreaterThan(expandedScroll.clientHeight);
    const middleScrollTop = await setTranscriptScrollTop(
      transcript,
      Math.floor((expandedScroll.scrollHeight - expandedScroll.clientHeight) / 2),
    );
    expect(middleScrollTop).toBeGreaterThan(0);

    const resolutionAt = new Date(Date.now() + 1_000).toISOString();
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      errorMessage: "",
      sessionId: task.session_id,
      agentProfileId: seedData.agentProfileId,
      metadata: {
        recovery_resolved_at: resolutionAt,
        recovery_resolutions: [
          {
            error_stamp: failureStamp,
            attempt_id: "resume-1",
            resolved_at: resolutionAt,
          },
        ],
        last_agent_error: {
          message: "The agent could not start.",
          occurred_at: failureCreatedAt,
          agent_execution_id: "mobile-bootstrap-execution-e2e",
          execution_id: "650e8400-e29b-41d4-a716-446655440002",
          phase: "bootstrap",
          attempt_id: "resume-1",
          code: "generic_launch_failure",
          details: longDetails,
          scope: "session",
          stamp: failureStamp,
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "script_execution",
      content: "Agent resumed",
      createdAt: new Date(Date.now() + 2_000).toISOString(),
      metadata: {
        script_type: "agent_boot",
        is_resuming: true,
        status: "exited",
        exit_code: 0,
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "message",
      content: "Recovered agent output",
      createdAt: new Date(Date.now() + 3_000).toISOString(),
    });
    await expect(failureRows).toHaveCount(0);
    await expect
      .poll(async () => (await readTranscriptScrollState(transcript)).scrollTop)
      .toBeGreaterThanOrEqual(Math.max(0, middleScrollTop - 2));

    const nextFailureStamp = "mobile-bootstrap-presentation-e2e-new";
    const nextFailureCreatedAt = new Date(Date.now() + 4_000).toISOString();
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      errorMessage: "The agent could not start.",
      sessionId: task.session_id,
      agentProfileId: seedData.agentProfileId,
      metadata: {
        recovery_resolved_at: resolutionAt,
        recovery_resolutions: [
          {
            error_stamp: failureStamp,
            attempt_id: "resume-1",
            resolved_at: resolutionAt,
          },
        ],
        last_agent_error: {
          message: "The agent could not start.",
          occurred_at: nextFailureCreatedAt,
          agent_execution_id: "mobile-bootstrap-execution-e2e-new",
          execution_id: "650e8400-e29b-41d4-a716-446655440003",
          phase: "bootstrap",
          attempt_id: "resume-2",
          code: "generic_launch_failure",
          details: longDetails,
          scope: "session",
          stamp: nextFailureStamp,
          causes: [
            {
              operation: "resume",
              code: "workspace_unavailable",
              detail: "The project folder could not be opened.",
            },
          ],
        },
      },
    });
    await apiClient.seedSessionMessage(task.session_id, {
      type: "status",
      content: failureText,
      createdAt: nextFailureCreatedAt,
      metadata: {
        recovery_actions: true,
        scope: "session",
        error_stamp: nextFailureStamp,
        error_output: longDetails,
        phase: "bootstrap",
        attempt_id: "resume-2",
        execution_id: "650e8400-e29b-41d4-a716-446655440003",
        causes: [
          {
            operation: "resume",
            code: "workspace_unavailable",
            detail: "The project folder could not be opened.",
          },
        ],
        actions: [
          {
            type: "ws_request",
            label: "Resume session",
            icon: "refresh",
            test_id: "recovery-resume-button",
            params: {
              method: "session.recover",
              payload: { task_id: task.id, session_id: task.session_id, action: "resume" },
            },
          },
        ],
      },
    });
    await expect(failureRows).toHaveCount(1);
    const failureRow = failureRows.first();
    await expect(failureRow.getByTestId("recovery-resume-button")).toHaveCount(0);
    await expect(recoveryCard.getByTestId("recovery-resume-button")).toBeVisible();

    await testPage.reload();
    await session.waitForLoad();
    const reloadedFailureRows = testPage.getByTestId("session-recovery-history");
    await expect(reloadedFailureRows).toHaveCount(1);
    await expect(
      reloadedFailureRows.first().getByTestId("session-recovery-resolved"),
    ).toBeVisible();
    await expect(reloadedFailureRows.first().getByTestId("recovery-resume-button")).toHaveCount(0);
    await expect(
      testPage.getByTestId("session-recovery-card").getByTestId("recovery-resume-button"),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "mobile bootstrap recovery presentation");

    await testPage.screenshot({
      path: testInfo.outputPath("bootstrap-recovery-presentation-mobile.png"),
      fullPage: true,
    });
    await prCapture.screenshot("bootstrap-recovery-card-mobile", {
      caption: "Mobile transcript keeps recovered session failure history and current actions.",
      fullPage: true,
    });
  });

  test("shows one clean phone recovery card for a fresh remote setup failure", async ({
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
      title: `Mobile fresh remote failure ${Date.now()}`,
    });
    try {
      await testPage.goto(`/t/${fixture.taskId}?sessionId=${fixture.sessionId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();

      const panel = session.activeChat().getByTestId("prepare-progress-panel");
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await panel.getByRole("button", { name: /show preparation details/i }).tap();
      const panelText = (await panel.textContent()) ?? "";
      expect(panelText).not.toContain("\u001b");
      expect(panelText).toContain("Installing backend dependencies...");
      expect(panelText).toContain(FRESH_REMOTE_FAILURE_ERROR);
      await expect(
        panel.locator("pre").filter({ hasText: FRESH_REMOTE_FAILURE_ERROR }),
      ).toHaveCount(1);

      const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
      await expect(recoveryCard).toBeVisible({ timeout: 30_000 });
      await expect(recoveryCard).toContainText(
        "Environment setup failed before the agent started. Retry setup to provision a new sandbox.",
      );
      await expect(recoveryCard).not.toContainText("restore the workspace in read-only mode");
      await expect(testPage.getByTestId("session-recovery-history")).toHaveCount(0);
      await expect(testPage.getByText(/Saved messages haven't been checked/i)).toHaveCount(0);
      await expect(testPage.getByTestId("remote-continuity-warning")).toHaveCount(0);

      await checkRecoveryNoticeAction(
        testPage,
        recoveryCard,
        "recovery-fresh-button",
        async (freshButton) => {
          await expect(freshButton).toContainText("Retry setup");
          const box = await freshButton.boundingBox();
          expect(box).not.toBeNull();
          expect(box!.height).toBeGreaterThanOrEqual(44);
        },
      );
      const details = recoveryCard.getByRole("button", { name: "More actions" });
      const cloudButton = testPage.getByTestId("executor-settings-button");
      await expect(cloudButton).toBeVisible();
      for (const target of [details, cloudButton]) {
        const box = await target.boundingBox();
        expect(box).not.toBeNull();
        expect(box!.height).toBeGreaterThanOrEqual(44);
      }
      await expect(testPage.getByText(FRESH_REMOTE_FAILURE_PREPARE_OUTPUT)).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "mobile fresh remote setup failure");
      await testPage.screenshot({
        path: testInfo.outputPath("fresh-remote-setup-failure-mobile.png"),
        fullPage: true,
      });
    } finally {
      await fixture.cleanup();
    }
  });

  test("keeps phone Files populated when the selected sibling session failed", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Mobile shared environment files ${Date.now()}`,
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
      await waitForSessionDone(apiClient, task.id, task.session_id, "initial mobile mock session");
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

      await testPage.goto(`/t/${task.id}?sessionId=${failedSiblingId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await switchMobileTaskView(testPage, "Files");
      await expect(session.files).toBeVisible({ timeout: 15_000 });
      await expect(session.files.getByTestId("workspace-unavailable")).toHaveCount(0);
      await expect(session.files.getByTestId("file-tree-node").first()).toBeVisible({
        timeout: 30_000,
      });
      await expect(testPage.getByTestId("last-agent-error-notice")).toHaveCount(0);
    } finally {
      await apiClient.deleteTask(task.id).catch(() => undefined);
    }
  });
});
