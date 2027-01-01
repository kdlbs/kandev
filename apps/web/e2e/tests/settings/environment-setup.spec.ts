import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  openEnvironmentSetupProfile,
  saveManualProposalThroughUI,
} from "../../helpers/environment-setup";

test.describe("Environment setup profile section", () => {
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

  test("keeps setup and running sprites on their owning tabs", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const executor = await apiClient.createExecutor("E2E Setup Sprites", "sprites");
    const secret = await apiClient.createSecret("e2e-setup-sprites", "fixture-token");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E Sprites Setup",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [{ key: "SPRITES_API_TOKEN", secret_id: secret.id }],
    });
    try {
      await testPage.route("**/api/v1/sprites/status?*", (route) =>
        route.fulfill({ json: { connected: true, token_configured: true, instance_count: 1 } }),
      );
      await testPage.route("**/api/v1/sprites/instances?*", (route) =>
        route.fulfill({
          json: [{ name: "kandev-e2e-sprite", health_status: "running", uptime_seconds: 60 }],
        }),
      );
      await openEnvironmentSetupProfile(testPage, profile.id);
      const setup = testPage.getByTestId("environment-setup-section");
      await testPage.getByRole("tab", { name: "Environment" }).click();
      await expect(setup).toBeVisible();
      await testPage.getByRole("tab", { name: "General" }).click();
      const sprite = testPage.getByText("kandev-e2e-sprite");
      await expect(sprite).toBeVisible();
      await sprite.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-sprites-on-general-tab", {
        caption: "Running Sprites stay with the General profile settings",
      });
    } finally {
      await apiClient.deleteExecutorProfile(profile.id).catch(() => undefined);
      await apiClient.deleteSecret(secret.id).catch(() => undefined);
      await apiClient.deleteExecutor(executor.id).catch(() => undefined);
    }
  });
});
