import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  assignSetupWorkflowAgent,
  openEnvironmentSetupProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";
import { assertPhoneControlFace, waitForAnimations } from "../../helpers/layout-assertions";

test.describe("Mobile agent proposal review", () => {
  test("keeps the setup dialog within the viewport with grouped agents and a fixed footer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Setup Dialog");
    let cleanupOtherAgent = async () => {};
    try {
      cleanupOtherAgent = await assignSetupWorkflowAgent(
        apiClient,
        seedData.workspaceId,
        seedData.agentProfileId,
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await testPage.getByTestId("environment-setup-start-with-agent").tap();
      const dialog = testPage.getByTestId("environment-setup-start-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByRole("button", { name: "Close" })).toBeVisible();
      await expect(dialog.getByRole("button", { name: "Cancel" })).toBeVisible();
      await waitForAnimations(testPage);
      const bounds = await dialog.boundingBox();
      expect(bounds).not.toBeNull();
      const viewportHeight = await testPage.evaluate(() => window.innerHeight);
      expect(bounds!.y).toBeGreaterThanOrEqual(0);
      expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(viewportHeight + 1);
      expect(bounds!.height).toBeGreaterThanOrEqual(viewportHeight * 0.8);
      const scrollArea = dialog.getByTestId("environment-setup-dialog-scroll-area");
      await expect(scrollArea).toBeVisible();
      await expect(
        dialog.locator("[data-testid='environment-setup-dialog-scroll-area']"),
      ).toHaveCount(1);
      await expect(dialog.locator(".overflow-y-auto")).toHaveCount(1);
      await expect(dialog.getByTestId("environment-setup-workspace-select")).toBeVisible();
      await expect(dialog.getByTestId("environment-setup-extra-instructions")).toHaveCount(0);
      await dialog.getByTestId("environment-setup-repository-select").tap();
      await testPage.getByTestId(`environment-setup-repository-${seedData.repositoryId}`).tap();
      await expect(dialog.getByTestId("environment-setup-selected-repository")).toHaveCount(1);
      await testPage.keyboard.press("Escape");
      await expect(
        testPage.getByTestId(`environment-setup-repository-${seedData.repositoryId}`),
      ).toBeHidden();
      await testPage.getByTestId("environment-setup-agent-select").tap();
      await expect(testPage.getByText("Used in your workflows", { exact: true })).toBeVisible();
      await expect(testPage.getByText("Other agents", { exact: true })).toBeVisible();
      const footer = dialog.getByTestId("settings-dialog-footer");
      await expect(footer).toBeVisible();
      const footerBounds = await footer.boundingBox();
      expect(footerBounds?.height).toBeGreaterThanOrEqual(44);
      expect(
        Math.abs(footerBounds!.y + footerBounds!.height - (bounds!.y + bounds!.height)),
      ).toBeLessThanOrEqual(1);
      const startButton = dialog.getByTestId("environment-setup-start-submit");
      expect((await startButton.boundingBox())?.height).toBeGreaterThanOrEqual(44);
      expect(
        (await dialog.getByTestId("environment-setup-more-options").boundingBox())?.height,
      ).toBeGreaterThanOrEqual(44);
      await assertPhoneControlFace(startButton, "Start setup");
      await assertPhoneControlFace(
        dialog.getByTestId("environment-setup-more-options"),
        "More options",
      );
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth + 1,
        ),
      ).toBe(true);
      fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
      await waitForAnimations(testPage);
      await testPage.screenshot({
        path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-07-dialog-phone.png"),
        fullPage: true,
      });
    } finally {
      await cleanupOtherAgent();
      await profile.cleanup();
    }
  });

  test("keeps primary approve and request changes reachable on phone", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Agent Proposal");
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
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      await expect(testPage.getByTestId("environment-setup-approve")).toBeDisabled();
      await expect(testPage.getByTestId("environment-setup-request-changes")).toBeVisible();
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth + 1,
        ),
      ).toBe(true);
    } finally {
      await profile.cleanup();
    }
  });
});
