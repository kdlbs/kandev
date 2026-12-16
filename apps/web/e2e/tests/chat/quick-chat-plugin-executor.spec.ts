import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { installFixtureExecutorProvider } from "../../helpers/plugin-executor-profile";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { openQuickChatSetup, selectAgentIfNeeded } from "./quick-chat-helpers";

test.describe("Quick Chat on a plugin executor", () => {
  test("adds a missing plugin profile, keeps the draft, and starts the chat", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const { workspaces } = await apiClient.listWorkspaces();
    const originalDefaultExecutor =
      workspaces.find((workspace) => workspace.id === seedData.workspaceId)?.default_executor_id ??
      "";
    try {
      const executor = await installFixtureExecutorProvider(testPage, apiClient);
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: executor.id,
      });
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_agent_profile_id: seedData.agentProfileId,
      });

      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage);
      const draft = "Summarize this plugin-backed chat.";
      const attachmentName = "plugin-chat-notes.txt";
      const attachmentPath = path.join(testInfo.outputDir, attachmentName);
      fs.mkdirSync(testInfo.outputDir, { recursive: true });
      fs.writeFileSync(attachmentPath, "Keep this attachment with the rejected draft.");
      await dialog.getByTestId("task-description-input").fill(draft);
      await dialog.locator('input[type="file"]').first().setInputFiles(attachmentPath);
      await expect(dialog.getByText(attachmentName, { exact: true })).toBeVisible();
      await dialog.getByTestId("quick-chat-send").click();

      const setupError = dialog.getByTestId("quick-chat-setup-error");
      await expect(setupError).toContainText(
        "Add a profile for this executor in Settings > Executors.",
      );
      await expect(dialog.getByTestId("task-description-input")).toHaveValue(draft);
      await expect(dialog.getByText(attachmentName, { exact: true })).toBeVisible();

      const profile = await apiClient.createExecutorProfile(executor.id, {
        name: "Quick Chat plugin profile",
        config: { region: "eu-west-1" },
      });

      const responsePromise = testPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" &&
          new URL(response.url()).pathname.endsWith("/quick-chat") &&
          response.ok(),
      );
      await dialog.getByTestId("quick-chat-send").click();
      const started = (await (await responsePromise).json()) as {
        task_id: string;
        session_id: string;
      };

      await expect
        .poll(
          async () => {
            const { sessions } = await apiClient.listTaskSessions(started.task_id);
            return sessions.find((session) => session.id === started.session_id)
              ?.executor_profile_id;
          },
          { timeout: 30_000 },
        )
        .toBe(profile.id);
    } finally {
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: originalDefaultExecutor,
      });
      await uninstallFixturePlugin(apiClient);
    }
  });
});
