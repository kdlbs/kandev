import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";

test.describe("Tool completion on turn end", () => {
  test("tool groups have no spinner after turn completes with uncompleted tool calls", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Use tool_use WITHOUT tool_result — leaves tools in "pending" status.
    // The safety net should mark them as complete when the turn ends.
    const script = [
      'e2e:tool_use("Terminal", {"command": "echo test1"})',
      'e2e:tool_use("Terminal", {"command": "echo test2"})',
      'e2e:message("done")',
    ].join("\n");

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Tool Completion Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    await Promise.all([
      ws.waitForEvent("session.turn.completed", {
        where: (payload) => payload.session_id === task.session_id,
      }),
      session.sendMessageViaButton(script),
    ]);
    const toolRow = session.chat
      .locator("[data-completed-turn-row]")
      .filter({ has: testPage.getByTestId("activity-toggle") })
      .last();
    await expect(toolRow).toBeAttached();
    const toolRowId = await toolRow.getAttribute("id");
    if (!toolRowId) throw new Error("Completed tool row has no disclosure id");
    await session.chat.locator(`[aria-controls~="${toolRowId}"]`).click();
    const groupToggle = toolRow.getByTestId("activity-toggle");
    await expect(groupToggle).toBeVisible();
    await expect(groupToggle).toHaveAccessibleDescription(/^2 tool calls\b/);
    const spinners = toolRow.locator('[role="status"][aria-label="Loading"]');
    await expect(spinners).toHaveCount(0);
    await groupToggle.click();
    const terminalTools = toolRow.getByText("Terminal", { exact: true });
    await expect(terminalTools).toHaveCount(2);
    await expect(terminalTools.nth(0)).toBeVisible();
    await expect(terminalTools.nth(1)).toBeVisible();
    await expect(spinners).toHaveCount(0);
  });
});
