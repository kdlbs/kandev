import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { mockReadinessRoute } from "../../helpers/environment-setup";

useRegularMode();

test.describe("Mobile task creation agent readiness", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await backend.useEnv({ KANDEV_FEATURES_ENVIRONMENT_SETUP: "true" });
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("keeps the blocked row and actions reachable on phone", async ({ testPage }) => {
    test.setTimeout(120_000);
    await mockReadinessRoute(testPage, "blocked");
    await testPage.goto("/");
    const fab = testPage.getByTestId("mobile-fab");
    await expect(fab).toBeVisible({ timeout: 20_000 });
    await fab.click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const row = dialog.locator('[data-testid^="task-create-readiness-"]').first();
    await expect(row).toBeVisible({ timeout: 20_000 });
    await expect(row).toContainText("no usable credentials");
    await expect(dialog.getByTestId("task-create-readiness-change-agent")).toBeVisible();
    const addCredentials = dialog.getByTestId("task-create-readiness-add-credentials");
    await expect(addCredentials).toBeVisible();
    const [changeBox, addBox] = await Promise.all([
      dialog.getByTestId("task-create-readiness-change-agent").boundingBox(),
      addCredentials.boundingBox(),
    ]);
    expect(addBox?.height).toBe(changeBox?.height);
    const description = dialog.getByTestId("task-description-input");
    await description.fill("Keep this readiness draft prompt");
    await expect(dialog.getByTestId("submit-start-agent")).toBeDisabled();
    await expect(description).toContainText("Keep this readiness draft prompt");
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1),
    ).toBe(true);
  });
});
