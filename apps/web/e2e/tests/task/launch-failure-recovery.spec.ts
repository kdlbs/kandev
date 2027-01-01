import {
  pointSeedRepositoryAtFailingOrigin,
  pointSeedRepositoryAtUnresolvedOrigin,
  restoreSeedRepositoryOrigin,
  test,
  expect,
} from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  assertContributionFetchRecovery,
  CONTRIBUTION_FETCH_FAILURE,
  seedFreshRemoteFailureTask,
} from "../../helpers/remote-failure-fixture";
import type { ApiClient } from "../../helpers/api-client";
import { waitForSessionDone } from "../../helpers/session";
import { readTranscriptScrollState, setTranscriptScrollTop } from "../../helpers/transcript-scroll";
import { SessionPage } from "../../pages/session-page";
import {
  checkRecoveryNoticeAction,
  openRecoveryTechnicalDetails,
} from "../../helpers/recovery-notice";

type LaunchError = {
  scope?: "session" | "task";
  session_id?: string;
  task_repository_id?: string;
  stamp?: string;
  category?: string;
  recovery_actions?: string[];
  preview?: string;
  details?: string;
};

async function taskLaunchError(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
): Promise<LaunchError | null> {
  const { tasks } = await apiClient.listTasks(workspaceId);
  const task = tasks.find((candidate: { id: string }) => candidate.id === taskId);
  const summary = task?.status_summary as
    | {
        task_error?: LaunchError | null;
        active_error?: LaunchError | null;
      }
    | null
    | undefined;
  const legacyTaskError = summary?.active_error;
  return (
    summary?.task_error ??
    (legacyTaskError && !legacyTaskError.session_id && legacyTaskError.scope !== "session"
      ? legacyTaskError
      : null)
  );
}

async function waitForTaskLaunchError(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
  category?: string,
): Promise<LaunchError> {
  await expect
    .poll(
      async () => {
        const error = await taskLaunchError(apiClient, workspaceId, taskId);
        return Boolean(error?.stamp && (!category || error.category === category));
      },
      { timeout: 60_000, message: `waiting for typed launch error on ${taskId}` },
    )
    .toBe(true);
  const error = await taskLaunchError(apiClient, workspaceId, taskId);
  if (!error?.stamp) throw new Error(`task ${taskId} has no typed launch error`);
  return error;
}

async function waitForLaunchErrorCleared(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
): Promise<void> {
  await expect
    .poll(async () => (await taskLaunchError(apiClient, workspaceId, taskId)) === null, {
      timeout: 60_000,
      message: `waiting for launch error ${taskId} to clear`,
    })
    .toBe(true);
}

