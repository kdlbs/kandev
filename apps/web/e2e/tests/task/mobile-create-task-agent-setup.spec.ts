import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import {
  allowAgentSetupGatewayAccess,
  installHostSetupReadinessRoutes,
} from "../settings/agent-setup-readiness-helpers";
import { createHostSetupProfile } from "./task-host-setup-profile";

useRegularMode();

const MOBILE_WIDTH = 390;

test.describe("task host setup on mobile", () => {
  test("shows the matching host check as a touch-safe task action", async ({
    testPage,
    prCapture,
    apiClient,
    backend,
  }) => {
    await testPage.setViewportSize({ width: MOBILE_WIDTH, height: 844 });
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const profile = await createHostSetupProfile(
      apiClient,
      `E2E Mobile Task Host Setup ${Date.now()}`,
    );
    try {
      await installHostSetupReadinessRoutes(testPage);
      const mobile = new MobileKanbanPage(testPage);
      await mobile.goto();
      await mobile.mobileFab.tap();

      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await dialog.getByTestId("task-title-input").fill("Mobile task setup draft");
      await dialog
        .getByTestId("task-description-input")
        .fill("Check sign-in without leaving this draft.");

      const agentSelector = dialog.getByTestId("agent-profile-selector");
      await agentSelector.tap();
      const profileOption = testPage
        .getByRole("option", { name: new RegExp(profile.name) })
        .first();
      await expect(profileOption).toBeVisible();
      await profileOption.tap();
      await expect(agentSelector).toContainText(profile.name);

      const setup = dialog.getByTestId("task-agent-host-setup");
      const status = setup.getByTestId("host-setup-status-claude-acp");
      const check = setup.getByTestId("host-setup-check-claude-acp");
      await expect(setup).toBeVisible();
      await expect(status).toContainText("Sign-in needed on Kandev server");
      await prCapture.screenshot("mobile-start-task-sign-in");
      const bounds = await check.boundingBox();
      expect(bounds).not.toBeNull();
      expect(bounds!.height).toBeGreaterThanOrEqual(44);

      const probeResponse = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/agent-capabilities/claude-acp/probe") &&
          response.request().method() === "POST",
      );
      await setup.getByTestId("host-setup-sign-in-claude-acp").tap();
      await testPage.getByTestId("agent-login-done").tap();
      expect((await probeResponse).ok()).toBe(true);
      await expect(setup).toHaveCount(0);
      await expect(agentSelector).toBeFocused();
      await prCapture.screenshot("mobile-start-task-ready");
      await expect(dialog.getByTestId("task-title-input")).toHaveValue("Mobile task setup draft");
      await expect(dialog.getByTestId("task-description-input")).toContainText(
        "Check sign-in without leaving this draft.",
      );
      await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled();
      await assertNoDocumentHorizontalOverflow(testPage, "task host setup on mobile");
    } finally {
      await profile.cleanup().catch(() => {});
      await backend.restart();
    }
  });
});
