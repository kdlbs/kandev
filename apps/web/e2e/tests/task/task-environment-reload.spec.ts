import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { openDesktopEnvironmentPanel } from "./task-environment-panel-helpers";
import {
  bindReloadSecrets,
  captureReloadSurface,
  changeReloadInputs,
  cleanupReloadFixture,
  expectHeartbeatAdvances,
  HEARTBEAT_COMMAND,
  newReloadFixture,
  prepareWorkspaceWork,
  PROBE_PROMPT,
  promptAndWait,
  readWorkspace,
  reloadedProbeText,
  startReloadTask,
  terminalProbe,
  terminalPanelBuffer,
  terminalProbeText,
  typeInTerminalPanel,
} from "./task-environment-reload-helpers";

async function openNewTerminal(page: Page, session: SessionPage): Promise<void> {
  await session.addPanelButton().click();
  const menu = page
    .locator('[data-slot="dropdown-menu-content"]')
    .filter({ has: page.getByTestId("new-terminal-button") });
  await menu.getByTestId("new-terminal-button").click();
  await expect(menu).toHaveCount(0);
}

test.describe("Task environment reload", () => {
  test("reloads a running session in place from the chat warning", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(240_000);
    const fixture = newReloadFixture();
    try {
      await bindReloadSecrets(apiClient, seedData, "Reload journey", fixture);
      const task = await startReloadTask(apiClient, seedData, "Reload journey", fixture);
      const before = prepareWorkspaceWork(task.workspacePath, backend.tmpDir);

      await testPage.goto(`/t/${task.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await session.clickTab("Terminal");
      await session.typeInTerminal(HEARTBEAT_COMMAND);
      await expectHeartbeatAdvances(task.workspacePath);

      await changeReloadInputs(apiClient, seedData, fixture);
      const warning = testPage.getByTestId("env-chat-warning");
      const chatReload = warning.getByTestId("env-chat-warning-reload");
      await expect(chatReload).toBeVisible({ timeout: 30_000 });
      await expect(warning).toContainText("Reload restarts only the agent");
      await captureReloadSurface(testPage, "desktop/chat", "Chat warning offers Reload first.");

      const panel = await openDesktopEnvironmentPanel(testPage);
      await expect(panel.getByTestId("env-apply-notice-reload")).toBeVisible();
      await captureReloadSurface(testPage, "desktop/panel", "Apply notice offers Reload.");

      const stepBefore = (await apiClient.getTask(task.taskId)).workflow_step_id;
      await testPage.locator(".dv-tab").filter({ hasText: "Mock Fast" }).click();
      await chatReload.click();
      await expect(chatReload).toBeDisabled();
      await expect(chatReload).toHaveAttribute("data-state", "running");
      await captureReloadSurface(testPage, "desktop/progress", "Reload is in progress.");

      await expect(warning).toBeHidden({ timeout: 90_000 });
      await expect(
        testPage.getByText("Open terminals keep their old values").first(),
      ).toBeVisible();
      await captureReloadSurface(
        testPage,
        "desktop/success",
        "Warning cleared; toast names terminals.",
      );
      expect((await apiClient.getTask(task.taskId)).workflow_step_id).toBe(stepBefore);

      await promptAndWait(
        apiClient,
        task.taskId,
        task.sessionId,
        PROBE_PROMPT,
        reloadedProbeText(),
      );
      await promptAndWait(
        apiClient,
        task.taskId,
        task.sessionId,
        "/e2e:history-echo",
        "history-echo restored=yes marks=before-reload",
      );

      await session.clickTab("Terminal");
      await session.typeInTerminal(terminalProbe("old"));
      await session.expectTerminalHasText(terminalProbeText("old", "before"));
      await openNewTerminal(testPage, session);
      const newTerminal = testPage.locator('[data-testid="terminal-panel"]:visible').last();
      await typeInTerminalPanel(testPage, newTerminal, terminalProbe("new"));
      await expect
        .poll(() => terminalPanelBuffer(newTerminal), { timeout: 15_000 })
        .toContain(terminalProbeText("new", "after"));

      expect(readWorkspace(task.workspacePath, backend.tmpDir)).toEqual(before);
      await expectHeartbeatAdvances(task.workspacePath);
      const { sessions } = await apiClient.listTaskSessions(task.taskId);
      expect(sessions.map((candidate) => candidate.id)).toEqual([task.sessionId]);
    } finally {
      await cleanupReloadFixture(apiClient, seedData, fixture);
    }
  });
});
