import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { installFixtureExecutorProvider } from "../../helpers/plugin-executor-profile";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { selectAgentIfNeeded } from "./quick-chat-helpers";
import { openMobileQuickChatSetup } from "./quick-chat-saved-prompt-delivery-helpers";

test.describe("Quick Chat plugin executor on mobile", () => {
  test("asks for a plugin profile when the default is ambiguous", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { workspaces } = await apiClient.listWorkspaces();
    const originalWorkspace = workspaces.find((workspace) => workspace.id === seedData.workspaceId);
    const originalDefaultExecutor = originalWorkspace?.default_executor_id ?? "";
    const originalDefaultAgentProfile = originalWorkspace?.default_agent_profile_id ?? "";
    try {
      const executor = await installFixtureExecutorProvider(testPage, apiClient);
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: executor.id,
        default_agent_profile_id: seedData.agentProfileId,
      });
      await Promise.all([
        apiClient.createExecutorProfile(executor.id, {
          name: "Quick Chat phone profile one",
          config: { region: "eu-west-1" },
        }),
        apiClient.createExecutorProfile(executor.id, {
          name: "Quick Chat phone profile two",
          config: { region: "us-east-1" },
        }),
      ]);

      const dialog = await openMobileQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage);
      const draft = "Which profile should this phone chat use?";
      await dialog.getByTestId("task-description-input").fill(draft);
      await expect(dialog.getByTestId("quick-chat-environment-profile-required")).toContainText(
        "Choose an executor profile to continue.",
      );
      await expect(dialog.getByTestId("task-description-input")).toHaveValue(draft);
      await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();
      await assertNoDocumentHorizontalOverflow(testPage);
      const notice = dialog.getByTestId("quick-chat-environment-profile-required");
      const errorBox = await notice.boundingBox();
      const viewport = testPage.viewportSize();
      expect(errorBox).not.toBeNull();
      expect(viewport).not.toBeNull();
      expect(errorBox!.x).toBeGreaterThanOrEqual(0);
      expect(errorBox!.x + errorBox!.width).toBeLessThanOrEqual(viewport!.width + 1);
    } finally {
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: originalDefaultExecutor,
        default_agent_profile_id: originalDefaultAgentProfile,
      });
      await uninstallFixturePlugin(apiClient);
    }
  });
});
