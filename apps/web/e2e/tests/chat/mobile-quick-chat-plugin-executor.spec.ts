import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { installFixtureExecutorProvider } from "../../helpers/plugin-executor-profile";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { selectAgentIfNeeded } from "./quick-chat-helpers";
import { openMobileQuickChatSetup } from "./quick-chat-saved-prompt-delivery-helpers";

test.describe("Quick Chat plugin executor on mobile", () => {
  test("rejects an ambiguous plugin profile and keeps the draft", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { workspaces } = await apiClient.listWorkspaces();
    const originalDefaultExecutor =
      workspaces.find((workspace) => workspace.id === seedData.workspaceId)?.default_executor_id ??
      "";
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
      await dialog.getByTestId("quick-chat-send").tap();

      const setupError = dialog.getByTestId("quick-chat-setup-error");
      await expect(setupError).toContainText(
        "Quick Chat needs one executor profile. Use New Task to choose a profile.",
      );
      await expect(dialog.getByTestId("task-description-input")).toHaveValue(draft);
      await assertNoDocumentHorizontalOverflow(testPage);
      const errorBox = await setupError.boundingBox();
      const viewport = testPage.viewportSize();
      expect(errorBox).not.toBeNull();
      expect(viewport).not.toBeNull();
      expect(errorBox!.x).toBeGreaterThanOrEqual(0);
      expect(errorBox!.x + errorBox!.width).toBeLessThanOrEqual(viewport!.width + 1);
    } finally {
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: originalDefaultExecutor,
      });
      await uninstallFixturePlugin(apiClient);
    }
  });
});
