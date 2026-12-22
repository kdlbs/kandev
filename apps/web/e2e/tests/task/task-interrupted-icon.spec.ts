import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import {
  countTaskMessages,
  seedTaskInterruptedWarning,
  seedTaskTurnError,
} from "../../helpers/interrupted-prompt-recovery";
import { injectLatency } from "../../helpers/causal-waits";

// Interrupted-task indicator: when Kandev dies while a task's session is
// mid-turn, startup reconciliation marks the task and the task list shows a
// warning triangle until the task is resumed. Seed the private marker in the
// test database because public task metadata cannot create interruption state.

test.describe("Task list — interrupted-task icon", () => {
  test("shows the warning triangle only for marked tasks", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90_000);

    // Anchor task with an agent so we can open a session page and view the
    // sidebar in its normal SSR-hydrated context.
    const anchor = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Anchor Session",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    // The post-restart shape: a marked task reconciled to REVIEW with a
    // WAITING_FOR_INPUT session.
    const interrupted = await apiClient.createTask(seedData.workspaceId, "Interrupted Fixture", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    seedTaskInterruptedWarning(backend.tmpDir, interrupted.id, "2026-08-02T10:00:00Z");
    seedTaskTurnError(backend.tmpDir, interrupted.id);
    await apiClient.updateTaskState(interrupted.id, "REVIEW");

    const plain = await apiClient.createTask(seedData.workspaceId, "Plain Fixture", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.updateTaskState(plain.id, "REVIEW");

    // A terminal marked task must keep its done affordance, never the red icon.
    const terminal = await apiClient.createTask(seedData.workspaceId, "Terminal Fixture", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    seedTaskInterruptedWarning(backend.tmpDir, terminal.id, "2026-08-02T10:00:00Z");
    await apiClient.updateTaskState(terminal.id, "COMPLETED");

    const sibling = await apiClient.createTask(
      seedData.workspaceId,
      "Sibling Interrupted Fixture",
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    seedTaskInterruptedWarning(backend.tmpDir, sibling.id, "2026-08-02T10:00:00Z");
    await apiClient.updateTaskState(sibling.id, "REVIEW");

    const kanban = new KanbanPage(testPage);
    const workflowSnapshot = testPage.waitForResponse(
      (response) =>
        response.request().method() === "GET" &&
        response.url().includes(`/api/v1/workflows/${seedData.workflowId}/snapshot`) &&
        response.ok(),
    );
    await kanban.goto();
    await workflowSnapshot;
    const interruptedCard = kanban.taskCard(interrupted.id);
    await expect(interruptedCard).toBeVisible();
    const cardIcon = interruptedCard.getByTestId("task-state-interrupted");
    await expect(cardIcon).toBeVisible();
    await expect(cardIcon).toHaveClass(/tabler-icon-alert-triangle/);
    await expect(cardIcon).toHaveClass(/text-yellow-500/);

    const anchorCard = kanban.taskCardByTitle("Anchor Session");
    await expect(anchorCard).toBeVisible();
    await anchorCard.click();
    await expect(testPage).toHaveURL(/\/t\//);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sidebarTaskExact = (title: string) =>
      session.sidebar.getByTestId("sidebar-task-item").filter({
        has: testPage.getByText(title, { exact: true }),
      });

    const interruptedRow = sidebarTaskExact("Interrupted Fixture");
    await expect(interruptedRow).toBeVisible();
    await expect(interruptedRow.getByTestId("task-state-interrupted")).toBeVisible();

    const plainRow = sidebarTaskExact("Plain Fixture");
    await expect(plainRow).toBeVisible();
    await expect(plainRow.getByTestId("task-state-interrupted")).toHaveCount(0);

    const terminalRow = sidebarTaskExact("Terminal Fixture");
    await expect(terminalRow).toBeVisible();
    await expect(terminalRow.getByTestId("task-state-interrupted")).toHaveCount(0);

    // Reload: the marker must survive SSR hydration from the boot payload.
    await testPage.reload();
    await session.waitForLoad();
    await expect(sidebarTaskExact("Interrupted Fixture")).toBeVisible();
    await expect(
      sidebarTaskExact("Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toBeVisible();
    await expect(
      sidebarTaskExact("Plain Fixture").getByTestId("task-state-interrupted"),
    ).toHaveCount(0);

    await expect(sidebarTaskExact("Sibling Interrupted Fixture")).toBeVisible();
    await expect(
      sidebarTaskExact("Sibling Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toBeVisible();

    const messageCount = countTaskMessages(backend.tmpDir, interrupted.id);
    let failNextDismiss = true;
    await testPage.route(
      `**/api/v1/tasks/${interrupted.id}/interruption/dismiss`,
      async (route) => {
        if (failNextDismiss) {
          failNextDismiss = false;
          await injectLatency(
            3500,
            "keep dismissal pending while the desktop task action menu is reopened",
          );
          await route.fulfill({ status: 503, json: { error: "temporarily unavailable" } });
          return;
        }
        await route.continue();
      },
    );

    await interruptedRow.click({ button: "right" });
    const initialDismiss = testPage.getByRole("menuitem", { name: "Dismiss warning", exact: true });
    await expect(initialDismiss).toBeVisible();
    await expect(
      testPage.getByRole("menuitem", { name: "Dismiss turn error", exact: true }),
    ).toBeVisible();
    await prCapture.screenshot("interrupted-warning-menu-desktop", {
      caption: "Desktop task menu with restart warning and independent turn error actions",
    });
    expect(testPage.url()).toContain(`/t/${anchor.id}`);

    const pendingRequest = testPage.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        request.url().endsWith(`/api/v1/tasks/${interrupted.id}/interruption/dismiss`),
    );
    await initialDismiss.focus();
    await testPage.keyboard.press("Enter");
    await pendingRequest;
    await interruptedRow.click({ button: "right" });
    const pendingDismiss = testPage.getByRole("menuitem", {
      name: "Dismiss warning",
      exact: true,
    });
    await expect(pendingDismiss).toBeDisabled();
    await prCapture.screenshot("interrupted-warning-pending-desktop", {
      caption: "Desktop dismissal remains disabled when the task menu is reopened in flight",
    });
    await expect(
      testPage.getByText("Could not dismiss warning", { exact: true }).last(),
    ).toBeVisible();
    await expect(pendingDismiss).toBeEnabled();
    await expect(interruptedRow.getByTestId("task-state-interrupted")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await prCapture.screenshot("interrupted-warning-failure-desktop", {
      caption: "Desktop task warning remains visible after a failed dismissal request",
    });

    await interruptedRow.click({ button: "right" });
    const staleDismiss = testPage.getByRole("menuitem", { name: "Dismiss warning", exact: true });
    await expect(staleDismiss).toBeVisible();
    const staleResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        response.url().endsWith(`/api/v1/tasks/${interrupted.id}/interruption/dismiss`),
    );
    seedTaskInterruptedWarning(backend.tmpDir, interrupted.id, "2026-08-02T11:00:00Z");
    await staleDismiss.click();
    expect((await staleResponse).status()).toBe(409);
    await expect(
      testPage.getByText("task interruption stamp is stale", { exact: true }).last(),
    ).toBeVisible();
    await expect(interruptedRow.getByTestId("task-state-interrupted")).toBeVisible();
    await prCapture.screenshot("interrupted-warning-stale-desktop", {
      caption:
        "Desktop task warning remains after a stale dismissal conflicts with a new interruption",
    });

    await interruptedRow.click({ button: "right" });
    const freshDismiss = testPage.getByRole("menuitem", { name: "Dismiss warning", exact: true });
    await expect(freshDismiss).toBeVisible();
    await freshDismiss.click();
    await expect(interruptedRow.getByTestId("task-state-interrupted")).toHaveCount(0);
    await expect(
      sidebarTaskExact("Sibling Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toBeVisible();
    expect(countTaskMessages(backend.tmpDir, interrupted.id)).toBe(messageCount);
    expect(testPage.url()).toContain(`/t/${anchor.id}`);

    await interruptedRow.click({ button: "right" });
    await expect(
      testPage.getByRole("menuitem", { name: "Dismiss warning", exact: true }),
    ).toHaveCount(0);
    await expect(
      testPage.getByRole("menuitem", { name: "Dismiss turn error", exact: true }),
    ).toBeVisible();
    await prCapture.screenshot("interrupted-warning-dismissed-desktop", {
      caption: "Dismissed restart warning leaves the task turn error action available",
    });

    await testPage.reload();
    await session.waitForLoad();
    await expect(
      sidebarTaskExact("Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toHaveCount(0);
    await expect(
      sidebarTaskExact("Sibling Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toBeVisible();
    await prCapture.screenshot("interrupted-warning-reloaded-desktop", {
      caption: "Desktop task list after reloading a dismissed warning",
    });

    seedTaskInterruptedWarning(backend.tmpDir, interrupted.id, "2026-08-02T12:00:00Z");
    await testPage.reload();
    await session.waitForLoad();
    await expect(
      sidebarTaskExact("Interrupted Fixture").getByTestId("task-state-interrupted"),
    ).toBeVisible();
    await sidebarTaskExact("Interrupted Fixture").click({ button: "right" });
    await expect(
      testPage.getByRole("menuitem", { name: "Dismiss warning", exact: true }),
    ).toBeVisible();
    await prCapture.screenshot("interrupted-warning-new-desktop", {
      caption: "A later interruption shows a fresh desktop task warning",
    });
  });
});
