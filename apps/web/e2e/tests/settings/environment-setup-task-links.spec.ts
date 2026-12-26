import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  getSetupSnapshot,
  startAgentSetup,
} from "../../helpers/environment-setup";

test.describe("Environment setup task links", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("keeps the profile page in place and the running setup task one click away", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "sprites");
    try {
      const taskId = await startAgentSetup(
        testPage,
        apiClient,
        profile.profileId,
        seedData.repositoryId,
      );
      const section = testPage.getByTestId("environment-setup-section");
      const cardLink = section.getByTestId("environment-setup-open-run-task");
      await expect(cardLink).toHaveAttribute("href", `/t/${taskId}`);

      await section.evaluate((element) => {
        const state = window as unknown as { setupHidden: number };
        state.setupHidden = 0;
        new MutationObserver(() => {
          if (!element.isConnected || (element as HTMLElement).offsetParent === null) {
            state.setupHidden += 1;
          }
        }).observe(document.body, { attributes: true, childList: true, subtree: true });
      });
      await section.getByTestId("environment-setup-approve").click();
      await expect(section.getByTestId("environment-setup-check-progress")).toBeVisible();
      await expect(cardLink).toBeVisible();
      await expect
        .poll(
          async () => (await getSetupSnapshot(apiClient, profile.profileId)).open_revision?.summary,
          { timeout: 90_000, message: "the setup agent should correct the failed setup" },
        )
        .toBe("Corrected setup proposal");
      await expect(section).toContainText("Corrected setup proposal", { timeout: 15_000 });
      expect(
        await testPage.evaluate(() => (window as unknown as { setupHidden: number }).setupHidden),
      ).toBe(0);
      await prCapture.screenshot("setup-card-task-link", {
        caption: "Environment setup card with a permanent link to its task",
        locator: section,
      });

      await testPage.goto("/");
      const board = testPage.getByTestId("kanban-board");
      const sidebar = testPage.getByTestId("app-sidebar");
      const linkId = `environment-setup-task-link-${taskId}`;
      await expect(board.getByTestId(linkId)).toContainText("Your review");
      await expect(sidebar.getByTestId(linkId)).toContainText("Your review");
      await prCapture.screenshot("setup-task-links", {
        caption: "Running setup task in the sidebar and above the board",
      });
      await sidebar.getByTestId(linkId).click();
      await expect(testPage).toHaveURL(new RegExp(`/t/${taskId}`));
      await expect(sidebar.getByTestId(linkId)).toHaveAttribute("aria-current", "page");

      const run = (await getSetupSnapshot(apiClient, profile.profileId)).active_run;
      const cancelled = await apiClient.rawRequest(
        "POST",
        `/api/v1/executor-profiles/${profile.profileId}/environment-setup/runs/${run?.id}/cancel`,
        {},
      );
      expect(cancelled.ok).toBe(true);
      await expect(sidebar.getByTestId(linkId)).toHaveCount(0);
    } finally {
      await profile.cleanup();
    }
  });
});
