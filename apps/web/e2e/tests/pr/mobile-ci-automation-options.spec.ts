import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";

const OWNER = "acme";
const REPO = "demo";
const PR_NUMBER = 144;
const PR_URL = `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`;

async function openAutomationPanel(drawer: ReturnType<SessionPage["prStatusChipDrawer"]>) {
  const trigger = drawer.getByTestId("pr-ci-automation-trigger");
  if ((await trigger.getAttribute("aria-expanded")) !== "true") {
    await trigger.tap();
  }
}

function manyRunningChecks(count: number) {
  return Array.from({ length: count }, (_, index) => ({
    name: `Mobile lifecycle check ${index + 1}/${count} / run`,
    status: "in_progress",
    html_url: `https://example.com/checks/${index + 1}`,
  }));
}

async function seedTaskWithPR(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  prOverrides: Partial<Parameters<ApiClient["mockGitHubAssociateTaskPR"]>[0]> = {},
  taskDescription = "/e2e:simple-message",
) {
  // The task-mode MCP catalog is derived from the providers attached to the
  // task repository before the agent session starts. Keep this fixture's
  // local checkout paired with the GitHub identity of its linked PR so the
  // bound auto-fix outcome tool is discoverable during the first turn.
  await apiClient.updateRepository(seedData.repositoryId, {
    provider: "github",
    provider_host: "https://github.com",
    provider_owner: OWNER,
    provider_name: REPO,
  });
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  await apiClient.mockGitHubAddRepos(OWNER, [
    { full_name: `${OWNER}/${REPO}`, owner: OWNER, name: REPO },
  ]);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: taskDescription,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: task.id,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: OWNER,
    repo: REPO,
    pr_number: PR_NUMBER,
    pr_url: PR_URL,
    pr_title: "Add mobile CI automation options",
    head_branch: "feat/mobile-ci-automation",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    review_state: "approved",
    review_count: 1,
    checks_state: "failure",
    checks_total: 2,
    checks_passing: 1,
    ...prOverrides,
  });
  return task.id;
}

async function interceptLifecycleError(
  testPage: import("@playwright/test").Page,
  repositoryId: string,
) {
  await testPage.route("**/api/v1/github/tasks/*/ci-options", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const response = await route.fetch();
    const options = (await response.json()) as { pr_states?: Array<Record<string, unknown>> };
    await route.fulfill({
      response,
      json: {
        ...options,
        pr_states: [
          ...(options.pr_states ?? []).filter(
            (state) =>
              (state.repository_id !== repositoryId && state.repository_id !== "") ||
              state.pr_number !== PR_NUMBER,
          ),
          {
            repository_id: repositoryId,
            pr_number: PR_NUMBER,
            last_error: "Lifecycle prompt could not be delivered to a task session.",
          },
          {
            repository_id: "",
            pr_number: PR_NUMBER,
            last_error: "Lifecycle prompt could not be delivered to a task session.",
          },
        ],
      },
    });
  });
}

async function interceptTallPRFeedback(testPage: import("@playwright/test").Page) {
  // Match on pathname: the feedback request carries a workspace_id query the
  // glob form would not match.
  await testPage.route(
    (url) => url.pathname === `/api/v1/github/prs/${OWNER}/${REPO}/${PR_NUMBER}`,
    async (route) => {
      await route.fulfill({ json: { checks: manyRunningChecks(30) } });
    },
  );
}

async function primarySessionId(apiClient: ApiClient, taskId: string) {
  const { sessions } = await apiClient.listTaskSessions(taskId);
  const session = sessions.find((item) => item.is_primary) ?? sessions[0];
  if (!session) throw new Error(`Task ${taskId} has no session`);
  return session.id;
}

async function listAutoFixMessages(apiClient: ApiClient, sessionId: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) => message.author_type === "user" && message.content.includes("@ci-auto-fix"),
  );
}

