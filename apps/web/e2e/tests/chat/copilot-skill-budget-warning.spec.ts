import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { taskUnreadSessionIds } from "../../helpers/unread-divider";
import {
  expectNoCopilotSkillBudgetEchoes,
  markCopilotSkillBudgetSessionRead,
  seedCopilotSkillBudgetTask,
  signalCopilotSkillBudgetIdle,
  waitForCopilotSkillBudgetDelivery,
  waitForCopilotSkillBudgetStartup,
} from "./copilot-skill-budget-warning-helpers";

test.describe("Copilot skill budget warning", () => {
  test.setTimeout(120_000);

  test("shows one quiet status row across idle changes and reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const releaseEnvironment = await backend.useEnv({ KANDEV_E2E_MOCK_COPILOT: "true" });
    let fixture: Awaited<ReturnType<typeof seedCopilotSkillBudgetTask>> | undefined;
    try {
      fixture = await seedCopilotSkillBudgetTask(apiClient, backend, seedData);
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 45_000 });
      await markCopilotSkillBudgetSessionRead(apiClient, fixture.sessionId);
      await expect
        .poll(() => taskUnreadSessionIds(apiClient, seedData.workspaceId, fixture!.taskId), {
          timeout: 30_000,
          message: "Waiting for the setup turn to be marked read",
        })
        .toEqual([]);

      await waitForCopilotSkillBudgetStartup(apiClient, fixture.tracePath, fixture);
      const warning = testPage.getByTestId("copilot-skill-budget-warning");
      await expect(warning).toBeVisible();
      await expect(warning).toContainText("Copilot skill prompt budget warning");
      await expect(warning).toContainText("100-character");
      await expect(warning).toHaveCount(1);
      const startupBox = await warning.boundingBox();

      signalCopilotSkillBudgetIdle(fixture);
      await waitForCopilotSkillBudgetDelivery(apiClient, fixture.tracePath, fixture);
      await expect(warning).toContainText("450-character");
      await expect(warning).toHaveCount(1);
      const updatedBox = await warning.boundingBox();
      expect(startupBox).toBeTruthy();
      expect(updatedBox).toBeTruthy();
      expect(Math.abs(updatedBox!.y - startupBox!.y)).toBeLessThanOrEqual(2);
      await expectNoCopilotSkillBudgetEchoes(apiClient, fixture.sessionId);
      // The setup prompt creates one turn. Startup and idle warnings must not add another.
      expect((await apiClient.listSessionTurns(fixture.sessionId)).turns).toHaveLength(1);
      expect(await taskUnreadSessionIds(apiClient, seedData.workspaceId, fixture.taskId)).toEqual(
        [],
      );

      await testPage.reload();
      await session.waitForLoad();
      const reloaded = testPage.getByTestId("copilot-skill-budget-warning");
      await expect(reloaded).toHaveCount(1);
      await expect(reloaded).toContainText("450-character");

      await session.sendMessage("Continue after the skill budget warning");
      await session.waitForChatIdle({ timeout: 45_000 });
      const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
      expect(turns.length).toBeGreaterThan(1);
      await expect(session.chat).toContainText(
        'I\'ve completed the analysis of your request: "Continue after the skill budget warning"',
      );
      await expect(testPage.getByTestId("copilot-skill-budget-warning")).toHaveCount(1);
      await expectNoCopilotSkillBudgetEchoes(apiClient, fixture.sessionId);
    } finally {
      await fixture?.dispose();
      await releaseEnvironment();
    }
  });
});
