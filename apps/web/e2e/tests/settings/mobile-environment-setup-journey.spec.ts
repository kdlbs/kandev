import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  createRevision,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithCheck,
} from "../../helpers/environment-setup";

test.describe("Mobile environment setup journey", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("reaches review and keeps the phone layout stable", async ({ testPage, apiClient }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Journey");
    try {
      await createRevision(apiClient, profile.profileId, {
        shared_script: "printf mobile-journey",
        summary: "Mobile journey",
      });
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-approve")).toBeVisible();
      const stage = testPage.getByTestId("environment-setup-stage-progress");
      await expect(stage).toBeVisible();
      expect((await stage.boundingBox())?.height ?? 0).toBeLessThan(28);
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth + 1,
        ),
      ).toBe(true);
    } finally {
      await profile.cleanup();
    }
  });

  test("offers a touch-sized retry after a cancelled check", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Stopped Check");
    const basePath = `/api/v1/executor-profiles/${encodeURIComponent(profile.profileId)}/environment-setup`;
    const snapshot = setupSnapshotWithCheck(profile.profileId);
    snapshot.open_revision = { ...snapshot.open_revision, status: "proposed" };
    snapshot.latest_check = { ...snapshot.latest_check, status: "cancelled" };
    try {
      await testPage.route(`**${basePath}`, (route) =>
        route.fulfill({ status: 200, json: snapshot }),
      );
      await testPage.route(`**${basePath}/revisions`, (route) =>
        route.fulfill({ status: 200, json: { revisions: [snapshot.open_revision] } }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);

      const retry = testPage.getByTestId("environment-setup-check-again");
      await expect(retry).toBeVisible();
      expect((await retry.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await prCapture.screenshot("setup-cancelled-check-retry-phone", {
        caption: "Touch-sized retry action after a cancelled setup check",
        locator: testPage.getByTestId("environment-setup-check-progress"),
      });
    } finally {
      await profile.cleanup();
    }
  });
});
