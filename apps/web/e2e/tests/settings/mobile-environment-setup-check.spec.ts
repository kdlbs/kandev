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
      expect((await stop.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await prCapture.screenshot("setup-check-running-phone", {
        caption: "Running clean check with its stop action",
        locator: testPage.getByTestId("environment-setup-section"),
      });
    } finally {
      await profile.cleanup();
    }
  });
});
