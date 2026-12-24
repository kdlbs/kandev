import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  createRevision,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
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
});
