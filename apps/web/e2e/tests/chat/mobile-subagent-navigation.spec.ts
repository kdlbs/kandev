import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import {
  AGENT_TEAM_TITLES,
  agentDetailSurface,
  agentListRow,
  agentRow,
  closeAgentDetail,
  expectPermissionBelowAgentRow,
  startAgentTeamSession,
} from "./subagent-background-work-helpers";

test.describe("Mobile subagent navigation journey", () => {
  test("permission, chip drawer, all agents, nested Back focus, Views Agents and Show in chat", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(240_000);
    const signalFile = path.join(
      backend.tmpDir,
      `agent-team-mobile-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    try {
      const { sessionId, session } = await startAgentTeamSession(
        testPage,
        apiClient,
        seedData,
        "Agents panel phone journey",
        signalFile,
      );
      const chat = session.activeChat();
      const chip = testPage.getByTestId("background-work-chip");

      await test.step("initial phone rows, waiting state, permission and combined chip", async () => {
        const completedRow = agentRow(chat, AGENT_TEAM_TITLES.completed);
        const failedRow = agentRow(chat, AGENT_TEAM_TITLES.failed);
        const runningRow = agentRow(chat, AGENT_TEAM_TITLES.running);
        await expect(completedRow).toHaveCount(1, { timeout: 30_000 });
        await expect(failedRow).toHaveCount(1);
        await expect(runningRow).toHaveCount(1);
        await expect(completedRow).toHaveAttribute("data-state", "completed");
        await expect(failedRow).toHaveAttribute("data-state", "failed");
        await expect(runningRow).toHaveAttribute("data-state", "waiting");
        await expect(failedRow.getByTestId("subagent-row-step")).toHaveText(
          "Failed: The browser did not start",
        );
        await expect(runningRow.getByTestId("subagent-row-step")).toHaveText("Waiting for you");
        await expect(chip).toBeVisible({ timeout: 30_000 });
        await expect(chip).toHaveAccessibleName("2 agents · 1 background");
        const permission = await expectPermissionBelowAgentRow(
          chat,
          runningRow,
          AGENT_TEAM_TITLES.permission,
        );
        await expect(permission.getByTestId("permission-approve")).toBeVisible();

        await runningRow.tap();
        const detail = agentDetailSurface(testPage, true);
        await expect(detail).toBeVisible();
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.running,
        );
        await expect(detail.getByTestId("agent-detail-meta")).toContainText("Waiting for you");
        const detailPermission = detail
          .getByTestId("permission-request-message")
          .filter({ hasText: AGENT_TEAM_TITLES.permission });
        await expect(detailPermission).toBeVisible();
        await expect(detailPermission.getByTestId("permission-approve")).toBeVisible();
        await closeAgentDetail(testPage, session, true);
      });

      await test.step("answer the pending child permission and return to running", async () => {
        const runningRow = agentRow(session.activeChat(), AGENT_TEAM_TITLES.running);
        const permission = session
          .activeChat()
          .getByTestId("permission-request-message")
          .filter({ hasText: AGENT_TEAM_TITLES.permission });
        await expect(permission).toBeVisible();
        await permission.getByTestId("permission-approve").tap();
        await expect
          .poll(async () => {
            const { messages } = await apiClient.listSessionMessages(sessionId);
            return messages.find(
              (message) =>
                message.type === "permission_request" &&
                message.content.includes(AGENT_TEAM_TITLES.permission),
            )?.metadata?.status;
          })
          .toBe("approved");
        await expect(permission).toHaveCount(0, { timeout: 30_000 });
        await expect(runningRow).toHaveAttribute("data-state", "running", { timeout: 30_000 });
        await expect(runningRow.getByTestId("subagent-row-step")).not.toHaveText("Waiting for you");
        await expect(chip).toHaveAccessibleName("2 agents · 1 background");
      });

      await test.step("chip drawer shows nested agents and View all", async () => {
        await chip.tap();
        const summaryDrawer = testPage.getByTestId("background-work-summary-drawer");
        await expect(summaryDrawer).toBeVisible();
        const summary = summaryDrawer.getByTestId("background-work-summary-list");
        const agentsSection = summary.getByTestId("background-work-agents-section");
        await expect(agentsSection).toBeVisible();
        await expect(summary.getByTestId("background-work-background-section")).toContainText(
          AGENT_TEAM_TITLES.jobCommand,
        );
        await expect(agentListRow(agentsSection, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
        const nestedRow = agentListRow(agentsSection, AGENT_TEAM_TITLES.nested);
        await expect(nestedRow).toBeVisible();
        await expect(nestedRow).toHaveCSS("padding-left", "16px");
        await summary.getByTestId("background-work-view-all-agents-button").tap();
        const allAgentsDrawer = testPage.getByTestId("background-work-agents-drawer");
        await expect(allAgentsDrawer).toBeVisible();
        const list = allAgentsDrawer.getByTestId("background-work-all-agents-list");
        await expect(list.locator('[data-testid^="agent-list-item-"]')).toHaveCount(4);
        await expect(agentListRow(list, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
        const drawerNested = agentListRow(list, AGENT_TEAM_TITLES.nested);
        await expect(drawerNested).toBeVisible();
        await expect(drawerNested).toHaveCSS("padding-left", "16px");
        await expect(drawerNested.getByRole("button")).toHaveClass(/min-h-11/);
      });

      await test.step("nested agent opens, Back closes and focus returns to the chip", async () => {
        const drawer = testPage.getByTestId("background-work-agents-drawer");
        await agentListRow(drawer, AGENT_TEAM_TITLES.nested).getByRole("button").tap();
        const detail = agentDetailSurface(testPage, true);
        await expect(detail).toBeVisible();
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(AGENT_TEAM_TITLES.nested);
        await expect(detail.getByTestId("agent-detail-meta")).toContainText("Running");
        await detail.getByRole("button", { name: "Back", exact: true }).tap();
        await expect(testPage.getByTestId("subagent-drawer")).toHaveCount(0);
        await expect(chip).toBeFocused();
      });

      await test.step("Agents in the Views menu shows the list, failed reason and Show in chat", async () => {
        await testPage.getByTestId("mobile-task-views-trigger").tap();
        await expect(testPage.getByTestId("mobile-task-views-sheet")).toBeVisible();
        await testPage.getByTestId("mobile-agents-open").tap();
        const agentsPanel = testPage.getByTestId("agents-mobile-panel");
        await expect(agentsPanel).toBeVisible();
        const list = agentsPanel.getByTestId("agents-panel-list");
        await expect(list).toBeVisible();
        await expect(list.locator('[data-testid^="agent-list-item-"]')).toHaveCount(4);
        await expect(agentListRow(list, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
        const nestedRow = agentListRow(list, AGENT_TEAM_TITLES.nested);
        await expect(nestedRow).toHaveCSS("padding-left", "16px");
        await expect(nestedRow.getByRole("button")).toHaveClass(/min-h-11/);

        await agentListRow(list, AGENT_TEAM_TITLES.failed).getByRole("button").tap();
        const failedDetail = agentDetailSurface(testPage, true);
        await expect(failedDetail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.failed,
        );
        await expect(failedDetail.getByTestId("agent-detail-meta")).toContainText("Failed");
        await expect(failedDetail.getByTestId("agent-detail-body")).toContainText(
          "The browser did not start",
        );
        await closeAgentDetail(testPage, session, true);

        await agentListRow(list, AGENT_TEAM_TITLES.running).getByRole("button").tap();
        const detail = agentDetailSurface(testPage, true);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.running,
        );
        await detail.getByRole("button", { name: "Show in chat", exact: true }).tap();
        await expect(session.activeChat()).toBeVisible();
        await expect(agentRow(session.activeChat(), AGENT_TEAM_TITLES.running)).toBeInViewport();
      });

      await test.step("finish, reload and check the phone list is not duplicated", async () => {
        fs.writeFileSync(signalFile, "finish");
        await session.expectChatResponseVisible("The review is complete.", 0, { timeout: 30_000 });
        await session.waitForChatIdle({ timeout: 30_000 });
        await expect
          .poll(async () => {
            const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
            return workloads.find((workload) => workload.kind === "shell")?.state;
          })
          .toMatch(/^(completed|ended)$/);

        await testPage.reload();
        await session.waitForLoad();
        await session.waitForChatIdle({ timeout: 30_000 });
        const reloadedChat = session.activeChat();
        await expect(reloadedChat.locator('[data-testid="subagent-row"]')).toHaveCount(3, {
          timeout: 30_000,
        });
        await expect(agentRow(reloadedChat, AGENT_TEAM_TITLES.failed)).toHaveAttribute(
          "data-state",
          "failed",
        );
        const reloadedFailedStep = agentRow(reloadedChat, AGENT_TEAM_TITLES.failed).getByTestId(
          "subagent-row-step",
        );
        await expect(reloadedFailedStep).toHaveText("Failed: The browser did not start");
        await expect(agentRow(reloadedChat, AGENT_TEAM_TITLES.running)).toHaveAttribute(
          "data-state",
          "completed",
        );
        // A failed agent alone does not keep the chip.
        await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
        await prCapture.screenshot("failed-agent-phone", {
          caption: "Phone: a failed agent stays in the chat without a chip",
        });
        await testPage.getByTestId("mobile-task-views-trigger").tap();
        await testPage.getByTestId("mobile-agents-open").tap();
        const list = testPage.getByTestId("agents-mobile-panel").getByTestId("agents-panel-list");
        await expect(list.locator('[data-testid^="agent-list-item-"]')).toHaveCount(4);
        for (const title of [
          AGENT_TEAM_TITLES.completed,
          AGENT_TEAM_TITLES.failed,
          AGENT_TEAM_TITLES.running,
          AGENT_TEAM_TITLES.nested,
        ]) {
          await expect(agentListRow(list, title)).toHaveCount(1);
        }
        await expect(agentListRow(list, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
      });
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });
});
