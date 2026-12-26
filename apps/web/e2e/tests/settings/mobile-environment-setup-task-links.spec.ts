import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  startAgentSetup,
} from "../../helpers/environment-setup";

test.describe("Mobile environment setup task links", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("reaches the running setup task from the board, task list and task menu", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "sprites");
    try {
      const taskId = await startAgentSetup(
        testPage,
        apiClient,
        profile.profileId,
        seedData.repositoryId,
      );
      const cardLink = testPage.getByTestId("environment-setup-open-run-task");
      await expect(cardLink).toBeVisible();
      expect((await cardLink.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await cardLink.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-card-task-link-phone", {
        caption: "Phone setup card with its task link",
      });

      const link = testPage
        .getByTestId(`environment-setup-task-link-${taskId}`)
        .filter({ visible: true });
      for (const [path, name] of [
        ["/", "board"],
        ["/tasks", "task-list"],
      ]) {
        await testPage.goto(path);
        await expect(link).toContainText("Your review");
        expect((await link.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
        expect(
          await testPage.evaluate(
            () => document.documentElement.scrollWidth <= window.innerWidth + 1,
          ),
        ).toBe(true);
        await prCapture.screenshot(`setup-task-link-phone-${name}`, {
          caption: `Running setup task on the phone ${name}`,
        });
      }

      const task = await apiClient.createTask(seedData.workspaceId, "Ordinary task", {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      });
      await testPage.goto(`/t/${task.id}`);
      await testPage.getByTestId("app-nav-trigger").tap();
      const menu = testPage.getByTestId("app-nav-sheet");
      const toggle = menu.getByTestId("mobile-navigation-tasks-toggle");
      if ((await toggle.getAttribute("aria-expanded")) !== "true") await toggle.tap();
      await menu.getByTestId(`environment-setup-task-link-${taskId}`).tap();
      await expect(testPage).toHaveURL(new RegExp(`/t/${taskId}`));
      await expect(menu).toBeHidden();
    } finally {
      await profile.cleanup();
    }
  });
});
