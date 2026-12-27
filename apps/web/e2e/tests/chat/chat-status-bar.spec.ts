import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import { typeWhileBusy, waitForComposerQueueMode } from "../../helpers/type-while-busy";

test.describe("Chat status bar", () => {
  test("shows todo indicator alone when no PR is associated", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    // e2e:plan emits an ACP Plan update with todo entries
    await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Todo Only Task",
      seedData.agentProfileId,
      {
        description: [
          'e2e:plan([{"content":"Review code","status":"in_progress"},{"content":"Run tests","status":"pending"}])',
          'e2e:message("todo only response")',
        ].join("\n"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCardByTitle("Todo Only Task");
    await expect(card).toBeVisible({ timeout: 30_000 });
    await card.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("todo only response").last()).toBeVisible({
      timeout: 30_000,
    });

    // Todo indicator should be visible, PR banner should not
    const statusBar = session.chatStatusBar();
    await expect(statusBar).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("todo-indicator")).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("pr-merged-banner")).not.toBeVisible();
  });

  test("shows PR merged banner alone when no todos exist", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "PR Banner Only Task",
      seedData.agentProfileId,
      {
        description: 'e2e:message("pr banner only response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 101,
      pr_url: "https://github.com/test-org/test-repo/pull/101",
      pr_title: "Test PR",
      head_branch: "feature/test",
      base_branch: "main",
      author_login: "test-user",
      state: "merged",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCardByTitle("PR Banner Only Task");
    await expect(card).toBeVisible({ timeout: 30_000 });
    await card.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("pr banner only response").last()).toBeVisible({
      timeout: 30_000,
    });

    // PR merged banner should be visible, todo indicator should not
    const statusBar = session.chatStatusBar();
    await expect(statusBar).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("pr-merged-banner")).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("pr-merged-banner")).toContainText("PR #101 merged");
    await expect(statusBar.getByTestId("todo-indicator")).not.toBeVisible();
  });

  test("shows both todo indicator and PR banner on the same row", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Both Indicators Task",
      seedData.agentProfileId,
      {
        description: [
          'e2e:plan([{"content":"Review code","status":"completed"},{"content":"Run tests","status":"in_progress"}])',
          'e2e:message("both indicators response")',
        ].join("\n"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 202,
      pr_url: "https://github.com/test-org/test-repo/pull/202",
      pr_title: "Both Test PR",
      head_branch: "feature/both",
      base_branch: "main",
      author_login: "test-user",
      state: "merged",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCardByTitle("Both Indicators Task");
    await expect(card).toBeVisible({ timeout: 30_000 });
    await card.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("both indicators response").last()).toBeVisible({
      timeout: 30_000,
    });

    // Both should be visible inside the same status bar container (same row)
    const statusBar = session.chatStatusBar();
    await expect(statusBar).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("todo-indicator")).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("pr-merged-banner")).toBeVisible({ timeout: 10_000 });
    await expect(statusBar.getByTestId("pr-merged-banner")).toContainText("PR #202 merged");
  });

  test("dismissed PR merged banner stays hidden across reload and task switch", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const taskA = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Dismiss Banner Task A",
      seedData.agentProfileId,
      {
        description: 'e2e:message("dismiss banner alpha response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Dismiss Banner Task B",
      seedData.agentProfileId,
      {
        description: 'e2e:message("dismiss banner beta response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskA.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 404,
      pr_url: "https://github.com/test-org/test-repo/pull/404",
      pr_title: "Dismiss Test PR",
      head_branch: "feature/dismiss",
      base_branch: "main",
      author_login: "test-user",
      state: "merged",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const cardA = kanban.taskCardByTitle("Dismiss Banner Task A");
    await expect(cardA).toBeVisible({ timeout: 30_000 });
    await cardA.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("dismiss banner alpha response").last()).toBeVisible({
      timeout: 30_000,
    });

    // Banner appears, then user dismisses it.
    await expect(session.prMergedBanner()).toBeVisible({ timeout: 10_000 });
    await session.prMergedDismissButton().click();
    await expect(session.prMergedBanner()).not.toBeVisible();

    // Persists across reload.
    await testPage.reload();
    await session.waitForLoad();
    await expect(session.chat.getByText("dismiss banner alpha response").last()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.prMergedBanner()).not.toBeVisible();

    // Switch to task B and back. Task B has no merged PR so it never shows
    // the banner — the real proof of cross-task-switch persistence is that
    // the banner is still hidden on the return trip to task A.
    await session.taskInSidebar("Dismiss Banner Task B").first().click();
    await expect(session.chat.getByText("dismiss banner beta response").last()).toBeVisible({
      timeout: 30_000,
    });

    await session.taskInSidebar("Dismiss Banner Task A").first().click();
    await expect(session.chat.getByText("dismiss banner alpha response").last()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.prMergedBanner()).not.toBeVisible();
  });

  test("shows PR closed banner and hides the CI chip when the PR is closed", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "PR Closed Banner Task",
      seedData.agentProfileId,
      {
        description: 'e2e:message("pr closed banner response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 505,
      pr_url: "https://github.com/test-org/test-repo/pull/505",
      pr_title: "Closed Test PR",
      head_branch: "feature/closed",
      base_branch: "main",
      author_login: "test-user",
      state: "closed",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCardByTitle("PR Closed Banner Task");
    await expect(card).toBeVisible({ timeout: 30_000 });
    await card.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("pr closed banner response").last()).toBeVisible({
      timeout: 30_000,
    });

    const statusBar = session.chatStatusBar();
    await expect(statusBar).toBeVisible({ timeout: 10_000 });
    await expect(session.prClosedBanner()).toBeVisible({ timeout: 10_000 });
    await expect(session.prClosedBanner()).toContainText("PR #505 closed without merging");
    // The CI chip is redundant once the PR is terminal — the banner conveys it.
    await expect(session.prStatusChip()).not.toBeVisible();
    await expect(session.prMergedBanner()).not.toBeVisible();
  });

  test("dismissed PR closed banner stays hidden across reload and task switch", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const taskA = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Dismiss Closed Banner Task A",
      seedData.agentProfileId,
      {
        description: 'e2e:message("dismiss closed alpha response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Dismiss Closed Banner Task B",
      seedData.agentProfileId,
      {
        description: 'e2e:message("dismiss closed beta response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskA.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 606,
      pr_url: "https://github.com/test-org/test-repo/pull/606",
      pr_title: "Dismiss Closed Test PR",
      head_branch: "feature/dismiss-closed",
      base_branch: "main",
      author_login: "test-user",
      state: "closed",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const cardA = kanban.taskCardByTitle("Dismiss Closed Banner Task A");
    await expect(cardA).toBeVisible({ timeout: 30_000 });
    await cardA.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("dismiss closed alpha response").last()).toBeVisible({
      timeout: 30_000,
    });

    // Banner appears, then user dismisses it.
    await expect(session.prClosedBanner()).toBeVisible({ timeout: 10_000 });
    await session.prClosedDismissButton().click();
    await expect(session.prClosedBanner()).not.toBeVisible();

    // Persists across reload.
    await testPage.reload();
    await session.waitForLoad();
    await expect(session.chat.getByText("dismiss closed alpha response").last()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.prClosedBanner()).not.toBeVisible();

    // Switch to task B (no closed PR, so never shows the banner) and back. The
    // proof of cross-task-switch persistence is the banner still hidden on the
    // return trip to task A.
    await session.taskInSidebar("Dismiss Closed Banner Task B").first().click();
    await expect(session.chat.getByText("dismiss closed beta response").last()).toBeVisible({
      timeout: 30_000,
    });

    await session.taskInSidebar("Dismiss Closed Banner Task A").first().click();
    await expect(session.chat.getByText("dismiss closed alpha response").last()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.prClosedBanner()).not.toBeVisible();
  });

  test("archive via PR banner switches to next task", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(90_000);

    const taskA = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Archive Banner Task A",
      seedData.agentProfileId,
      {
        description: 'e2e:message("archive banner alpha response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Archive Banner Task B",
      seedData.agentProfileId,
      {
        description: 'e2e:message("archive banner beta response")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: taskA.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 303,
      pr_url: "https://github.com/test-org/test-repo/pull/303",
      pr_title: "Archive Test PR",
      head_branch: "feature/archive",
      base_branch: "main",
      author_login: "test-user",
      state: "merged",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const cardA = kanban.taskCardByTitle("Archive Banner Task A");
    await expect(cardA).toBeVisible({ timeout: 30_000 });
    await cardA.click();
    await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect(session.chat.getByText("archive banner alpha response").last()).toBeVisible({
      timeout: 30_000,
    });

    await expect(session.prMergedBanner()).toBeVisible({ timeout: 10_000 });

    const urlBeforeArchive = testPage.url();

    // A simple task stays on the banner's local confirmation surface. Cancelling
    // it must not archive anything.
    await session.prMergedArchiveButton().click();
    await expect(session.prMergedArchiveConfirmButton()).toBeVisible({ timeout: 10_000 });
    await expect(session.prMergedArchiveConfirmButton()).toBeEnabled({ timeout: 10_000 });
    const localConfirmation = testPage.getByTestId("task-archive-confirm-popover");
    await expect(localConfirmation).toBeVisible();
    await expect(testPage.getByRole("alertdialog")).not.toBeVisible();
    await localConfirmation.getByRole("button", { name: "Cancel" }).click();
    await expect(session.prMergedArchiveConfirmButton()).not.toBeVisible();
    await expect(session.prMergedBanner()).toBeVisible();
    expect(testPage.url()).toBe(urlBeforeArchive);

    // Click archive in the PR merged banner, then confirm locally.
    await session.prMergedArchiveButton().click();
    await expect(session.prMergedArchiveConfirmButton()).toBeVisible({ timeout: 10_000 });
    await expect(session.prMergedArchiveConfirmButton()).toBeEnabled({ timeout: 10_000 });
    await session.prMergedArchiveConfirmButton().click();

    // Should switch to task B
    await expect(session.taskInSidebar("Archive Banner Task A")).not.toBeVisible({
      timeout: 15_000,
    });
    await expect(session.taskInSidebar("Archive Banner Task B")).toBeVisible({ timeout: 10_000 });

    await expect(session.chat.getByText("archive banner beta response").last()).toBeVisible({
      timeout: 15_000,
    });

    await expect(testPage).toHaveURL(/\/t\//, { timeout: 10_000 });
    expect(testPage.url()).not.toBe(urlBeforeArchive);
  });

  // @covers AC-UI-MOBILE-TASK-ACTION-BAR-002.1, .2, .4, .5
  test("shows status items as one quiet line with an inline PR notice", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const create = (title: string) =>
      apiClient.createTaskWithAgent(seedData.workspaceId, title, seedData.agentProfileId, {
        description:
          'e2e:plan([{"content":"Review code","status":"in_progress"}])\ne2e:message("quiet row ready")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      });
    const task = await create("Quiet Status Task");
    const dependent = await apiClient.createTask(seedData.workspaceId, "Waits on quiet task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.addTaskDependency(dependent.id, task.id);
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "test-org",
      repo: "test-repo",
      pr_number: 606,
      pr_url: "https://github.com/test-org/test-repo/pull/606",
      pr_title: "Quiet row",
      head_branch: "feature/quiet",
      base_branch: "main",
      author_login: "test-user",
      state: "merged",
    });

    await testPage.setViewportSize({ width: 1600, height: 900 });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.chat.getByText("quiet row ready").last()).toBeVisible({
      timeout: 30_000,
    });
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.sendMessage("/slow 30s");
    await waitForComposerQueueMode(testPage, 30_000);
    await typeWhileBusy(testPage, testPage.locator(".tiptap.ProseMirror").first(), "queued note");
    await testPage.getByTestId("submit-message-button").click();

    const bar = session.chatStatusBar();
    const items = [
      bar.getByTestId("todo-indicator"),
      bar.getByTestId("task-dependency-chip"),
      bar.getByTestId("queue-chip"),
    ];
    const notice = session.prMergedBanner();
    await expect(items[2]).toHaveText("1 queued");
    await expect(notice).toContainText("PR #606 merged");
    const noticeBox = (await notice.boundingBox())!;
    const barBox = (await bar.boundingBox())!;
    for (const item of items) {
      await expect(item).toHaveCSS("height", "24px");
      await expect(item).toHaveCSS("border-top-width", "0px");
      await expect(item).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
      const box = (await item.boundingBox())!;
      expect(box.y + box.height / 2).toBeCloseTo(noticeBox.y + noticeBox.height / 2, 0);
      expect(box.x + box.width).toBeLessThanOrEqual(noticeBox.x);
    }
    expect(noticeBox.height).toBeCloseTo(24, 0);
    expect(noticeBox.width).toBeLessThan(barBox.width / 2);
    expect(await notice.evaluate((element) => getComputedStyle(element, "::before").width)).toBe(
      "1px",
    );
    await testInfo.attach("quiet-status-row", {
      body: await testPage.screenshot({ path: testInfo.outputPath("quiet-status-row.png") }),
      contentType: "image/png",
    });

    await session.chat.getByText("quiet row ready").last().click();
    for (let step = 0; step < 40; step++) {
      await testPage.keyboard.press("Tab");
      if (await items[1].evaluate((element) => element === document.activeElement)) break;
    }
    await expect(items[1]).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(testPage.getByTestId("task-dependency-chip-popover")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await session.prMergedDismissButton().click();
    await expect(notice).toBeHidden();
  });
});
