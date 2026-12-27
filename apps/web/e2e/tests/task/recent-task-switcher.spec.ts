import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { openTaskWithStaleRecentStatus } from "./recent-task-status-fixture";
import { tabTo } from "../../helpers/keyboard-focus";
import { installRuntimeUpdateFixture } from "../settings/agent-runtime-update-helpers";

function taskSwitcherModifier() {
  return process.platform === "darwin" ? "Meta" : "Control";
}

test.describe("Recent task switcher", () => {
  test("default shortcut stays open while held and switches on modifier release", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const first = await apiClient.createTask(seedData.workspaceId, "Recent Switcher Alpha", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const second = await apiClient.createTask(seedData.workspaceId, "Recent Switcher Beta", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    await testPage.goto(`/t/${first.id}`);
    await expect(testPage.getByText("Recent Switcher Alpha").first()).toBeVisible({
      timeout: 15_000,
    });

    await testPage.goto(`/t/${second.id}`);
    await expect(testPage.getByText("Recent Switcher Beta").first()).toBeVisible({
      timeout: 15_000,
    });

    const modifier = taskSwitcherModifier();
    await testPage.keyboard.down(modifier);
    await testPage.keyboard.press("Space");

    const switcher = testPage.getByTestId("recent-task-switcher");
    await expect(switcher).toBeVisible({ timeout: 5_000 });
    await expect(switcher.getByText("Recent Switcher Beta")).toBeVisible();
    await expect(switcher.getByText("Recent Switcher Alpha")).toBeVisible();
    await expect(switcher.getByTestId("recent-task-switcher-badge-status").first()).toBeVisible();
    await expect(
      switcher
        .getByTestId("recent-task-switcher-badge-repository")
        .filter({ hasText: "E2E Repo" })
        .first(),
    ).toBeVisible();
    await expect(
      switcher
        .getByTestId("recent-task-switcher-badge-workflow")
        .filter({ hasText: "E2E Workflow" })
        .first(),
    ).toBeVisible();

    const previousRow = switcher.getByTestId(`recent-task-switcher-item-${first.id}`);
    const currentRow = switcher.getByTestId(`recent-task-switcher-item-${second.id}`);
    await expect(previousRow).toHaveAttribute("data-selected", "true");

    await testPage.keyboard.press("Space");
    await expect(currentRow).toHaveAttribute("data-selected", "true");

    await testPage.keyboard.press("Space");
    await expect(previousRow).toHaveAttribute("data-selected", "true");

    await testPage.keyboard.up(modifier);
    await expect(switcher).not.toBeVisible({ timeout: 5_000 });
    await expect(testPage).toHaveURL(new RegExp(`/t/${first.id}`), { timeout: 10_000 });
  });

  test("reverse shortcut cycles backward through recent tasks", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const first = await apiClient.createTask(seedData.workspaceId, "Reverse Switcher One", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const second = await apiClient.createTask(seedData.workspaceId, "Reverse Switcher Two", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const third = await apiClient.createTask(seedData.workspaceId, "Reverse Switcher Three", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    // Visit oldest -> newest so the recent list is [third(current), second, first].
    const titleByTask = new Map([
      [first.id, "Reverse Switcher One"],
      [second.id, "Reverse Switcher Two"],
      [third.id, "Reverse Switcher Three"],
    ]);
    for (const task of [first, second, third]) {
      await testPage.goto(`/t/${task.id}`);
      await expect(
        testPage.getByText(titleByTask.get(task.id)!, { exact: true }).first(),
      ).toBeVisible({ timeout: 15_000 });
    }

    const modifier = taskSwitcherModifier();
    await testPage.keyboard.down(modifier);
    await testPage.keyboard.down("Shift");
    await testPage.keyboard.press("Space");

    const switcher = testPage.getByTestId("recent-task-switcher");
    await expect(switcher).toBeVisible({ timeout: 5_000 });

    // Reverse opens on the oldest non-current task (first).
    const firstRow = switcher.getByTestId(`recent-task-switcher-item-${first.id}`);
    const secondRow = switcher.getByTestId(`recent-task-switcher-item-${second.id}`);
    await expect(firstRow).toHaveAttribute("data-selected", "true");

    // Another reverse step moves selection backward to the newer "second" task.
    await testPage.keyboard.press("Space");
    await expect(secondRow).toHaveAttribute("data-selected", "true");

    // Releasing Shift alone must not commit — only the hold modifier does.
    await testPage.keyboard.up("Shift");
    await expect(switcher).toBeVisible();
    await expect(secondRow).toHaveAttribute("data-selected", "true");

    await testPage.keyboard.up(modifier);
    await expect(switcher).not.toBeVisible({ timeout: 5_000 });
    await expect(testPage).toHaveURL(new RegExp(`/t/${second.id}`), { timeout: 10_000 });
  });

  test("escape cancels the held switcher without routing on release", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const first = await apiClient.createTask(seedData.workspaceId, "Recent Switcher Cancel One", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const second = await apiClient.createTask(seedData.workspaceId, "Recent Switcher Cancel Two", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    await testPage.goto(`/t/${first.id}`);
    await expect(testPage.getByText("Recent Switcher Cancel One").first()).toBeVisible({
      timeout: 15_000,
    });
    await testPage.goto(`/t/${second.id}`);
    await expect(testPage.getByText("Recent Switcher Cancel Two").first()).toBeVisible({
      timeout: 15_000,
    });

    const modifier = taskSwitcherModifier();
    await testPage.keyboard.down(modifier);
    await testPage.keyboard.press("Space");

    const switcher = testPage.getByTestId("recent-task-switcher");
    await expect(switcher).toBeVisible({ timeout: 5_000 });

    await testPage.keyboard.press("Escape");
    await expect(switcher).not.toBeVisible({ timeout: 5_000 });

    await testPage.keyboard.up(modifier);
    await expect(testPage).toHaveURL(new RegExp(`/t/${second.id}`));
  });

  // @covers AC-UI-TOAST-INTERACTION-001.2, AC-UI-TOAST-INTERACTION-001.4
  test("keeps page toast controls outside the recent task switcher", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);
    const first = await apiClient.createTask(seedData.workspaceId, "Toast Switcher Alpha", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    const second = await apiClient.createTask(seedData.workspaceId, "Toast Switcher Beta", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    await testPage.goto(`/t/${first.id}`);
    await expect(testPage.getByText("Toast Switcher Alpha").first()).toBeVisible({
      timeout: 15_000,
    });
    await testPage.goto(`/t/${second.id}`);
    await expect(testPage.getByText("Toast Switcher Beta").first()).toBeVisible({
      timeout: 15_000,
    });

    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${modifier}+k`);
    const commandPanel = testPage.getByRole("dialog").last();
    await commandPanel.getByRole("combobox").fill("recent tasks");
    await commandPanel
      .getByRole("option")
      .filter({ hasText: "Open Recent Task Switcher" })
      .press("Enter");

    const switcher = testPage.getByTestId("recent-task-switcher");
    await expect(switcher).toBeVisible();
    await testPage.clock.install();
    await testPage.clock.pauseAt(await testPage.evaluate(() => Date.now() + 250));
    await runtime.emit("system.update_available", {
      occurrence_id: "release-recent-switcher-v99.0.2",
      version: "v99.0.2",
      title: "Kandev update available",
      body: "Kandev v99.0.2 is available.",
    });
    const toast = testPage.getByTestId("toast-message").filter({ hasText: "v99.0.2" });
    await expect(toast).toHaveCount(1);

    await expect(switcher.getByTestId("toast-message")).toHaveCount(0);
    const dismiss = toast.locator("button");
    await dismiss.evaluate((button) => button.focus());
    await expect(dismiss).not.toBeFocused();

    await testPage.clock.resume();
    await testPage.keyboard.press("Escape");
    await expect(switcher).toBeHidden();
    await tabTo(dismiss, "Shift+Tab");
    await testPage.keyboard.press("Enter");
    await expect(toast).toHaveCount(0);
    await expect(testPage).toHaveURL(new RegExp(`/t/${second.id}`));
  });
});

// @covers AC-TASKS-RECENT-STATUS-001.1 AC-TASKS-RECENT-STATUS-001.2 AC-TASKS-RECENT-STATUS-001.3
test("replaces stored Running with current status and follows live updates", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  watchWs(testPage);
  const runtime = await installRuntimeUpdateFixture(testPage);
  const { previousId, currentId } = await openTaskWithStaleRecentStatus(
    testPage,
    apiClient,
    seedData,
  );

  const modifier = taskSwitcherModifier();
  await testPage.keyboard.down(modifier);
  await testPage.keyboard.press("Space");

  const row = testPage.getByTestId(`recent-task-switcher-item-${previousId}`);
  const status = row.getByTestId("recent-task-switcher-badge-status");
  await expect(status).toHaveText("Done");
  await expect(row).toHaveAttribute("data-selected", "true");

  const compactUpdate = {
    task_id: previousId,
    workspace_id: seedData.workspaceId,
  };
  await runtime.emit("task.status_summary.updated", {
    ...compactUpdate,
    status_summary: {
      revision: 100,
      updated_at: new Date().toISOString(),
      has_running_session: true,
    },
  });
  await expect(status).toHaveText("Running");

  await runtime.emit("task.status_summary.updated", {
    ...compactUpdate,
    status_summary: {
      revision: 101,
      updated_at: new Date().toISOString(),
      has_running_session: false,
      primary_session: { id: "previous-session", state: "WAITING_FOR_INPUT" },
    },
  });
  await expect(status).toHaveText("Turn Finished");
  await expect(row).toHaveAttribute("data-selected", "true");
  await expect(testPage).toHaveURL(new RegExp(`/t/${currentId}$`));

  await testPage.keyboard.up(modifier);
  await expect(testPage).toHaveURL(new RegExp(`/t/${previousId}$`));
});
