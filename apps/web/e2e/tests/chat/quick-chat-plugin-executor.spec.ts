import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { installFixtureExecutorProvider } from "../../helpers/plugin-executor-profile";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { openQuickChatSetup, selectAgentIfNeeded } from "./quick-chat-helpers";

test.describe("Quick Chat on a plugin executor", () => {
  test("binds an explicitly selected plugin profile to the conversation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(120_000);
    const { workspaces } = await apiClient.listWorkspaces();
    const originalWorkspace = workspaces.find((workspace) => workspace.id === seedData.workspaceId);
    const originalDefaultExecutor = originalWorkspace?.default_executor_id ?? "";
    const originalDefaultAgentProfile = originalWorkspace?.default_agent_profile_id ?? "";
    const createdProfileIds: string[] = [];
    let pluginInstallAttempted = false;
    try {
      pluginInstallAttempted = true;
      const executor = await installFixtureExecutorProvider(testPage, apiClient);
      const profile = await apiClient.createExecutorProfile(executor.id, {
        name: "Quick Chat plugin profile",
        config: { region: "eu-west-1" },
      });
      createdProfileIds.push(profile.id);
      const alternateProfile = await apiClient.createExecutorProfile(executor.id, {
        name: "Quick Chat alternate plugin profile",
        config: { region: "us-east-1" },
      });
      createdProfileIds.push(alternateProfile.id);
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: executor.id,
      });
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_agent_profile_id: seedData.agentProfileId,
      });

      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage);
      const environment = dialog.getByTestId("quick-chat-environment");
      const required = dialog.getByTestId("quick-chat-environment-profile-required");
      await expect(required).toContainText("Choose an executor profile to continue.");
      await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();
      await prCapture.screenshot("profile-required-desktop", {
        caption: "Quick Chat asks for an executor profile when the default is ambiguous",
      });
      await environment.click();
      const profileOption = testPage.locator(`[role="option"][data-value="${profile.id}"]`);
      await expect(profileOption).toBeVisible();
      await profileOption.click();
      await expect(environment).toBeFocused();
      await expect(dialog.getByTestId("quick-chat-environment-description")).toContainText(
        "Quick Chat plugin profile",
      );
      await prCapture.screenshot("repo-free-plugin-desktop", {
        caption: "Quick Chat can use a plugin executor profile without repository context",
      });

      const draft = "Summarize this plugin-backed chat.";
      const attachmentName = "plugin-chat-notes.txt";
      const attachmentPath = path.join(testInfo.outputDir, attachmentName);
      fs.mkdirSync(testInfo.outputDir, { recursive: true });
      fs.writeFileSync(attachmentPath, "Keep this attachment with the rejected draft.");
      await dialog.getByTestId("task-description-input").fill(draft);
      await dialog.locator('input[type="file"]').first().setInputFiles(attachmentPath);
      await expect(dialog.getByText(attachmentName, { exact: true })).toBeVisible();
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
      await expect(
        dialog.getByText(/Fixture Remote Sandbox · Quick Chat plugin profile/),
      ).toBeVisible({ timeout: 30_000 });
    } finally {
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: originalDefaultExecutor,
        default_agent_profile_id: originalDefaultAgentProfile,
      });
      if (createdProfileIds.length > 0) {
        await apiClient.e2eReset(seedData.workspaceId, [seedData.workflowId]);
        for (const profileId of createdProfileIds) {
          await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
        }
      }
      if (pluginInstallAttempted) await uninstallFixturePlugin(apiClient);
      await expect
        .poll(async () =>
          (await apiClient.listExecutors()).executors.some(
            (executor) =>
              executor.provider?.plugin_id === "kandev-plugin-e2e" ||
              (executor.type === "plugin_remote" && (executor.profiles?.length ?? 0) > 0),
          ),
        )
        .toBe(false);
    }
  });
});
