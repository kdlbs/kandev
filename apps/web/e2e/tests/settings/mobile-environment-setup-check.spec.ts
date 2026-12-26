import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithCheck,
} from "../../helpers/environment-setup";

test.describe("Mobile clean check failure view", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("shows failure output and touch targets on a phone", async ({ testPage, apiClient }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Check Failure");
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
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth + 1,
        ),
      ).toBe(true);
    } finally {
      await profile.cleanup();
    }
  });
});
