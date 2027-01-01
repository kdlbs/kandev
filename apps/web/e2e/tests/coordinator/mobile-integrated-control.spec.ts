import { expect, test } from "../../fixtures/test-base";
import {
  assertTarget,
  controlNavigationCases,
  controlPhoneGeometryCase,
  controlCircuitCases,
  workspaceRecentActivityCase,
} from "./integrated-control-helpers";
import {
  kanbanOverviewOfficeScopeCase,
  kanbanOverviewAttentionAndRunningCase,
  kanbanOverviewQuietAndFailureCase,
} from "./kanban-overview-helpers";

test.describe("Integrated control phone", () => {
  controlNavigationCases(true);
  kanbanOverviewOfficeScopeCase(true);
  kanbanOverviewAttentionAndRunningCase(true);
  kanbanOverviewQuietAndFailureCase(true);
  test("contains long workspace names in the overview at phone width", async ({
    apiClient,
    testPage,
    prCapture,
  }) => {
    const name = "ReleaseReadinessWestEuropeInfrastructureMigrationStatus202612";
    const board = await apiClient.createWorkspace(name);
    const taskIds: string[] = [];
    try {
      const blocked = await apiClient.seedTask(board.id, "Blocked rollout", { state: "BLOCKED" });
      taskIds.push(blocked.task_id);
      const running = await apiClient.seedTask(board.id, "Running rollout");
      taskIds.push(running.task_id);
      await apiClient.seedAutomationTaskSession(running.task_id, "RUNNING", false);
      await testPage.setViewportSize({ width: 320, height: 700 });
      await testPage.goto("/control/workspace-overview");
      const overview = testPage.getByTestId("workspace-overview");
      const attention = overview.getByTestId(`workspace-overview-task-${blocked.task_id}`);
      await expect(attention.getByText(name, { exact: true })).toBeVisible();
      await expect(attention.getByText("Blocked", { exact: true })).toBeVisible();
      const taskLink = attention.getByRole("link", { name: "Blocked rollout" });
      await expect(taskLink).toHaveAttribute("href", `/t/${blocked.task_id}`);
      await assertTarget(taskLink, true);
      expect(await overview.evaluate((element) => element.scrollWidth)).toBe(320);

      const toggle = overview.getByTestId("workspace-overview-running-toggle");
      await toggle.tap();
      const details = overview.getByTestId("workspace-overview-running-details");
      await expect(details.getByText(name, { exact: true })).toBeVisible();
      await assertTarget(details.getByRole("link", { name: "Running rollout" }), true);
      expect(await overview.evaluate((element) => element.scrollWidth)).toBe(320);
      await prCapture.screenshot("phone-kanban-overview-long-board-name");
    } finally {
      for (const id of taskIds) {
        await apiClient.deleteTask(id);
      }
      await apiClient.deleteWorkspace(board.id, name);
    }
  });
  workspaceRecentActivityCase(true);
  controlCircuitCases();
  controlPhoneGeometryCase();
});
