import { test, expect } from "../../fixtures/office-fixture";
import { AppSidebarPage } from "../../pages/app-sidebar-page";

/**
 * E2E coverage for office-agent-error-handling (the v1 design):
 *   - One terminal failure surfaces in the inbox as agent_run_failed
 *     and on the dashboard agent card subtitle.
 *   - Three consecutive failures (default threshold = 3) auto-pause
 *     the agent and consolidate the inbox into a single
 *     agent_paused_after_failures row.
 *   - Mark fixed on the consolidated row clears the pause and the
 *     inbox empties (no entries left for that agent).
 *   - The sidebar reflects the paused state on the agent row.
 *
 * The test harness exposes `_test/agent-failures` to seed failures
 * deterministically — no real agent is launched.
 */

test.describe("Office agent error handling", () => {
  test("a terminal failure appears in the inbox and opens from the sidebar", async ({
    testPage,
    apiClient,
    officeSeed,
    prCapture,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "single-failure", {
      workflow_id: officeSeed.workflowId,
    });
    await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
      assignee_agent_profile_id: officeSeed.agentId,
    });

    const { run_id: runId } = await apiClient.seedAgentFailure({
      taskId: task.id,
      agentProfileId: officeSeed.agentId,
      errorMessage: "model not supported",
    });

    await testPage.goto(`/office/inbox`);

    // Per-task entry shows up below threshold.
    await expect(testPage.getByTestId("inbox-item-agent_run_failed").first()).toBeVisible({
      timeout: 10_000,
    });
    // Mark fixed button is present.
    await expect(testPage.getByTestId("inbox-mark-fixed-agent_run_failed").first()).toBeVisible();

    await new AppSidebarPage(testPage).expandSection("Agents");
    const runPath = `/office/agents/${officeSeed.agentId}/runs/${runId}`;
    const runDetail = testPage.waitForResponse(`**/api/v1${runPath}`);
    await testPage.getByRole("link", { name: "CEO 1 error", exact: true }).click();
    await runDetail;
    await expect(testPage).toHaveURL(new URL(runPath, testPage.url()).href);
    await expect(testPage.getByTestId("run-error-message")).toHaveText("model not supported");

    await testPage.reload();
    await expect(testPage).toHaveURL(new URL(runPath, testPage.url()).href);
    await expect(testPage.getByTestId("run-error-message")).toHaveText("model not supported");
    await prCapture.screenshot("office-sidebar-failed-run");
  });

  test("the sidebar lets you choose between two failed runs", async ({
    testPage,
    apiClient,
    officeSeed,
    officeApi,
    prCapture,
  }) => {
    const agent = (await officeApi.createAgent(officeSeed.workspaceId, {
      name: "Run Picker",
      role: "worker",
    })) as { id: string };
    const messages = ["model not supported", "executor unavailable"];
    const runPaths = [];
    for (const errorMessage of messages) {
      const task = await apiClient.createTask(officeSeed.workspaceId, errorMessage, {
        workflow_id: officeSeed.workflowId,
      });
      await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
        assignee_agent_profile_id: agent.id,
      });
      const { run_id: runId } = await apiClient.seedAgentFailure({
        taskId: task.id,
        agentProfileId: agent.id,
        errorMessage,
      });
      runPaths.push(`/office/agents/${agent.id}/runs/${runId}`);
    }

    await testPage.goto("/office/inbox");
    await new AppSidebarPage(testPage).expandSection("Agents");
    await testPage.getByRole("button", { name: "Run Picker 2 errors", exact: true }).click();
    const menu = testPage.getByRole("menu");
    const olderRun = menu.getByRole("menuitem", { name: /model not supported/ });
    const newerRun = menu.getByRole("menuitem", { name: /executor unavailable/ });
    await expect(menu.getByRole("menuitem")).toHaveCount(2);
    await expect(olderRun).toHaveAttribute("href", runPaths[0]);
    await expect(newerRun).toHaveAttribute("href", runPaths[1]);
    await prCapture.screenshot("office-sidebar-failed-run-picker");

    const runDetail = testPage.waitForResponse(`**/api/v1${runPaths[0]}`);
    await olderRun.click();
    await runDetail;
    await expect(testPage).toHaveURL(new URL(runPaths[0], testPage.url()).href);
    await expect(testPage.getByTestId("run-error-message")).toHaveText(messages[0]);
    await expect(
      testPage.getByRole("button", { name: "Run Picker 2 errors", exact: true }),
    ).toBeVisible();
  });

  test("3 consecutive failures auto-pause and consolidate the inbox", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    // Three different tasks, three failures across them. Threshold
    // defaults to 3 → the third failure pauses the agent.
    for (let i = 0; i < 3; i++) {
      const task = await apiClient.createTask(officeSeed.workspaceId, `multi-failure-${i}`, {
        workflow_id: officeSeed.workflowId,
      });
      await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
        assignee_agent_profile_id: officeSeed.agentId,
      });
      await apiClient.seedAgentFailure({
        taskId: task.id,
        agentProfileId: officeSeed.agentId,
        errorMessage: `boom-${i}`,
      });
    }

    await testPage.goto(`/office/inbox`);

    // The consolidated paused-agent entry appears.
    await expect(
      testPage.getByTestId("inbox-item-agent_paused_after_failures").first(),
    ).toBeVisible({ timeout: 10_000 });
    // The per-task entries are hidden once the agent is paused
    // (consolidation rule).
    await expect(testPage.getByTestId("inbox-item-agent_run_failed")).toHaveCount(0);
    // Sidebar reflects the paused state on the agent row. The Agents section is
    // a collapsible AppSidebar section (collapsed by default) — expand it first.
    await new AppSidebarPage(testPage).expandSection("Agents");
    await expect(testPage.getByTestId("sidebar-agent-paused-badge").first()).toBeVisible();
  });

  test("mark fixed on the paused-agent entry clears the inbox", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    // Pre-seed the same way as the previous test: three failures
    // across three different tasks → agent auto-paused.
    for (let i = 0; i < 3; i++) {
      const task = await apiClient.createTask(officeSeed.workspaceId, `mark-fixed-${i}`, {
        workflow_id: officeSeed.workflowId,
      });
      await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
        assignee_agent_profile_id: officeSeed.agentId,
      });
      await apiClient.seedAgentFailure({
        taskId: task.id,
        agentProfileId: officeSeed.agentId,
        errorMessage: "stuck",
      });
    }

    await testPage.goto(`/office/inbox`);

    const pausedRow = testPage.getByTestId("inbox-item-agent_paused_after_failures").first();
    await expect(pausedRow).toBeVisible({ timeout: 10_000 });

    // Click Mark fixed.
    await testPage.getByTestId("inbox-mark-fixed-agent_paused_after_failures").first().click();

    // After dismissal + WS refetch, the paused entry is gone.
    await expect(testPage.getByTestId("inbox-item-agent_paused_after_failures")).toHaveCount(0, {
      timeout: 10_000,
    });
    // Sidebar paused badge clears too.
    await expect(testPage.getByTestId("sidebar-agent-paused-badge")).toHaveCount(0);
  });
});
