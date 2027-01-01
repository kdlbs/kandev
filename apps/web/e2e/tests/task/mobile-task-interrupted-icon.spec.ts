import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { expect, test } from "../../fixtures/test-base";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { SessionPage } from "../../pages/session-page";
import {
  countTaskMessages,
  seedTaskInterruptedWarning,
  seedTaskTurnError,
} from "../../helpers/interrupted-prompt-recovery";
import { injectLatency } from "../../helpers/causal-waits";

test.describe("Mobile kanban - interrupted-task icon", () => {
  test("shows the warning triangle for an interrupted task", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    const interrupted = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile interrupted fixture",
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    seedTaskInterruptedWarning(backend.tmpDir, interrupted.id, "2026-08-02T10:00:00Z");
    seedTaskTurnError(backend.tmpDir, interrupted.id);
    await apiClient.updateTaskState(interrupted.id, "REVIEW");

    const plain = await apiClient.createTask(seedData.workspaceId, "Mobile plain fixture", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.updateTaskState(plain.id, "REVIEW");

    const sibling = await apiClient.createTask(seedData.workspaceId, "Mobile sibling fixture", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    seedTaskInterruptedWarning(backend.tmpDir, sibling.id, "2026-08-02T10:00:00Z");
    await apiClient.updateTaskState(sibling.id, "REVIEW");

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();

    const interruptedCard = mobile.taskCard(interrupted.id);
    await expect(interruptedCard).toBeVisible();
    const interruptedIcon = interruptedCard.getByTestId("task-state-interrupted");
    await expect(interruptedIcon).toBeVisible();
    await expect(interruptedIcon).toHaveClass(/tabler-icon-alert-triangle/);
    await expect(interruptedIcon).toHaveClass(/text-yellow-500/);

    const plainCard = mobile.taskCard(plain.id);
    await expect(plainCard).toBeVisible();
    await expect(plainCard.getByTestId("task-state-interrupted")).toHaveCount(0);

    const anchor = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile task action anchor",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await testPage.goto(`/t/${anchor.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await testPage.setViewportSize({ width: 568, height: 320 });
    const openActionsInTaskSheet = async (taskSheet: ReturnType<typeof testPage.getByRole>) => {
      const interruptedRow = taskSheet
        .getByTestId("sidebar-task-item")
        .filter({ hasText: interrupted.title });
      await interruptedRow.getByRole("button", { name: "Task actions" }).tap();
      return {
        taskSheet,
        interruptedRow,
        actionSheet: testPage.getByTestId("sidebar-task-action-sheet"),
      };
    };
    const openTaskActions = async () => {
      await openPhoneTaskSwitcher(testPage);
      return openActionsInTaskSheet(testPage.getByRole("dialog", { name: "Tasks", exact: true }));
    };
    const { taskSheet, interruptedRow, actionSheet } = await openTaskActions();
    const dismissWarning = actionSheet.getByRole("button", {
      name: "Dismiss warning",
      exact: true,
    });
    await expect(dismissWarning).toBeVisible();
    await dismissWarning.scrollIntoViewIfNeeded();
    await expect(dismissWarning).toBeInViewport();
    const dismissTurnError = actionSheet.getByRole("button", {
      name: "Dismiss turn error",
      exact: true,
    });
    await dismissTurnError.scrollIntoViewIfNeeded();
    await expect(dismissTurnError).toBeInViewport();
    await dismissWarning.scrollIntoViewIfNeeded();
    await expect(dismissWarning).toBeInViewport();
    await expect(
      taskSheet
        .getByTestId("sidebar-task-item")
        .filter({ hasText: sibling.title })
        .getByTestId("task-state-interrupted"),
    ).toBeVisible();
    await prCapture.screenshot("interrupted-warning-menu-phone", {
      caption: "Phone task action sheet with restart warning and turn error actions",
    });

    let failNextDismiss = true;
    await testPage.route(
      `**/api/v1/tasks/${interrupted.id}/interruption/dismiss`,
      async (route) => {
        if (failNextDismiss) {
          failNextDismiss = false;
          await injectLatency(
            3500,
            "keep dismissal pending while the phone task action sheet is reopened",
          );
          await route.fulfill({ status: 503, json: { error: "temporarily unavailable" } });
          return;
        }
        await route.continue();
      },
    );
    const messageCount = countTaskMessages(backend.tmpDir, interrupted.id);
    const pendingRequest = testPage.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        request.url().endsWith(`/api/v1/tasks/${interrupted.id}/interruption/dismiss`),
    );
    await dismissWarning.tap();
    await pendingRequest;
    const pendingState = await openActionsInTaskSheet(taskSheet);
    const pendingDismiss = pendingState.actionSheet.getByRole("button", {
      name: "Dismiss warning",
      exact: true,
    });
    await expect(pendingDismiss).toBeDisabled();
    await pendingDismiss.scrollIntoViewIfNeeded();
    await expect(pendingDismiss).toBeInViewport();
    await prCapture.screenshot("interrupted-warning-pending-phone", {
      caption: "Phone dismissal remains disabled when the task action sheet is reopened in flight",
    });
    const dismissalError = testPage.getByText("Could not dismiss warning", { exact: true });
    await expect(dismissalError).toBeVisible();
    await expect(pendingDismiss).toBeEnabled();
    await testPage.keyboard.press("Escape");
    await expect(pendingState.actionSheet).toHaveCount(0);
    await expect(dismissalError).toBeInViewport();
    expect(await testPage.getByTestId("toast-container").getAttribute("inert")).toBeNull();
    await expect(interruptedRow.getByTestId("task-state-interrupted")).toBeVisible();
    await prCapture.screenshot("interrupted-warning-failure-phone", {
      caption: "Phone task warning remains visible after a failed dismissal request",
    });

    const retryState = await openActionsInTaskSheet(taskSheet);
    await retryState.actionSheet
      .getByRole("button", { name: "Dismiss warning", exact: true })
      .tap();
    await expect(retryState.interruptedRow.getByTestId("task-state-interrupted")).toHaveCount(0);
    await expect(
      retryState.taskSheet
        .getByTestId("sidebar-task-item")
        .filter({ hasText: sibling.title })
        .getByTestId("task-state-interrupted"),
    ).toBeVisible();
    expect(countTaskMessages(backend.tmpDir, interrupted.id)).toBe(messageCount);
    expect(testPage.url()).toContain(`/t/${anchor.id}`);

    const dismissedState = await openActionsInTaskSheet(retryState.taskSheet);
    await expect(
      dismissedState.actionSheet.getByRole("button", { name: "Dismiss warning", exact: true }),
    ).toHaveCount(0);
    const remainingTurnError = dismissedState.actionSheet.getByRole("button", {
      name: "Dismiss turn error",
      exact: true,
    });
    await expect(remainingTurnError).toBeVisible();
    await remainingTurnError.scrollIntoViewIfNeeded();
    await expect(remainingTurnError).toBeInViewport();
    await prCapture.screenshot("interrupted-warning-dismissed-phone", {
      caption: "Dismissed phone task warning leaves the turn error action available",
    });

    await testPage.setViewportSize({ width: 568, height: 640 });
    await testPage.reload();
    const reloadedSession = new SessionPage(testPage);
    await reloadedSession.waitForLoad();
    const reloadedState = await openTaskActions();
    await expect(reloadedState.interruptedRow.getByTestId("task-state-interrupted")).toHaveCount(0);
    await expect(
      reloadedState.taskSheet
        .getByTestId("sidebar-task-item")
        .filter({ hasText: sibling.title })
        .getByTestId("task-state-interrupted"),
    ).toBeVisible();
    const reloadedSiblingRow = reloadedState.taskSheet
      .getByTestId("sidebar-task-item")
      .filter({ hasText: sibling.title });
    await testPage.keyboard.press("Escape");
    await expect(reloadedState.actionSheet).toHaveCount(0);
    await reloadedState.interruptedRow.scrollIntoViewIfNeeded();
    await expect(reloadedState.interruptedRow).toBeInViewport();
    await expect(reloadedSiblingRow).toBeInViewport();
    await prCapture.screenshot("interrupted-warning-reloaded-phone", {
      caption: "Reloaded phone task rows show the dismissed warning and unaffected sibling",
    });

    seedTaskInterruptedWarning(backend.tmpDir, interrupted.id, "2026-08-02T11:00:00Z");
    await testPage.reload();
    await new SessionPage(testPage).waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    const freshRows = testPage.getByRole("dialog", { name: "Tasks", exact: true });
    const freshRowsState = await openActionsInTaskSheet(freshRows);
    const freshInterruptedRow = freshRowsState.interruptedRow;
    const freshSiblingRow = freshRows
      .getByTestId("sidebar-task-item")
      .filter({ hasText: sibling.title });
    await expect(freshInterruptedRow.getByTestId("task-state-interrupted")).toBeVisible();
    await expect(freshSiblingRow.getByTestId("task-state-interrupted")).toBeVisible();
    await freshInterruptedRow.scrollIntoViewIfNeeded();
    await expect(freshInterruptedRow).toBeInViewport();
    await expect(freshSiblingRow).toBeInViewport();
    await testPage.keyboard.press("Escape");
    await expect(freshRowsState.actionSheet).toHaveCount(0);
    await expect(freshRows).toBeVisible();
    await expect(freshInterruptedRow).toBeInViewport();
    await expect(freshSiblingRow).toBeInViewport();
    await prCapture.screenshot("interrupted-warning-new-reloaded-rows-phone", {
      caption: "Reloaded phone task rows show the fresh warning and unaffected sibling",
    });

    const freshState = await openActionsInTaskSheet(freshRows);
    await expect(freshState.interruptedRow.getByTestId("task-state-interrupted")).toBeVisible();
    const freshDismiss = freshState.actionSheet.getByRole("button", {
      name: "Dismiss warning",
      exact: true,
    });
    await expect(freshDismiss).toBeVisible();
    await freshDismiss.scrollIntoViewIfNeeded();
    await expect(freshDismiss).toBeInViewport();
    await prCapture.screenshot("interrupted-warning-new-phone", {
      caption: "A later interruption shows its scrolled into view phone dismissal action",
    });
  });
});