async function recoveryWorkflow(apiClient: ApiClient, workspaceId: string, name: string) {
  const workflow = await apiClient.createWorkflow(workspaceId, name);
  const waiting = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0);
  const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2, {
    complete_task_on_enter: true,
  });
  await apiClient.updateWorkflowStep(review.id, {
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  return { workflow, waiting, review, done };
}

test.describe("task launch failure recovery", () => {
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
      title: "Contribution fetch failure",
      prepareError: CONTRIBUTION_FETCH_FAILURE,
    });
    try {
      await assertContributionFetchRecovery(testPage, fixture, false);
      await testPage.screenshot({ path: testInfo.outputPath("contribution-fetch-desktop.png") });
    } finally {
      await fixture.cleanup();
    }
  });

  test("gates a closed PR before session creation and persists Mark review done", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);

    const { workflow, waiting, review, done } = await recoveryWorkflow(
      apiClient,
      seedData.workspaceId,
      `Launch recovery gate ${Date.now()}`,
    );
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser("test-user");
    await apiClient.mockGitHubAddPRs([
      {
        number: 1201,
        title: "Merged launch fixture",
        state: "closed",
        head_branch: "feature/merged-launch-fixture",
        base_branch: "main",
        author_login: "test-user",
        repo_owner: "testorg",
        repo_name: "testrepo",
      },
    ]);

    const task = await apiClient.createTask(seedData.workspaceId, "Closed PR launch fixture", {
      workflow_id: workflow.id,
      workflow_step_id: waiting.id,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      repositories: [
        {
          repository_id: seedData.repositoryId,
          base_branch: "main",
          checkout_branch: "feature/merged-launch-fixture",
          pr_number: 1201,
        },
      ],
      metadata: { agent_profile_id: seedData.agentProfileId },
    });
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      repository_id: seedData.repositoryId,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 1201,
      pr_url: "https://github.com/testorg/testrepo/pull/1201",
      pr_title: "Merged launch fixture",
      head_branch: "feature/merged-launch-fixture",
      base_branch: "main",
      author_login: "test-user",
      state: "closed",
    });

    await apiClient.moveTask(task.id, workflow.id, review.id);
    const launchError = await waitForTaskLaunchError(
      apiClient,
      seedData.workspaceId,
      task.id,
      "pr_already_closed",
    );
    expect(launchError.recovery_actions).toEqual(["mark_review_done"]);

    const sessionsBeforeOpen = await apiClient.listTaskSessions(task.id);
    expect(sessionsBeforeOpen.sessions).toHaveLength(0);

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sharedError = testPage.getByTestId("task-shared-error");
    await expect(sharedError).toBeVisible({ timeout: 30_000 });
    await expect(sharedError).toContainText("The linked pull request is already closed or merged.");
    await testPage.getByTestId("task-shared-error-details").click();
    const card = testPage.getByTestId("task-launch-error-entry");
    await expect(card).toHaveCount(1);

    await testPage.reload();
    await session.waitForLoad();
    await expect(testPage.getByTestId("task-shared-error")).toBeVisible();
    await testPage.getByTestId("task-shared-error-details").click();
    await expect(testPage.getByTestId("task-launch-error-entry")).toHaveCount(1);
    await testPage.getByTestId("task-launch-mark_review_done-button").click();

    await expect
      .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, {
        timeout: 30_000,
        message: "waiting for the task to move to Done",
      })
      .toBe(done.id);
    await waitForLaunchErrorCleared(apiClient, seedData.workspaceId, task.id);
    expect((await apiClient.listTaskSessions(task.id)).sessions).toHaveLength(0);

    await testPage.screenshot({
      path: testInfo.outputPath("closed-pr-launch-gate-desktop.png"),
      fullPage: true,
    });
  });

  test("recovers an exact task-repository row and persists the self-heal", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(150_000);
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      `Missing base recovery ${Date.now()}`,
    );
    const waiting = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0);
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.updateWorkflowStep(review.id, {
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    await apiClient.updateRepository(seedData.repositoryId, {
      default_branch: "default-branch-that-no-longer-exists",
      pull_before_worktree: false,
    });
    const task = await apiClient.createTask(
      seedData.workspaceId,
      "Missing base branch recovery fixture",
      {
        description: "/e2e:simple-message",
        workflow_id: workflow.id,
        workflow_step_id: waiting.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
        repositories: [
          {
            repository_id: seedData.repositoryId,
            base_branch: "branch-that-no-longer-exists",
          },
        ],
      },
    );
    const storedTask = await apiClient.getTask(task.id);
    const taskRepository = storedTask.repositories?.[0];
    if (!taskRepository) throw new Error("launch fixture did not create a task repository row");

    pointSeedRepositoryAtUnresolvedOrigin(seedData, backend.tmpDir);

    try {
      await apiClient.moveTask(task.id, workflow.id, review.id);
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const launchError = await waitForTaskLaunchError(apiClient, seedData.workspaceId, task.id);
      expect(launchError.task_repository_id).toBe(taskRepository.id);
      expect(launchError.recovery_actions).toEqual(["retry_default", "pick_base_branch"]);

      await expect(
        testPage.getByTestId("toast-message").filter({
          hasText: "The task launch failed. Open the task details for recovery actions.",
        }),
      ).toHaveCount(0);

      const sharedError = testPage.getByTestId("task-shared-error");
      await expect(sharedError).toBeVisible({ timeout: 30_000 });
      await testPage.getByTestId("task-shared-error-details").click();
      const card = testPage.getByTestId("task-launch-error-entry");
      await expect(card).toHaveCount(1);
      await expect(card).toContainText("The selected base branch is not available.");
      await expect(card.locator("pre")).toBeHidden();
      await expect(testPage.getByTestId("last-agent-error-notice")).toHaveCount(0);
      await expect(testPage.getByTestId("prepare-progress-panel")).toHaveCount(0);
      await expect(testPage.getByTestId("missing-branch-recovery")).toHaveCount(0);
      await expect(testPage.getByTestId("recovery-resume-button")).toHaveCount(0);

      restoreSeedRepositoryOrigin(seedData);
      await testPage.reload();
      await session.waitForLoad();
      await expect(testPage.getByTestId("task-shared-error")).toBeVisible();
      await testPage.getByTestId("task-shared-error-details").click();
      await expect(testPage.getByTestId("task-launch-error-entry")).toHaveCount(1);

      await testPage.getByTestId("task-launch-pick_base_branch-button").click();
      await expect(testPage.getByTestId("task-launch-branch-picker-option-main")).toBeVisible({
        timeout: 30_000,
      });
      await testPage.getByTestId("task-launch-branch-picker-option-main").click();
      await expect(testPage.getByTestId("task-launch-branch-picker-option-main")).toHaveCount(0);

      await expect
        .poll(async () => (await apiClient.getTask(task.id)).repositories?.[0]?.base_branch, {
          timeout: 60_000,
          message: "waiting for the exact task repository base to self-heal",
        })
        .toBe("main");
      await waitForLaunchErrorCleared(apiClient, seedData.workspaceId, task.id);

      await expect
        .poll(
          async () => {
            const { sessions } = await apiClient.listTaskSessions(task.id);
            return sessions.some((item) =>
              ["RUNNING", "WAITING_FOR_INPUT", "IDLE", "COMPLETED"].includes(item.state),
            );
          },
          { timeout: 60_000, message: "waiting for the recovered session to launch" },
        )
        .toBe(true);

      await expect(
        testPage.getByTestId("toast-message").filter({ hasText: "Recovery could not start" }),
      ).toHaveCount(0);

      await assertNoDocumentHorizontalOverflow(testPage, "desktop launch recovery");
      await testPage.screenshot({
        path: testInfo.outputPath("missing-base-recovery-desktop.png"),
        fullPage: true,
      });
    } finally {
      restoreSeedRepositoryOrigin(seedData);
      await apiClient.updateRepository(seedData.repositoryId, {
        default_branch: "main",
        pull_before_worktree: true,
      });
    }
  });

  test("starts from the local base when origin refresh fails", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(150_000);

    const { workflow, waiting, review } = await recoveryWorkflow(
      apiClient,
      seedData.workspaceId,
      "Local base refresh",
    );
    const task = await apiClient.createTask(
      seedData.workspaceId,
      "Local base refresh fallback fixture",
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
          { timeout: 60_000, message: "waiting for the local-base session to launch" },
        )
        .toBe(true);

      await expect
        .poll(() => taskLaunchError(apiClient, seedData.workspaceId, task.id), {
          timeout: 30_000,
          message: "waiting for the local-base launch error to remain clear",
        })
        .toBeNull();
      await expect(testPage.getByTestId("task-launch-error-entry")).toHaveCount(0);

      await assertNoDocumentHorizontalOverflow(testPage, "desktop local-base recovery");
      await testPage.screenshot({
        path: testInfo.outputPath("local-base-refresh-desktop.png"),
        fullPage: true,
      });
    } finally {
      restoreSeedRepositoryOrigin(seedData);
    }
  });

  test("retains session failure after automatic recovery and output", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Bootstrap recovery presentation ${Date.now()}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("bootstrap recovery fixture has no session");
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "Waiting for bootstrap recovery fixture to settle",
    );
    await apiClient.seedAgentMessages(task.session_id, 40, "bootstrap history");

    const failureStamp = "bootstrap-presentation-e2e";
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
          agent_execution_id: "bootstrap-execution-e2e",
          execution_id: "650e8400-e29b-41d4-a716-446655440000",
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
        execution_id: "650e8400-e29b-41d4-a716-446655440000",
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

    await prCapture.screenshot("active-recovery-desktop", {
      caption: "Desktop chat shows the failure summary alongside the recovery actions.",
      fullPage: true,
    });
    await openRecoveryTechnicalDetails(testPage, recoveryCard);
    await expect(detailsPanel).toHaveAttribute("open", "");
    await expect(detailsPanel).toContainText("Attempt: resume-1");
    await expect(detailsPanel).toContainText("Phase: bootstrap");
    await expect(detailsPanel).toContainText("The required contribution access was denied.");
    await expect(
      testPage.getByTestId("session-recovery-card").getByTestId("recovery-resume-button"),
    ).toBeVisible();
    await checkRecoveryNoticeAction(testPage, testPage, "recovery-fresh-button", (action) =>
      expect(action).toBeVisible(),
    );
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
          agent_execution_id: "bootstrap-execution-e2e",
          execution_id: "650e8400-e29b-41d4-a716-446655440000",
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

    const nextFailureStamp = "bootstrap-presentation-e2e-new";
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
          agent_execution_id: "bootstrap-execution-e2e-new",
          execution_id: "650e8400-e29b-41d4-a716-446655440001",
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
        execution_id: "650e8400-e29b-41d4-a716-446655440001",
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
    await assertNoDocumentHorizontalOverflow(testPage, "bootstrap recovery presentation");

    await testPage.screenshot({
      path: testInfo.outputPath("bootstrap-recovery-presentation-desktop.png"),
      fullPage: true,
    });
    await prCapture.screenshot("bootstrap-recovery-card-desktop", {
      caption: "Desktop transcript keeps recovered session failure history and current actions.",
      fullPage: true,
    });
  });
});
