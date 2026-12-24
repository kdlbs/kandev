import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { openCreateTaskDialog } from "../../helpers/create-task-dialog";
import { mockReadinessRoute } from "../../helpers/environment-setup";

useRegularMode();

test.describe("Task creation agent readiness", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await backend.useEnv({ KANDEV_FEATURES_ENVIRONMENT_SETUP: "true" });
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("blocks start with the missing agent credentials row and keeps draft visible", async ({
    testPage,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    await mockReadinessRoute(testPage, "blocked");
    await testPage.goto("/");
    await openCreateTaskDialog(testPage);
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const row = dialog.locator('[data-testid^="task-create-readiness-"]').first();
    await expect(row).toBeVisible({ timeout: 20_000 });
    await expect(row).toContainText("no usable credentials");
    await expect(row).toContainText("Used by: Review");
    await expect(dialog.getByTestId("task-create-readiness-change-agent")).toBeVisible();
    const addCredentials = dialog.getByTestId("task-create-readiness-add-credentials");
    await expect(addCredentials).toBeVisible();
    const [changeBox, addBox] = await Promise.all([
      dialog.getByTestId("task-create-readiness-change-agent").boundingBox(),
      addCredentials.boundingBox(),
    ]);
    expect(addBox?.height).toBe(changeBox?.height);
    const title = dialog.getByTestId("task-title-input");
    if (await title.isVisible()) await title.fill("Readiness draft survives");
    const description = dialog.getByTestId("task-description-input");
    await description.fill("Keep this readiness draft prompt");
    await expect(dialog.getByTestId("submit-start-agent")).toBeDisabled();
    await expect(description).toContainText("Keep this readiness draft prompt");
    if (await title.isVisible()) await expect(title).toHaveValue("Readiness draft survives");
  });

  test("shows a warning with Test now without blocking the start", async ({ testPage }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    await mockReadinessRoute(testPage, "warn");
    await testPage.goto("/");
    await openCreateTaskDialog(testPage);
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const row = dialog.locator('[data-testid^="task-create-readiness-"]').first();
    await expect(row).toBeVisible({ timeout: 20_000 });
    await expect(row).toContainText("last tested");
    await expect(row.getByTestId(/task-create-agent-test-/)).toBeVisible();
    await expect(dialog.getByTestId("task-create-readiness-change-agent")).toHaveCount(0);
  });
});
