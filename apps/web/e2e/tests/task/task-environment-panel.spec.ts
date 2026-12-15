import { test, expect } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  chooseBindingSecret,
  cleanupEnvironmentTask,
  envFileAction,
  expectFileContent,
  expectGitWarning,
  expectPendingFilter,
  expectResetNeeded,
  expectSourceOrder,
  resetFromNotice,
  repositoryBindingKeys,
  seedEnvironmentTask,
  type EnvironmentFixture,
} from "./task-environment-panel-helpers";

test.describe("Task Environment panel", () => {
  test("binds a Workspace secret, edits .env, and promotes an entry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    let fixture: EnvironmentFixture | undefined;
    const promotedName = `promote-me-${(await apiClient.getRepository(seedData.repositoryId)).name}`
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-");
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Env panel desktop");
      const session = await openTaskSession(testPage, fixture.taskId);

      await session.addPanelButton().click();
      await testPage.getByTestId("add-environment-panel").click();
      const panel = testPage.getByTestId("environment-panel");
      await expect(panel).toBeVisible();

      // Sections and groups render strongest source first.
      await expectSourceOrder(panel, seedData.repositoryId);
      await expect(panel.getByTestId(`env-workspace-secret-${fixture.secretId}`)).toContainText(
        "••••••",
      );
      await expect(panel).not.toContainText("e2e-env-panel-value");

      // Bind the Workspace secret; the apply notice explains the reset requirement.
      await panel.getByTestId(`env-binding-add-${seedData.repositoryId}`).click();
      await testPage.getByTestId("env-binding-key").fill("E2E_PANEL_TOKEN");
      await chooseBindingSecret(testPage, fixture.secretName);
      await testPage.getByTestId("env-binding-save").click();
      await expect(
        panel.getByTestId(`env-binding-${seedData.repositoryId}-E2E_PANEL_TOKEN`),
      ).toBeVisible();
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toContain(
        "E2E_PANEL_TOKEN",
      );

      // The new binding is not in the running session: shaded row, notice lists it.
      await expectResetNeeded(testPage, panel, seedData.repositoryId, fixture.secretId);
      await expectPendingFilter(panel, seedData.repositoryId);
      await expectGitWarning(testPage, panel);

      // Edit a worktree .env value; other lines are preserved.
      await envFileAction(testPage, "edit", "API_URL").click();
      await testPage.getByTestId("env-file-value").fill("http://new.example");
      await testPage.getByTestId("env-file-save").click();
      await expectFileContent(
        fixture.envFilePath,
        (content) =>
          content.includes("API_URL=http://new.example") && content.startsWith("# local settings"),
      );

      // Promote an entry: secret + binding created, line removed from the file.
      await envFileAction(testPage, "promote", "PROMOTE_ME").click();
      await expect(testPage.getByTestId("env-promote-remove")).toBeChecked();
      await testPage.getByTestId("env-promote-confirm").click();
      await expect(testPage.getByTestId("env-promote-dialog")).toHaveCount(0);
      await expectFileContent(fixture.envFilePath, (content) => !content.includes("PROMOTE_ME"));
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toContain("PROMOTE_ME");

      // Bindings and reset-needed marks persist across a reload.
      await testPage.reload();
      const promoted = testPage.getByTestId(`env-binding-${seedData.repositoryId}-PROMOTE_ME`);
      await expect(promoted).toHaveAttribute("data-pending", "");
      await expect(testPage.getByTestId("env-apply-notice-key")).toHaveText([
        "E2E_PANEL_TOKEN",
        "PROMOTE_ME",
      ]);

      // Reset environment clears the notice and every mark.
      await resetFromNotice(testPage);
      await expect(testPage.getByTestId("env-apply-notice")).toHaveCount(0);
      await expect(promoted).not.toHaveAttribute("data-pending");
      await expect(testPage.getByTestId("env-chip-pending")).toHaveCount(0);
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture, [promotedName]);
    }
  });
});
