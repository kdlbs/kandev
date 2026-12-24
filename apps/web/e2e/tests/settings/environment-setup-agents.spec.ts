import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  setupSnapshotWithAgentResults,
} from "../../helpers/environment-setup";

test.describe("Agent results table", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("lists passed, failed and unsupported agents and retries a test", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Agent Results");
    try {
      const snapshot = setupSnapshotWithAgentResults(profile.profileId);
      await testPage.route(
        `**/api/v1/executor-profiles/${profile.profileId}/environment-setup`,
        (route) =>
          route.fulfill({
            status: 200,
            contentType: "application/json",
            body: JSON.stringify(snapshot),
          }),
      );
      await testPage.route("**/environment-setup/checks", (route) =>
        route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify({ id: "check-agent", status: "running", steps: [] }),
        }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-agent-results")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-agent-results")).toContainText(
        "Needs attention",
      );
      await expect(testPage.getByTestId("environment-setup-agent-results")).toContainText(
        "Cannot be tested automatically",
      );
      await expect(testPage.getByTestId("environment-setup-agent-results")).toContainText(
        "small amount of the agent's quota",
      );
      const addCredentials = testPage
        .getByTestId("environment-setup-agent-add-credentials")
        .first();
      const testAgain = testPage.getByTestId("environment-setup-test-agent-agent-bad");
      await expect(addCredentials).toBeVisible();
      const [credentialsBox, testAgainBox] = await Promise.all([
        addCredentials.boundingBox(),
        testAgain.boundingBox(),
      ]);
      expect(credentialsBox?.height).toBe(testAgainBox?.height);
      await testPage.getByTestId("environment-setup-test-agent-agent-good").first().click();
    } finally {
      await profile.cleanup();
    }
  });
});
