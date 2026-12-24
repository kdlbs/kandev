import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";

test.describe("Mobile agent proposal review", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("keeps primary approve and request changes reachable on phone", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Agent Proposal");
    try {
      const fixture = setupSnapshotWithOpenRevision(profile.profileId);
      await testPage.route(
        `**/api/v1/executor-profiles/${profile.profileId}/environment-setup`,
        (route) =>
          route.fulfill({
            status: 200,
            contentType: "application/json",
            body: JSON.stringify(fixture.snapshot),
          }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-approve")).toBeDisabled();
      await expect(testPage.getByTestId("environment-setup-request-changes")).toBeVisible();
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
