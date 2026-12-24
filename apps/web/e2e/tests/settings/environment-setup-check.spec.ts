import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithCheck,
} from "../../helpers/environment-setup";

test.describe("Clean check failure view", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("shows the failed repository step and output, and offers check again", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Check Failure");
    try {
      const snapshot = setupSnapshotWithCheck(profile.profileId);
      await testPage.route(
        `**/api/v1/executor-profiles/${profile.profileId}/environment-setup`,
        (route) =>
          route.fulfill({
            status: 200,
            contentType: "application/json",
            body: JSON.stringify(snapshot),
          }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-check-progress")).toContainText(
        "Clean check failed",
      );
      await expect(testPage.getByTestId("environment-setup-check-progress")).toContainText(
        "docs-site",
      );
      await expect(testPage.getByTestId("environment-setup-step-output")).toContainText(
        "docs-site build failed",
      );
      await expect(testPage.getByTestId("environment-setup-check-again")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-request-changes")).toBeVisible();
    } finally {
      await profile.cleanup();
    }
  });
});
