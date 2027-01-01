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

async function openMobileTaskWithHostProfile(
  testPage: Parameters<typeof allowAgentSetupGatewayAccess>[0],
  apiClient: Parameters<typeof createHostSetupProfile>[0],
  height: number,
) {
  await testPage.setViewportSize({ width: MOBILE_WIDTH, height });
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
  const profileOption = testPage.getByRole("option", { name: /Mobile Task Host Setup/ }).first();
  await expect(profileOption).toBeVisible();
  await profileOption.tap();
  await expect(agentSelector).toContainText("Mobile Task Host Setup");
  return { dialog, agentSelector };
}

test.describe("task host setup on mobile", () => {
  test("keeps the matching host check pinned above the footer actions on a common phone", async ({
    testPage,
    prCapture,
    apiClient,
    backend,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const profile = await createHostSetupProfile(
      apiClient,
      `E2E Mobile Task Host Setup ${Date.now()}`,
    );
    try {
      const { dialog, agentSelector } = await openMobileTaskWithHostProfile(
        testPage,
        apiClient,
        844,
      );
      const setup = dialog.getByTestId("task-agent-host-setup");
      await expect(setup).toBeVisible();
      await expect(setup.getByTestId("task-agent-host-setup-message")).toContainText(
        /Claude is not signed in\.$/,
      );
      await expect(
        dialog.getByTestId("task-create-dialog-footer").getByTestId("task-agent-host-setup"),
      ).toBeInViewport({ ratio: 1 });
      await expect(
        dialog.getByTestId("task-create-form-body").getByTestId("task-agent-host-setup"),
      ).toHaveCount(0);
      const setupBox = await setup.boundingBox();
      const cancelBox = await dialog.getByTestId("submit-cancel").boundingBox();
      const startBox = await dialog.getByTestId("submit-start-agent").boundingBox();
      expect(setupBox!.y + setupBox!.height).toBeLessThanOrEqual(cancelBox!.y + 1);
      expect(Math.abs(startBox!.y - cancelBox!.y)).toBeLessThanOrEqual(2);
      const signIn = setup.getByTestId("host-setup-sign-in-claude-acp");
      await expect(signIn).toBeVisible();
      await expect(setup.getByRole("button", { name: /^Sign in: / })).toHaveCount(1);
      await expect(agentSelector).not.toContainText(/sign.?in/i);
      await prCapture.screenshot("mobile-start-task-sign-in");
      expect((await signIn.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      const start = dialog.getByTestId("submit-start-agent");
      await expect(start).toBeVisible();

      const probeResponse = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/agent-capabilities/claude-acp/probe") &&
          response.request().method() === "POST",
      );
      await signIn.tap();
      await testPage.getByTestId("agent-login-done").tap();
      expect((await probeResponse).ok()).toBe(true);
      await expect(setup).toHaveCount(0);
      await expect(agentSelector).toBeFocused();
      await prCapture.screenshot("mobile-start-task-ready");
      await expect(dialog.getByTestId("task-title-input")).toHaveValue("Mobile task setup draft");
      await expect(dialog.getByTestId("task-description-input")).toContainText(
        "Check sign-in without leaving this draft.",
      );
      await expect(start).toBeEnabled();
      await assertNoDocumentHorizontalOverflow(testPage, "task host setup on mobile");
    } finally {
      await profile.cleanup().catch(() => {});
      await backend.restart();
    }
  });

  test("shows the message above the footer actions on a tall phone", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const profile = await createHostSetupProfile(
      apiClient,
      `E2E Mobile Task Host Setup ${Date.now()}`,
    );
    try {
      const { dialog } = await openMobileTaskWithHostProfile(testPage, apiClient, 1100);
      const footer = dialog.getByTestId("task-create-dialog-footer");
      const setup = footer.getByTestId("task-agent-host-setup");
      await expect(setup).toBeVisible();
      await expect(
        dialog.getByTestId("task-create-form-body").getByTestId("task-agent-host-setup"),
      ).toHaveCount(0);
      await expect(setup.getByTestId("task-agent-host-setup-message")).toContainText(
        /Claude is not signed in\.$/,
      );
      const signIn = setup.getByTestId("host-setup-sign-in-claude-acp");
      expect((await signIn.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      const setupBox = await setup.boundingBox();
      const cancelBox = await dialog.getByTestId("submit-cancel").boundingBox();
      expect(setupBox).not.toBeNull();
      expect(cancelBox).not.toBeNull();
      expect(setupBox!.y + setupBox!.height).toBeLessThanOrEqual(cancelBox!.y + 1);
      await expect(dialog.getByTestId("submit-start-agent")).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "task host setup footer on mobile");
    } finally {
      await profile.cleanup().catch(() => {});
      await backend.restart();
    }
  });
});
