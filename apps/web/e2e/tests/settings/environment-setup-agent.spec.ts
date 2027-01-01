import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  assignSetupWorkflowAgent,
  openEnvironmentSetupProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";
import { waitForAnimations } from "../../helpers/layout-assertions";

test.describe("Agent setup proposal review", () => {
  test("shows the grouped selectors and keeps secondary options collapsed", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Setup Dialog");
    let cleanupOtherAgent = async () => {};
    try {
      cleanupOtherAgent = await assignSetupWorkflowAgent(
        apiClient,
        seedData.workspaceId,
        seedData.agentProfileId,
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await testPage.getByTestId("environment-setup-start-with-agent").click();
      const dialog = testPage.getByTestId("environment-setup-start-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("environment-setup-workspace-select")).toHaveCount(0);
      await expect(dialog.getByTestId("environment-setup-extra-instructions")).toHaveCount(0);
      await dialog.getByTestId("environment-setup-repository-select").click();
      await testPage.getByTestId(`environment-setup-repository-${seedData.repositoryId}`).click();
      await expect(dialog.getByTestId("environment-setup-selected-repository")).toHaveCount(1);
      await testPage.keyboard.press("Escape");
      await expect(
        testPage.getByTestId(`environment-setup-repository-${seedData.repositoryId}`),
      ).toBeHidden();
      await testPage.getByTestId("environment-setup-agent-select").click();
      await expect(testPage.getByText("Used in your workflows", { exact: true })).toBeVisible();
      await expect(testPage.getByText("Other agents", { exact: true })).toBeVisible();
      await expect(testPage.getByText(/From workflow/)).toHaveCount(0);
      fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
      await waitForAnimations(testPage);
      await testPage.screenshot({
        path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-07-agent-list-desktop.png"),
        fullPage: true,
      });
      await testPage.keyboard.press("Escape");
      await testPage.getByTestId("environment-setup-more-options").click();
      await expect(dialog.getByTestId("environment-setup-extra-instructions")).toBeVisible();
      await testPage.getByTestId("environment-setup-more-options").click();
      await waitForAnimations(testPage);
      await testPage.screenshot({
        path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-07-dialog-desktop.png"),
        fullPage: true,
      });
    } finally {
      await cleanupOtherAgent();
      await profile.cleanup();
    }
  });

  test("shows the agent proposal, secret selection and SSH notice before approval", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Agent Proposal");
    try {
      const fixture = setupSnapshotWithOpenRevision(profile.profileId);
      await testPage.route(
        `**/api/v1/executor-profiles/${profile.profileId}/environment-setup`,
        (route) =>
          route.fulfill({
            status: 200,
            contentType: "application/json",
            body: JSON.stringify(fixture.snapshot),
          }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "Installs Go and Node",
      );
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "NPM_TOKEN",
      );
      await testPage.getByTestId("environment-setup-proposal-tab-repo-0").click();
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toContainText(
        "pnpm test",
      );
      await expect(testPage.getByTestId("environment-setup-approve")).toBeDisabled();
      await expect(testPage.getByTestId("environment-setup-request-changes")).toBeVisible();
    } finally {
      await profile.cleanup();
    }
  });
});
