import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  expectNoCopilotWarningMessages,
  markCopilotManagedPluginsSessionRead,
  seedCopilotManagedPluginsTask,
  waitForCopilotManagedPluginsDelivery,
  warningTextContrast,
} from "./copilot-managed-plugins-warning-helpers";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test.describe("Copilot managed plugin warning on mobile", () => {
  test.setTimeout(120_000);

  test("wraps, stays readable, and keeps one row after reload and a reply", async ({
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
      await waitForCopilotManagedPluginsDelivery(apiClient, fixture.tracePath, fixture);
      await expectNoCopilotWarningMessages(apiClient, fixture.sessionId);
      // The setup prompt creates one turn. The two idle warnings must not add another.
      expect((await apiClient.listSessionTurns(fixture.sessionId)).turns).toHaveLength(1);

      const warning = testPage.getByTestId("copilot-managed-plugins-warning");
      await expect(warning).toBeVisible();
      await expect(warning).toContainText("Copilot could not refresh your organization's plugins.");
      const statusBox = await warning.boundingBox();
      const chatBox = await session.chat.boundingBox();
      expect(statusBox).toBeTruthy();
      expect(chatBox).toBeTruthy();
      expect(statusBox!.x).toBeGreaterThanOrEqual(chatBox!.x - 1);
      expect(statusBox!.x + statusBox!.width).toBeLessThanOrEqual(chatBox!.x + chatBox!.width + 1);

      const root = testPage.locator("html");
      const originalClasses = await root.getAttribute("class");
      try {
        for (const theme of ["light", "dark"] as const) {
          await root.evaluate((element, className) => {
            element.classList.remove("light", "dark");
            element.classList.add(className);
          }, theme);
          await expect
            .poll(() =>
              root.evaluate((element, className) => element.classList.contains(className), theme),
            )
            .toBe(true);
          expect(await warningTextContrast(testPage)).toBeGreaterThanOrEqual(4.5);
        }
      } finally {
        await root.evaluate((element, className) => {
          element.className = className ?? "";
        }, originalClasses);
      }

      await testPage.reload();
      await session.waitForLoad();
      await expect(testPage.getByTestId("copilot-managed-plugins-warning")).toHaveCount(1);

      await session.sendMessageViaButton("Continue with the current setup");
      await session.waitForChatIdle({ timeout: 45_000 });
      const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
      expect(turns.length).toBeGreaterThan(1);
      await expect(session.chat).toContainText(
        'I\'ve completed the analysis of your request: "Continue with the current setup"',
      );
      await expect(testPage.getByTestId("copilot-managed-plugins-warning")).toHaveCount(1);
      await expectNoCopilotWarningMessages(apiClient, fixture.sessionId);
    } finally {
      await fixture?.dispose();
      await releaseEnvironment();
    }
  });
});
