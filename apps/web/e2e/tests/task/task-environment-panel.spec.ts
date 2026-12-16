import { test, expect } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  captureAgentProfileEnv,
  captureExecutorProfileEnv,
  chooseBindingSecret,
  cleanupEnvironmentTask,
  envFileAction,
  expectFileContent,
  expectGitWarning,
  expectPendingFilter,
  expectResetNeeded,
  expectSourceOrder,
  expectVisualHierarchy,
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
      await expectVisualHierarchy(panel);
      // Each group names its source kind, so similar profile names stay distinct.
      await expect(
        panel.getByTestId(`env-group-repository-${seedData.repositoryId}`),
      ).toContainText("Repository");
      await expect(panel.getByTestId("env-group-executor-profile")).toContainText(
        "Executor profile",
      );
      await expect(panel.getByTestId("env-group-agent-profile")).toContainText("Agent profile");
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

      // Reset environment clears the notice and every mark. Until the next
      // launch there is no environment, so nothing is offered for reset.
      await resetFromNotice(testPage);
      await expect(testPage.getByTestId("env-apply-notice")).toHaveCount(0);
      await expect(promoted).not.toHaveAttribute("data-pending");
      await expect(testPage.getByTestId("env-chip-pending")).toHaveCount(0);
      await expect(testPage.getByTestId("env-fresh-environment")).toBeVisible();
      await expect(panel.getByTestId("env-files-unavailable")).toBeVisible();

      // The Terminal and Files panes stop showing the deleted environment.
      await session.clickTab("Terminal");
      await expect(
        testPage
          .locator('[data-testid="terminal-panel"]:visible')
          .getByTestId("environment-reset-notice"),
      ).toBeVisible();
      await session.clickTab("Files");
      await expect(session.files.getByTestId("environment-reset-notice")).toBeVisible();
      await session.clickTab("Environment");

      // A save in that state still shows no notice and no Reset action.
      await panel.getByTestId(`env-binding-edit-${seedData.repositoryId}-PROMOTE_ME`).click();
      await chooseBindingSecret(testPage, fixture.secretName);
      await testPage.getByTestId("env-binding-save").click();
      await expect(testPage.getByTestId("env-binding-editor")).toHaveCount(0);
      await expect(testPage.getByTestId("env-fresh-environment")).toBeVisible();
      await expect(testPage.getByTestId("env-apply-notice")).toHaveCount(0);
      await expect(testPage.getByTestId("env-apply-reset")).toHaveCount(0);

      // The session restarts in a new environment with the current values,
      // and its terminal binds to that environment.
      // The panel stays open through the relaunch, so it reloads by itself:
      // Workspace files come from the new environment, whose worktree has no .env.
      await apiClient.addUserMessage(fixture.taskId, fixture.sessionId, "/e2e:simple-message");
      await expect(testPage.getByTestId("env-fresh-environment")).toHaveCount(0, {
        timeout: 60_000,
      });
      await expect(panel.getByTestId("env-files-empty")).toBeVisible();
      await session.clickSessionChatTab();
      await session.expectChatResponseVisible("simple mock response", 1, { timeout: 60_000 });
      await session.clickTab("Terminal");
      await expect(testPage.getByTestId("environment-reset-notice")).toHaveCount(0);
      await session.expectTerminalConnected();
      await session.clickTab("Files");
      await expect(session.files.getByTestId("file-tree-scroll")).toBeVisible();
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture, [promotedName]);
    }
  });

  test("shows changes made elsewhere without a refresh", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    let fixture: EnvironmentFixture | undefined;
    const executorEnv = await captureExecutorProfileEnv(
      apiClient,
      seedData.worktreeExecutorProfileId,
    );
    const agentEnv = await captureAgentProfileEnv(apiClient, seedData.agentProfileId);
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Env panel live", {
        bindKey: "E2E_LIVE_TOKEN",
      });
      const session = await openTaskSession(testPage, fixture.taskId);
      await session.addPanelButton().click();
      await testPage.getByTestId("add-environment-panel").click();
      const panel = testPage.getByTestId("environment-panel");
      const binding = panel.getByTestId(`env-binding-${seedData.repositoryId}-E2E_LIVE_TOKEN`);
      const secretRow = panel.getByTestId(`env-workspace-secret-${fixture.secretId}`);
      await expect(binding).toBeVisible();
      await expect(binding).not.toHaveAttribute("data-pending");

      // A value change from Settings marks the binding and the secret behind it.
      await apiClient.updateSecretValue(fixture.secretId, "rotated-value", seedData.workspaceId);
      await expect(binding).toHaveAttribute("data-pending", "");
      await expect(secretRow).toHaveAttribute("data-pending", "");

      // A profile variable added in Settings appears, marked, without a refresh.
      await executorEnv.add("E2E_LIVE_FLAG", "on");
      const flag = panel.getByTestId("env-executor_profile-E2E_LIVE_FLAG");
      await expect(flag).toBeVisible();
      await expect(flag).toHaveAttribute("data-pending", "");

      await agentEnv.add("E2E_AGENT_FLAG", "on");
      const agentFlag = panel.getByTestId("env-agent_profile-E2E_AGENT_FLAG");
      await expect(agentFlag).toBeVisible();
      await expect(agentFlag).toHaveAttribute("data-pending", "");
    } finally {
      await agentEnv.restore();
      await executorEnv.restore();
      await cleanupEnvironmentTask(apiClient, seedData, fixture);
    }
  });
});
