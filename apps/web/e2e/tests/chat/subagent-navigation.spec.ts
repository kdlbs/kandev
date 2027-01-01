import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  AGENT_TEAM_TITLES,
  agentDetailSurface,
  agentListRow,
  agentRow,
  closeAgentDetail,
  expectPermissionBelowAgentRow,
  startAgentTeamSession,
} from "./subagent-background-work-helpers";

const AGENTS_TAB_TEXT = /^Agents$/;
const AGENTS_TAB_LABEL = "Agents";

function agentsTab(page: import("@playwright/test").Page) {
  return page
    .locator(".dv-tab:visible")
    .filter({ has: page.locator(".dv-default-tab", { hasText: AGENTS_TAB_TEXT }) });
}

async function persistDockviewLayout(page: import("@playwright/test").Page): Promise<void> {
  await page.evaluate(() => {
    const persist = (window as Window & { __persistDockviewLayout__?: () => void })
      .__persistDockviewLayout__;
    persist?.();
  });
}

test.describe("Subagent navigation journey", () => {
  test("desktop: row, chip and Agents panel open details; permission, Show in chat, closure, finish and reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(240_000);
    const signalFile = path.join(
      backend.tmpDir,
      `agent-team-desktop-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    try {
      const { sessionId, session } = await startAgentTeamSession(
        testPage,
        apiClient,
        seedData,
        "Agents panel desktop journey",
        signalFile,
      );
      const chat = session.activeChat();
      const completedRow = agentRow(chat, AGENT_TEAM_TITLES.completed);
      const failedRow = agentRow(chat, AGENT_TEAM_TITLES.failed);
      const runningRow = agentRow(chat, AGENT_TEAM_TITLES.running);

      await test.step("initial rows, waiting state, permission and combined chip", async () => {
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
        await expect(completedRow.getByLabel("Completed")).toHaveCount(1);
        await expect(failedRow.getByLabel("Failed")).toHaveCount(1);
        const permission = await expectPermissionBelowAgentRow(
          chat,
          runningRow,
          AGENT_TEAM_TITLES.permission,
        );
        await expect(permission.getByTestId("permission-approve")).toBeVisible();
        const chip = testPage.getByTestId("background-work-chip");
        await expect(chip).toBeVisible({ timeout: 30_000 });
        await expect(chip).toHaveAccessibleName("2 agents · 1 background");
      });

      await test.step("open an agent from the chat row", async () => {
        await completedRow.click();
        const detail = agentDetailSurface(testPage, false);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.completed,
        );
        const meta = detail.getByTestId("agent-detail-meta");
        await expect(meta).toContainText("Completed");
        await expect(meta).toContainText("Explore");
        await expect(detail.getByTestId("agent-detail-body")).toContainText(
          "Two of the three paths are correct.",
        );
        await closeAgentDetail(testPage, session, false);
      });

      await test.step("open from the chip and inspect the two summary sections", async () => {
        const chip = testPage.getByTestId("background-work-chip");
        await chip.click();
        const summary = testPage.getByTestId("background-work-summary-list");
        await expect(summary).toBeVisible();
        const backgroundSection = summary.getByTestId("background-work-background-section");
        await expect(backgroundSection).toContainText(AGENT_TEAM_TITLES.jobCommand);
        const agentsSection = summary.getByTestId("background-work-agents-section");
        await expect(agentsSection).toBeVisible();
        for (const title of [
          AGENT_TEAM_TITLES.completed,
          AGENT_TEAM_TITLES.failed,
          AGENT_TEAM_TITLES.running,
          AGENT_TEAM_TITLES.nested,
        ]) {
          await expect(agentListRow(agentsSection, title)).toHaveCount(1);
        }
        await expect(agentListRow(agentsSection, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
        await expect(agentListRow(agentsSection, AGENT_TEAM_TITLES.running)).toContainText(
          "Waiting for you",
        );
        const nestedRow = agentListRow(agentsSection, AGENT_TEAM_TITLES.nested);
        await expect(nestedRow).toHaveCSS("padding-left", "16px");
        await agentListRow(agentsSection, AGENT_TEAM_TITLES.failed).getByRole("button").click();
        const detail = agentDetailSurface(testPage, false);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(AGENT_TEAM_TITLES.failed);
        await expect(detail.getByTestId("agent-detail-meta")).toContainText("Failed");
        await expect(detail.getByTestId("agent-detail-body")).toContainText(
          "The browser did not start",
        );
        await closeAgentDetail(testPage, session, false);
      });

      await test.step("open the Agents panel, list nested agents and open one", async () => {
        await expect(agentsTab(testPage)).toHaveCount(1, { timeout: 30_000 });
        await session.clickTab(AGENTS_TAB_LABEL);
        const panel = testPage.getByTestId("agents-panel");
        await expect(panel).toBeVisible();
        const panelList = panel.getByTestId("agents-panel-list");
        await expect(panelList).toBeVisible();
        await expect(panelList.locator('[data-testid^="agent-list-item-"]')).toHaveCount(4);
        await expect(agentListRow(panelList, AGENT_TEAM_TITLES.failed)).toContainText(
          "Failed: The browser did not start",
        );
        await expect(agentListRow(panelList, AGENT_TEAM_TITLES.running)).toContainText(
          "Waiting for you",
        );
        const nestedRow = agentListRow(panelList, AGENT_TEAM_TITLES.nested);
        await expect(nestedRow).toHaveCount(1);
        await expect(nestedRow).toHaveCSS("padding-left", "16px");
        await nestedRow.getByRole("button").click();
        const detail = agentDetailSurface(testPage, false);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(AGENT_TEAM_TITLES.nested);
        await expect(detail.getByTestId("agent-detail-meta")).toContainText("Running");
        await closeAgentDetail(testPage, session, false);
      });

      await test.step("approve the pending child permission inside the running agent tab", async () => {
        const activeChat = session.activeChat();
        const row = agentRow(activeChat, AGENT_TEAM_TITLES.running);
        await expect(row).toHaveAttribute("data-state", "waiting");
        await expectPermissionBelowAgentRow(activeChat, row, AGENT_TEAM_TITLES.permission);
        await row.click();
        const detail = agentDetailSurface(testPage, false);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.running,
        );
        const meta = detail.getByTestId("agent-detail-meta");
        await expect(meta).toContainText("Waiting for you");
        const permission = detail
          .getByTestId("permission-request-message")
          .filter({ hasText: AGENT_TEAM_TITLES.permission });
        await expect(permission).toBeVisible();
        await expect(permission.getByTestId("permission-approve")).toBeVisible();
        await permission.getByTestId("permission-approve").click();
        await expect(
          detail
            .getByTestId("permission-request-message")
            .filter({ hasText: AGENT_TEAM_TITLES.permission }),
        ).toHaveCount(0, { timeout: 30_000 });
        await expect(meta).toContainText("Running", { timeout: 30_000 });
        await expect(meta).not.toContainText("Waiting for you");
        await closeAgentDetail(testPage, session, false);
      });

      await test.step("approved permission stays cleared in chat and returns the row to running", async () => {
        const activeChat = session.activeChat();
        const row = agentRow(activeChat, AGENT_TEAM_TITLES.running);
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
        await expect(
          activeChat
            .getByTestId("permission-request-message")
            .filter({ hasText: AGENT_TEAM_TITLES.permission }),
        ).toHaveCount(0, { timeout: 30_000 });
        await expect(row).toHaveAttribute("data-state", "running", { timeout: 30_000 });
        await expect(row.getByTestId("subagent-row-step")).not.toHaveText("Waiting for you");
        await expect(testPage.getByTestId("background-work-chip")).toHaveAccessibleName(
          "2 agents · 1 background",
        );
      });

      await test.step("Show in chat returns to the launch row", async () => {
        const row = agentRow(session.activeChat(), AGENT_TEAM_TITLES.running);
        await row.click();
        const detail = agentDetailSurface(testPage, false);
        await expect(detail.getByTestId("agent-detail-title")).toHaveText(
          AGENT_TEAM_TITLES.running,
        );
        await detail.getByRole("button", { name: "Show in chat", exact: true }).click();
        await expect(session.activeChat()).toBeVisible();
        await expect(agentRow(session.activeChat(), AGENT_TEAM_TITLES.running)).toBeInViewport();
      });

      await test.step("closing the Agents panel keeps it closed after reload", async () => {
        const tab = agentsTab(testPage);
        await expect(tab).toHaveCount(1);
        await tab.hover();
        await tab.locator(".dv-default-tab-action").click();
        await expect(agentsTab(testPage)).toHaveCount(0);
        await expect(testPage.getByTestId("agents-panel")).toHaveCount(0);
        await persistDockviewLayout(testPage);
        await testPage.reload();
        await session.waitForLoad();
        const reloadedChat = session.activeChat();
        await expect(agentRow(reloadedChat, AGENT_TEAM_TITLES.completed)).toHaveCount(1, {
          timeout: 30_000,
        });
        await expect(testPage.getByTestId("background-work-chip")).toHaveAccessibleName(
          "2 agents · 1 background",
        );
        await dwell(
          testPage,
          500,
          "negative-assertion",
          "the closed Agents tab must not auto-reopen after reload while agents still run",
        );
        await expect(agentsTab(testPage)).toHaveCount(0);
        await expect(testPage.getByTestId("agents-panel")).toHaveCount(0);
      });

      await test.step("finish, reload and prove there are no duplicate agents", async () => {
        fs.writeFileSync(signalFile, "finish");
        await session.expectChatResponseVisible("The review is complete.", 0, { timeout: 30_000 });
        await session.waitForChatIdle({ timeout: 30_000 });
        await expect
          .poll(async () => {
            const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
            return workloads.find((workload) => workload.kind === "shell")?.state;
          })
          .toMatch(/^(completed|ended)$/);
        // A failed agent alone does not keep the chip.
        await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);

        await testPage.reload();
        await session.waitForLoad();
        await session.waitForChatIdle({ timeout: 30_000 });
        await expect(agentsTab(testPage)).toHaveCount(0);
        await expect(testPage.getByTestId("agents-panel")).toHaveCount(0);
        const reloadedChat = session.activeChat();
        const rows = reloadedChat.locator('[data-testid="subagent-row"]');
        await expect(rows).toHaveCount(3, { timeout: 30_000 });
        const reloadedCompleted = agentRow(reloadedChat, AGENT_TEAM_TITLES.completed);
        const reloadedFailed = agentRow(reloadedChat, AGENT_TEAM_TITLES.failed);
        const reloadedRunning = agentRow(reloadedChat, AGENT_TEAM_TITLES.running);
        await expect(reloadedCompleted).toHaveAttribute("data-state", "completed");
        await expect(reloadedFailed).toHaveAttribute("data-state", "failed");
        await expect(reloadedRunning).toHaveAttribute("data-state", "completed");
        await expect(reloadedCompleted.getByTestId("subagent-row-step")).toHaveText(
          "Two of the three paths are correct.",
        );
        await expect(reloadedFailed.getByTestId("subagent-row-step")).toHaveText(
          "Failed: The browser did not start",
        );
        await expect(reloadedRunning.getByTestId("subagent-row-step")).toHaveText(
          "The documentation now covers session refresh.",
        );
        await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
        await session.addPanelButton().click();
        await testPage.getByTestId("add-panel-agents").click();
        const list = testPage.getByTestId("agents-panel").getByTestId("agents-panel-list");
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
        await expect(agentListRow(list, AGENT_TEAM_TITLES.nested)).toHaveCSS(
          "padding-left",
          "16px",
        );
        await prCapture.screenshot("failed-agent-desktop", {
          caption: "Desktop: a failed agent stays in the chat and Agents list without a chip",
        });

        const response = await apiClient.rawRequest(
          "GET",
          `/api/v1/task-sessions/${sessionId}/subagents`,
        );
        expect(response.ok).toBe(true);
        const { subagents } = (await response.json()) as {
          subagents: Array<{ tool_call_id: string; title: string }>;
        };
        expect(subagents).toHaveLength(4);
        expect(new Set(subagents.map((agent) => agent.tool_call_id)).size).toBe(4);
        expect(subagents.map((agent) => agent.title).sort()).toEqual(
          [
            AGENT_TEAM_TITLES.completed,
            AGENT_TEAM_TITLES.failed,
            AGENT_TEAM_TITLES.running,
            AGENT_TEAM_TITLES.nested,
          ].sort(),
        );
      });
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });
});
