import { test, expect } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  chooseBindingSecret,
  cleanupEnvironmentTask,
  envFileAction,
  expectFileContent,
  repositoryBindingKeys,
  seedEnvironmentTask,
  type EnvironmentFixture,
} from "./task-environment-panel-helpers";

const GROUP_ORDER = [
  "env-group-repository-bindings",
  "env-group-workspace-secrets",
  "env-group-env-files",
  "env-group-executor-profile",
  "env-group-agent-profile",
  "env-group-global-secrets",
];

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

      // Every source group renders, in the required order.
      const groupIds = await panel
        .locator('[data-testid^="env-group-"]')
        .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("data-testid")));
      expect(groupIds).toEqual(GROUP_ORDER);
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
      await expect(testPage.getByTestId("env-apply-notice")).toBeVisible();
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toContain(
        "E2E_PANEL_TOKEN",
      );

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

      // Bindings persist across a reload.
      await testPage.reload();
      await expect(
        testPage.getByTestId(`env-binding-${seedData.repositoryId}-PROMOTE_ME`),
      ).toBeVisible();
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture, [promotedName]);
    }
  });
});
