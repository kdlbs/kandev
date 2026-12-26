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

  test("offers one stop action while a check runs", async ({ testPage, apiClient, prCapture }) => {
    const profile = await createMockRemoteProfile(apiClient, "E2E Running Check");
    const basePath = `/api/v1/executor-profiles/${encodeURIComponent(profile.profileId)}/environment-setup`;
    const failed = setupSnapshotWithCheck(profile.profileId);
    const snapshot = {
      ...failed,
      open_revision: { ...failed.open_revision, status: "checking" },
      latest_check: {
        ...failed.latest_check,
        status: "running",
        error_message: "",
        steps: [
          { name: "Shared tools", kind: "shared", status: "passed", output: "installed" },
          { name: "Repository setup: docs-site", kind: "repository", status: "running" },
        ],
      },
    };
    try {
      await testPage.route(`**${basePath}`, (route) =>
        route.fulfill({ status: 200, json: snapshot }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      const check = testPage.getByTestId("environment-setup-check-progress");
      const stop = check.getByRole("button", { name: "Stop check" });
      await expect(stop).toHaveCount(1);
      await expect(stop).toBeVisible();
      await prCapture.screenshot("setup-check-running", {
        caption: "Running clean check with its stop action",
        locator: testPage.getByTestId("environment-setup-section"),
      });
    } finally {
      await profile.cleanup();
    }
  });
});
