import { test, expect } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  chooseBindingSecret,
  cleanupEnvironmentTask,
  expectVisualHierarchy,
  repositoryBindingKeys,
  seedEnvironmentTask,
  type EnvironmentFixture,
} from "./task-environment-panel-helpers";

async function expectNoHorizontalOverflow(page: import("@playwright/test").Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
}

test.describe("Task Environment panel on a phone", () => {
  test("opens from Panels and edits a binding in a sheet", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    let fixture: EnvironmentFixture | undefined;
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Env panel phone");
      await openTaskSession(testPage, fixture.taskId);

      await testPage.getByTestId("mobile-task-views-trigger").tap();
      await testPage.getByTestId("mobile-environment-open").tap();
      const panel = testPage.getByTestId("environment-panel");
      await expect(panel).toBeVisible();
      await expect(panel.getByTestId("env-section-files")).toContainText(".env");
      await expectNoHorizontalOverflow(testPage);

      await panel.getByTestId(`env-binding-add-${seedData.repositoryId}`).tap();
      const sheet = testPage.getByTestId("env-binding-editor");
      await expect(sheet).toBeVisible();
      await testPage.getByTestId("env-binding-key").fill("E2E_PHONE_TOKEN");
      await chooseBindingSecret(testPage, fixture.secretName);
      const save = testPage.getByTestId("env-binding-save");
      await expect(save).toBeInViewport();
      await expectNoHorizontalOverflow(testPage);
      await save.tap();

      await expect(sheet).toHaveCount(0);
      const row = panel.getByTestId(`env-binding-${seedData.repositoryId}-E2E_PHONE_TOKEN`);
      await expect(row).toHaveAttribute("data-pending", "");
      await expectVisualHierarchy(panel);
      await expect(testPage.getByTestId("env-apply-notice-key")).toHaveText(["E2E_PHONE_TOKEN"]);

      // Row actions stay visible without hover, and a state icon explains itself in a drawer.
      await expect(
        panel.getByTestId(`env-binding-edit-${seedData.repositoryId}-E2E_PHONE_TOKEN`),
      ).toBeVisible();
      await row.getByTestId("env-row-pending").tap();
      const drawer = testPage.getByTestId("env-hint-drawer");
      await expect(drawer).toContainText("Reset environment to apply it");
      await drawer.getByRole("button", { name: "Close" }).tap();
      await expect(drawer).toHaveCount(0);
      await expectNoHorizontalOverflow(testPage);
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toContain(
        "E2E_PHONE_TOKEN",
      );
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture);
    }
  });
});
