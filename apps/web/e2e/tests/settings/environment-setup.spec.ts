import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  saveManualProposalThroughUI,
} from "../../helpers/environment-setup";

test.describe("Environment setup profile section", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("writes a manual proposal, shows review, and keeps it after reload", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Manual Setup");
    try {
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-status")).toContainText("Not set up");
      await saveManualProposalThroughUI(testPage, "printf manual-setup > /tmp/manual-setup");
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "manual-setup",
      );
      await testPage.reload();
      await expect(testPage.getByTestId("environment-setup-section")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "manual-setup",
      );
      await expect(testPage.getByTestId("environment-setup-request-changes")).toHaveCount(0);
      await expect(testPage.getByTestId("environment-setup-approve")).toBeVisible();
    } finally {
      await profile.cleanup();
    }
  });
});
