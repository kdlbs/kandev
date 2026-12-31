import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  checkConnectorDisclosure,
  noticeTextContrast,
  copilotConnectorWarning,
  expectCopilotSkillBudgetWarningBeforeSetupReply,
  expectNoCopilotSkillBudgetEchoes,
  markCopilotSkillBudgetSessionRead,
  seedCopilotSkillBudgetTask,
  signalCopilotSkillBudgetIdle,
  signalCopilotSkillBudgetSetupReply,
  skillBudgetWarningContrast,
  waitForCopilotSkillBudgetDelivery,
  waitForCopilotSkillBudgetStartup,
} from "./copilot-skill-budget-warning-helpers";

test.describe("Copilot skill budget warning on mobile", () => {
  test.setTimeout(120_000);

  test("wraps, stays readable, and keeps the updated row after reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    const releaseEnvironment = await backend.useEnv({ KANDEV_E2E_MOCK_COPILOT: "true" });
    let fixture: Awaited<ReturnType<typeof seedCopilotSkillBudgetTask>> | undefined;
    try {
      fixture = await seedCopilotSkillBudgetTask(apiClient, backend, seedData);
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await waitForCopilotSkillBudgetStartup(apiClient, fixture.tracePath, fixture);
      signalCopilotSkillBudgetSetupReply(fixture);
      await session.waitForChatIdle({ timeout: 45_000 });
      const warning = testPage.getByTestId("copilot-skill-budget-warning");
      await expect(warning).toBeVisible();
      await expect(warning).toContainText("100-character");
      await expectCopilotSkillBudgetWarningBeforeSetupReply(session.activeChat());
      await expectNoCopilotSkillBudgetEchoes(apiClient, fixture.sessionId);
      await markCopilotSkillBudgetSessionRead(apiClient, fixture.sessionId);

      signalCopilotSkillBudgetIdle(fixture);
      await waitForCopilotSkillBudgetDelivery(apiClient, fixture.tracePath, fixture);
      await expect(warning).toContainText("450-character");
      await expectCopilotSkillBudgetWarningBeforeSetupReply(session.activeChat());
      await expectNoCopilotSkillBudgetEchoes(apiClient, fixture.sessionId);

      const statusBox = await warning.boundingBox();
      const chatBox = await session.chat.boundingBox();
      expect(statusBox).toBeTruthy();
      expect(chatBox).toBeTruthy();
      expect(statusBox!.x).toBeGreaterThanOrEqual(chatBox!.x - 1);
      expect(statusBox!.x + statusBox!.width).toBeLessThanOrEqual(chatBox!.x + chatBox!.width + 1);

      const details = warning.locator("p").last();
      const overflow = await details.evaluate(
        (element) => element.scrollWidth - element.clientWidth,
      );
      expect(overflow).toBeLessThanOrEqual(1);

      const connector = copilotConnectorWarning(session.activeChat());
      await checkConnectorDisclosure(session.activeChat(), true, prCapture);
      await connector.getByRole("button").tap();
      const connectorBox = await connector.boundingBox();
      expect(connectorBox).toBeTruthy();
      expect(connectorBox!.x).toBeGreaterThanOrEqual(chatBox!.x - 1);
      expect(connectorBox!.x + connectorBox!.width).toBeLessThanOrEqual(
        chatBox!.x + chatBox!.width + 1,
      );
      const connectorOverflow = await connector
        .locator("p")
        .last()
        .evaluate((element) => element.scrollWidth - element.clientWidth);
      expect(connectorOverflow).toBeLessThanOrEqual(1);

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
          expect(await skillBudgetWarningContrast(testPage)).toBeGreaterThanOrEqual(4.5);
          expect(await noticeTextContrast(connector.getByRole("button"))).toBeGreaterThanOrEqual(
            4.5,
          );
          expect(await noticeTextContrast(connector.locator("p").last())).toBeGreaterThanOrEqual(
            4.5,
          );
        }
      } finally {
        await root.evaluate((element, className) => {
          element.className = className ?? "";
        }, originalClasses);
      }

      await testPage.reload();
      await session.waitForLoad();
      await expect(warning).toContainText("450-character");
      await expectCopilotSkillBudgetWarningBeforeSetupReply(session.activeChat());
      await expect(await session.composerReady()).toBeVisible();

      await session.sendMessageViaButton("Continue after the warning");
      await session.waitForChatIdle({ timeout: 45_000 });
      await expect(session.chat).toContainText(
        'I\'ve completed the analysis of your request: "Continue after the warning"',
      );
      await expect(warning).toHaveCount(1);
      await expectNoCopilotSkillBudgetEchoes(apiClient, fixture.sessionId);
    } finally {
      await fixture?.dispose();
      await releaseEnvironment();
    }
  });
});
