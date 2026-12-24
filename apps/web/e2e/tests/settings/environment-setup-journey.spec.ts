import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  createRevision,
  enableEnvironmentSetup,
  getSetupSnapshot,
  openEnvironmentSetupProfile,
} from "../../helpers/environment-setup";

test.describe("Environment setup journey", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("saves a verified manual setup and shows it after reload", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Setup Journey");
    try {
      await createRevision(apiClient, profile.profileId, {
        shared_script: "printf journey-ready > /tmp/journey-ready",
        summary: "Journey shared tools",
      });
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      await testPage.getByTestId("environment-setup-approve").click();
      await expect
        .poll(
          async () => (await getSetupSnapshot(apiClient, profile.profileId)).active_revision?.id,
          {
            timeout: 120_000,
            message: "manual setup should pass its clean check and become active",
          },
        )
        .toBeTruthy();
      await testPage.reload();
      await expect(testPage.getByTestId("environment-setup-status")).toContainText("Verified");
      await expect(testPage.getByTestId("environment-setup-active")).toContainText(
        "Journey shared tools",
      );
    } finally {
      await profile.cleanup();
    }
  });
});