test.describe("mobile PR CI automation options", () => {
  test("drawer exposes automation controls and task prompt settings link", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithPR(apiClient, seedData, "CI automation mobile");

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.prTopbarButton()).toHaveCount(0);
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();

    const drawer = session.prStatusChipDrawer();
    await expect(drawer.getByTestId("pr-ci-automation-controls")).toBeVisible();
    await openAutomationPanel(drawer);
    await expect(
      drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }),
    ).toBeVisible();
    await expect(
      drawer.getByRole("switch", { name: "Auto-merge or requeue when ready" }),
    ).toBeVisible();
    const reviewFollowUp = drawer.getByTestId("ci-review-follow-up-trigger");
    await expect(reviewFollowUp).toHaveAttribute("aria-expanded", "false");
    await expect(reviewFollowUp).toHaveCSS("min-height", "44px");
    await reviewFollowUp.tap();
    await expect(reviewFollowUp).toHaveAttribute("aria-expanded", "true");
    await expect(drawer.getByRole("switch", { name: "Your review is requested" })).toBeVisible();
    await expect(drawer.getByRole("switch", { name: "PR merged" })).toBeVisible();
    await expect(drawer.getByRole("switch", { name: "PR closed without merging" })).toBeVisible();
    const helpPopover = drawer.locator('[data-slot="popover-content"]');
    await drawer.getByTestId("ci-review-requested-help").tap();
    await expect(
      helpPopover.getByText(
        "Wake the agent for any new request, including re-review after changes.",
      ),
    ).toBeVisible();
    await testPage.keyboard.press("Escape");
    await drawer.getByTestId("ci-pr-terminal-help").tap();
    await expect(
      helpPopover.getByText(
        "Wake the agent when review work ends. Choose either or both outcomes.",
      ),
    ).toBeVisible();
    await testPage.keyboard.press("Escape");

    for (const name of ["Your review is requested", "PR merged", "PR closed without merging"]) {
      await expect(drawer.getByRole("switch", { name }).locator("..")).toHaveCSS(
        "min-height",
        "44px",
      );
    }

    await drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }).tap();
    await drawer.getByRole("switch", { name: "Your review is requested" }).tap();
    await drawer.getByRole("switch", { name: "PR closed without merging" }).tap();
    await expect
      .poll(async () => apiClient.getTaskCIAutomationOptions(taskId))
      .toMatchObject({
        auto_fix_enabled: true,
        prompt_on_review_requested: true,
        prompt_on_closed: true,
      });

    await drawer.getByLabel("Edit auto-fix prompt for this task").tap();
    const promptDialog = testPage.getByRole("dialog", { name: "Auto-fix prompt" });
    await expect(promptDialog).toBeVisible();
    await expect(testPage.getByRole("link", { name: "Edit default prompt" })).toHaveAttribute(
      "href",
      "/settings/prompts",
    );
    await expect(promptDialog.getByTestId("ci-auto-fix-pr-feedback-placeholder")).toHaveText(
      "{{pr.feedback}}",
    );
    await expect(promptDialog.getByTestId("ci-auto-fix-pr-feedback-help")).toContainText(
      "new or changed review comments",
    );
    await expect(promptDialog).toContainText("ordinary merge-conflict context");
    await expect(promptDialog).toContainText("actionable queue-removal context");
    await testPage.keyboard.press("Escape");
    await expect(promptDialog).toBeHidden();
    if (!(await drawer.isVisible())) {
      await session.tapPRStatusChip();
    }
    await expect(drawer).toHaveCount(1);
    await expect(drawer).toBeVisible();
    await drawer.getByLabel("Explain CI automation options").tap();
    await expect(testPage.getByRole("tooltip")).toContainText(
      "Auto-fix repairs ordinary merge conflicts and actionable queue removals.",
    );
  });

  test("mobile auto-fix repairs an existing merge conflict once", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const headSHA = "head-conflict-mobile";
    const taskId = await seedTaskWithPR(apiClient, seedData, "CI conflict auto-fix mobile", {
      head_sha: headSHA,
      checks_state: "success",
      checks_total: 1,
      checks_passing: 1,
      unresolved_review_threads: 0,
      mergeable_state: "dirty",
    });
    const sessionId = await primarySessionId(apiClient, taskId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle();
    // Keep the repair active while repeated provider feedback is checked for deduplication.
    await apiClient.updateTaskCIAutomationOptions(taskId, {
      auto_fix_prompt_override:
        '{{pr.feedback}}\ne2e:message("Conflict repair active")\ne2e:delay(60000)',
    });
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await expect(drawer).toHaveCount(1);
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId("pr-ci-automation-controls")).toBeVisible();
    await openAutomationPanel(drawer);
    const autoFixSwitch = drawer.getByRole("switch", { name: "Auto-fix CI and address comments" });
    await expect(autoFixSwitch).toBeVisible();
    await autoFixSwitch.tap();
    await expect(
      session.activeChat().getByText("Conflict repair active", { exact: true }),
    ).toBeVisible();
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: PR_URL,
      pr_title: "Add mobile CI automation options",
      head_branch: "feat/mobile-ci-automation",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      head_sha: headSHA,
      review_state: "approved",
      checks_state: "success",
      checks_total: 1,
      checks_passing: 1,
      unresolved_review_threads: 0,
      mergeable_state: "dirty",
    });

    await expect
      .poll(async () => {
        const options = await apiClient.getTaskCIAutomationOptions(taskId);
        return options.pr_states?.find((item) => item.pr_number === PR_NUMBER)
          ?.auto_fix_round_count;
      })
      .toBe(1);
    await expect(session.prStatusChip().getByTestId("pr-status-auto-fix-chip")).toContainText(
      "Auto-fix 1/10",
    );
    await openAutomationPanel(drawer);
    await drawer.getByTestId("ci-auto-fix-round-help").tap();
    await expect(drawer.getByTestId("ci-auto-fix-round-explanation")).toContainText(
      "If the agent reports no outcome, Kandev may retry the same feedback",
    );
    await testPage.keyboard.press("Escape");
    await expect.poll(() => listAutoFixMessages(apiClient, sessionId)).toHaveLength(1);
    const [firstMessage] = await listAutoFixMessages(apiClient, sessionId);
    expect(firstMessage).toBeDefined();
    expect(firstMessage?.content).toContain("Merge conflict");
    expect(firstMessage?.content).toContain("feat/mobile-ci-automation");
    expect(firstMessage?.content).toContain("main");

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: PR_URL,
      pr_title: "Add mobile CI automation options",
      head_branch: "feat/mobile-ci-automation",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      head_sha: headSHA,
      review_state: "approved",
      checks_state: "success",
      checks_total: 1,
      checks_passing: 1,
      unresolved_review_threads: 0,
      mergeable_state: "dirty",
    });
    await expect
      .poll(async () => {
        const options = await apiClient.getTaskCIAutomationOptions(taskId);
        return options.pr_states?.find((item) => item.pr_number === PR_NUMBER)
          ?.auto_fix_round_count;
      })
      .toBe(1);
    await expect.poll(() => listAutoFixMessages(apiClient, sessionId)).toHaveLength(1);
    await apiClient.updateTaskCIAutomationOptions(taskId, { auto_fix_enabled: false });
    await apiClient.stopSession({ session_id: sessionId, force: true });
  });

  test("drawer keeps two linked PRs' automation switches independent", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithPR(apiClient, seedData, "CI automation mobile independence");
    const secondPRNumber = PR_NUMBER + 1;
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskId,
      workspace_id: seedData.workspaceId,
      owner: OWNER,
      repo: REPO,
      pr_number: secondPRNumber,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${secondPRNumber}`,
      pr_title: "Second PR",
      head_branch: "feat/second",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
    });

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.tapPRStatusChip();

    const drawer = session.prStatusChipDrawer();
    await drawer.getByRole("tab", { name: `${REPO} #${PR_NUMBER}` }).tap();
    await openAutomationPanel(drawer);
    await expect(
      drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }),
    ).toBeVisible();
    await drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }).tap();

    await expect
      .poll(async () => apiClient.getTaskCIAutomationOptions(taskId))
      .toMatchObject({
        pr_options: expect.arrayContaining([
          expect.objectContaining({ pr_number: PR_NUMBER, auto_fix_enabled: true }),
          expect.objectContaining({ pr_number: secondPRNumber, auto_fix_enabled: false }),
        ]),
      });

    await drawer.getByRole("tab", { name: `${REPO} #${secondPRNumber}` }).tap();
    await openAutomationPanel(drawer);
    await expect(
      drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }),
    ).not.toBeChecked();
  });

  test("drawer contains lifecycle errors without horizontal document overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const taskId = await seedTaskWithPR(
      apiClient,
      seedData,
      "CI automation mobile lifecycle error",
    );
    await interceptLifecycleError(testPage, seedData.repositoryId);
    await interceptTallPRFeedback(testPage);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.tapPRStatusChip();

    const drawer = session.prStatusChipDrawer();
    await openAutomationPanel(drawer);
    await drawer.getByTestId("ci-review-follow-up-trigger").tap();
    await expect(drawer.getByRole("switch", { name: "Your review is requested" })).toBeVisible();
    await expect(drawer.getByRole("alert")).toContainText(
      "Lifecycle prompt could not be delivered to a task session.",
    );
    await expect(drawer.getByRole("button", { name: "Refresh" })).toBeVisible();
    await expect(drawer.getByTestId("pr-workflow-row")).toHaveCount(30);

    const scrollBody = drawer.getByTestId("pr-popover-scroll-body");
    await expect(scrollBody).toHaveCSS("overflow-y", "auto");
    const [drawerBox, scrollMetrics, documentMetrics] = await Promise.all([
      drawer.boundingBox(),
      scrollBody.evaluate((element) => ({
        clientHeight: element.clientHeight,
        scrollHeight: element.scrollHeight,
      })),
      testPage.evaluate(() => ({
        clientWidth: document.documentElement.clientWidth,
        scrollWidth: document.documentElement.scrollWidth,
      })),
    ]);
    expect(drawerBox).not.toBeNull();
    expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(documentMetrics.clientWidth);
    expect(scrollMetrics.scrollHeight).toBeGreaterThan(scrollMetrics.clientHeight);
    expect(documentMetrics.scrollWidth).toBeLessThanOrEqual(documentMetrics.clientWidth);
  });

  test("mobile retries one failed automatic merge without page overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const headSHA = "head-auto-merge-retry-mobile";
    const taskId = await seedTaskWithPR(apiClient, seedData, "CI auto-merge retry mobile", {
      head_sha: headSHA,
      checks_state: "success",
      checks_total: 1,
      checks_passing: 1,
      unresolved_review_threads: 0,
      mergeable_state: "clean",
    });
    await apiClient.mockGitHubAddCheckRuns(OWNER, REPO, headSHA, [
      { name: "CI", status: "completed", conclusion: "success" },
    ]);
    await apiClient.mockGitHubSetMergeOutcome(OWNER, REPO, PR_NUMBER, "failed");
    await apiClient.updateTaskCIAutomationOptions(taskId, {
      repository_id: seedData.repositoryId,
      pr_number: PR_NUMBER,
      auto_merge_enabled: true,
    });
    await expect
      .poll(async () => {
        const options = await apiClient.getTaskCIAutomationOptions(taskId);
        const state = options.pr_states.find((item) => item.pr_number === PR_NUMBER);
        return { kind: state?.last_error_kind, result: state?.last_merge_result };
      })
      .toEqual({ kind: "auto_merge", result: "failed" });

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await openAutomationPanel(drawer);
    const retry = drawer.getByRole("button", { name: "Retry" });
    await expect(retry).toBeVisible();
    await waitForFiniteAnimations(drawer);
    const retryBox = await retry.boundingBox();
    expect(retryBox).not.toBeNull();
    // The settled transform can still introduce subpixel subtraction error.
    expect(retryBox!.height + 0.001).toBeGreaterThanOrEqual(44);
    expect(retryBox!.width + 0.001).toBeGreaterThanOrEqual(44);

    await apiClient.mockGitHubSetMergeOutcome(OWNER, REPO, PR_NUMBER, "queued");
    await retry.tap();

    await expect.poll(() => apiClient.mockGitHubGetMergeAttempts()).toHaveLength(2);
    const attempts = await apiClient.mockGitHubGetMergeAttempts();
    expect(attempts.every((attempt) => attempt.expected_head_sha === headSHA)).toBe(true);
    await expect
      .poll(async () => {
        const options = await apiClient.getTaskCIAutomationOptions(taskId);
        const state = options.pr_states.find((item) => item.pr_number === PR_NUMBER);
        return { error: state?.last_error ?? null, result: state?.last_merge_result };
      })
      .toEqual({ error: null, result: "accepted" });
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
  });

  test("mobile merge queue recovery proves repair and new-head requeue", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const queuedHead = "head-queued-mobile";
    const replacementHead = "head-replacement-mobile";
    const taskId = await seedTaskWithPR(
      apiClient,
      seedData,
      "CI mobile merge queue recovery",
      {
        head_sha: queuedHead,
        checks_state: "success",
        checks_total: 1,
        checks_passing: 1,
        unresolved_review_threads: 0,
        mergeable_state: "clean",
        merge_queue_state: "queued",
        merge_queue_position: 1,
        merge_queue_entry_id: "entry-mobile-a",
        merge_queue_entry_head_sha: queuedHead,
      },
      'e2e:delay(60000)\ne2e:message("queue recovery fixture still running")',
    );
    await apiClient.mockGitHubSetMergeOutcome(OWNER, REPO, PR_NUMBER, "queued");
    await interceptTallPRFeedback(testPage);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await openAutomationPanel(drawer);
    await expect(drawer.getByText("Merge queue automation")).toBeVisible();
    await expect(drawer.getByText("PR #144 is in the merge queue")).toBeVisible();
    await expect(drawer.getByTestId("ci-merge-queue-recovery-status")).toContainText(
      "Active merge queue attempt",
    );
    await expect(drawer.getByRole("switch")).toHaveCount(2);
    await expect(
      drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }).locator(".."),
    ).toHaveCSS("min-height", "44px");
    await expect(
      drawer.getByRole("switch", { name: "Auto-merge or requeue when ready" }).locator(".."),
    ).toHaveCSS("min-height", "44px");

    await drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }).tap();
    await drawer.getByRole("switch", { name: "Auto-merge or requeue when ready" }).tap();
    await expect
      .poll(async () => apiClient.getTaskCIAutomationOptions(taskId))
      .toMatchObject({
        pr_options: expect.arrayContaining([
          expect.objectContaining({
            pr_number: PR_NUMBER,
            auto_fix_enabled: true,
            auto_merge_enabled: true,
          }),
        ]),
      });
    await expect.poll(() => apiClient.mockGitHubGetMergeAttempts()).toHaveLength(0);

    await apiClient.mockGitHubTransitionMergeQueue({
      task_id: taskId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      head_sha: queuedHead,
      merge_queue_state: "",
      merge_queue_entry_id: "",
      merge_queue_entry_head_sha: "",
      merge_queue_last_removal_id: "removal-mobile-a",
      merge_queue_last_removed_at: new Date().toISOString(),
      merge_queue_last_removal_reason: "checks failed on merge group",
      merge_queue_last_removal_before_sha: "merge-group-mobile-a",
      checks: [
        {
          name: "merge group checks",
          status: "completed",
          conclusion: "failure",
          html_url: "https://example.test/checks/merge-group-mobile",
        },
      ],
    });
    await expect
      .poll(async () => {
        const options = await apiClient.getTaskCIAutomationOptions(taskId);
        const state = options.pr_states?.find((item) => item.pr_number === PR_NUMBER);
        return {
          round: state?.auto_fix_round_count,
          event: state?.last_queue_fix_event_id,
          cause: state?.last_queue_removal_cause,
        };
      })
      .toEqual({ round: 1, event: "removal-mobile-a", cause: "checks_failed" });
    await expect(drawer.getByText("Merge queue recovery")).toBeVisible();
    await expect(drawer.getByText("PR #144 was removed: checks failed")).toBeVisible();
    await expect(drawer.getByTestId("ci-merge-queue-recovery-status")).toContainText(
      "Repair requested. Waiting for a new commit before requeue",
    );

    const scrollBody = drawer.getByTestId("pr-popover-scroll-body");
    const [drawerBox, scrollMetrics, documentMetrics] = await Promise.all([
      drawer.boundingBox(),
      scrollBody.evaluate((element) => ({
        clientHeight: element.clientHeight,
        scrollHeight: element.scrollHeight,
      })),
      testPage.evaluate(() => ({
        clientWidth: document.documentElement.clientWidth,
        scrollWidth: document.documentElement.scrollWidth,
      })),
    ]);
    expect(drawerBox).not.toBeNull();
    expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(documentMetrics.clientWidth);
    expect(scrollMetrics.scrollHeight).toBeGreaterThan(scrollMetrics.clientHeight);
    expect(documentMetrics.scrollWidth).toBeLessThanOrEqual(documentMetrics.clientWidth);

    await apiClient.mockGitHubTransitionMergeQueue({
      task_id: taskId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      head_sha: queuedHead,
      merge_queue_state: "",
      merge_queue_entry_id: "",
      merge_queue_entry_head_sha: "",
      merge_queue_last_removal_id: "removal-mobile-a",
      merge_queue_last_removal_reason: "checks failed on merge group",
      merge_queue_last_removal_before_sha: "merge-group-mobile-a",
      checks: [
        {
          name: "merge group checks",
          status: "completed",
          conclusion: "success",
          html_url: "https://example.test/checks/merge-group-mobile",
        },
      ],
    });
    await expect.poll(() => apiClient.mockGitHubGetMergeAttempts()).toHaveLength(0);

    await apiClient.mockGitHubTransitionMergeQueue({
      task_id: taskId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      head_sha: replacementHead,
      merge_queue_state: "",
      merge_queue_entry_id: "",
      merge_queue_entry_head_sha: "",
      merge_queue_last_removal_id: "removal-mobile-a",
      merge_queue_last_removal_reason: "checks failed on merge group",
      merge_queue_last_removal_before_sha: "merge-group-mobile-a",
      checks: [
        {
          name: "merge group checks",
          status: "completed",
          conclusion: "success",
          html_url: "https://example.test/checks/merge-group-mobile",
        },
      ],
    });
    await expect.poll(() => apiClient.mockGitHubGetMergeAttempts()).toHaveLength(1);
    await expect
      .poll(async () => apiClient.getTaskCIAutomationOptions(taskId))
      .toMatchObject({
        pr_states: expect.arrayContaining([
          expect.objectContaining({ last_queue_attempt_head_sha: replacementHead }),
        ]),
      });

    await apiClient.mockGitHubTransitionMergeQueue({
      task_id: taskId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      head_sha: replacementHead,
      merge_queue_state: "queued",
      merge_queue_position: 1,
      merge_queue_entry_id: "entry-mobile-b",
      merge_queue_entry_head_sha: replacementHead,
      checks: [
        {
          name: "merge group checks",
          status: "completed",
          conclusion: "success",
          html_url: "https://example.test/checks/merge-group-mobile",
        },
      ],
    });
    await openAutomationPanel(drawer);
    await expect(drawer.getByText("Merge queue automation")).toBeVisible();
    await expect(drawer.getByTestId("ci-merge-queue-recovery-status")).toContainText(
      "Active merge queue attempt",
    );
    await expect.poll(() => apiClient.mockGitHubGetMergeAttempts()).toHaveLength(1);
  });
});
