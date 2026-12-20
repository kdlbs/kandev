import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { taskUnreadSessionIds } from "../../helpers/unread-divider";
import {
  expectNoCopilotWarningMessages,
  markCopilotManagedPluginsSessionRead,
  seedCopilotManagedPluginsTask,
  waitForCopilotManagedPluginsDelivery,
} from "./copilot-managed-plugins-warning-helpers";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test.describe("Copilot managed plugin warning", () => {
  test.setTimeout(120_000);

  test("shows one quiet status row across retries and reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const releaseEnvironment = await backend.useEnv({ KANDEV_E2E_MOCK_COPILOT: "true" });
    let fixture: Awaited<ReturnType<typeof seedCopilotManagedPluginsTask>> | undefined;
    try {
      fixture = await seedCopilotManagedPluginsTask(apiClient, backend, seedData);
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 45_000 });
      await markCopilotManagedPluginsSessionRead(apiClient, fixture.sessionId);
      await expect
        .poll(() => taskUnreadSessionIds(apiClient, seedData.workspaceId, fixture!.taskId), {
          timeout: 30_000,
          message: "Waiting for the setup turn to be marked read",
        })
        .toEqual([]);

      await waitForCopilotManagedPluginsDelivery(apiClient, fixture.tracePath, fixture);
      await expectNoCopilotWarningMessages(apiClient, fixture.sessionId);
      // The setup prompt creates one turn. The two idle warnings must not add another.
      expect((await apiClient.listSessionTurns(fixture.sessionId)).turns).toHaveLength(1);
      expect(await taskUnreadSessionIds(apiClient, seedData.workspaceId, fixture.taskId)).toEqual(
        [],
      );

      const warning = testPage.getByTestId("copilot-managed-plugins-warning");
      await expect(warning).toBeVisible();
      await expect(warning).toContainText(
        "Copilot could not refresh your organization's plugins. It will continue with the current setup.",
      );
      await expect(warning).toHaveCount(1);
      await expectNoCopilotWarningMessages(apiClient, fixture.sessionId);

      await testPage.reload();
      await session.waitForLoad();
      await expect(testPage.getByTestId("copilot-managed-plugins-warning")).toHaveCount(1);
      await expect(testPage.getByTestId("copilot-managed-plugins-warning")).toContainText(
        "It will continue with the current setup.",
      );

      await session.sendMessage("Continue with the current setup");
      await session.waitForChatIdle({ timeout: 45_000 });
      const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
      expect(turns.length).toBeGreaterThan(1);
      await expect(session.chat).toContainText(
        'I\'ve completed the analysis of your request: "Continue with the current setup"',
      );
      await expect(testPage.getByTestId("copilot-managed-plugins-warning")).toHaveCount(1);
    } finally {
      await fixture?.dispose();
      await releaseEnvironment();
    }
  });
});
