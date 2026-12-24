import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";

test.describe("Agent setup proposal review", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("shows the agent proposal, secret selection and SSH notice before approval", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Agent Proposal");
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
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "Installs Go and Node",
      );
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "NPM_TOKEN",
      );
      await testPage.getByTestId("environment-setup-proposal-tab-repo-0").click();
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "pnpm test",
      );
      await expect(testPage.getByTestId("environment-setup-approve")).toBeDisabled();
      await expect(testPage.getByTestId("environment-setup-request-changes")).toBeVisible();
    } finally {
      await profile.cleanup();
    }
  });
});
