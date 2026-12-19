import { expect, test } from "../../fixtures/test-base";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { openTaskSession } from "../../helpers/session";
import {
  expectNoHorizontalOverflow,
  openPhoneEnvironmentPanel,
} from "./task-environment-panel-helpers";
import {
  bindReloadSecrets,
  captureReloadSurface,
  changeReloadInputs,
  cleanupReloadFixture,
  createNoRestoreProfile,
  expectTouchAction,
  newReloadFixture,
  refuseFirstReload,
  RELOAD_KEYS,
  startReloadTask,
} from "./task-environment-reload-helpers";

test.describe("Mobile task environment reload", () => {
  test("offers touch-sized reload, retries a refusal, and explains ineligible sessions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture = newReloadFixture();
    try {
      await bindReloadSecrets(apiClient, seedData, "Phone reload", fixture);
      const eligible = await startReloadTask(apiClient, seedData, "Phone reload", fixture);
      const noRestoreProfile = await createNoRestoreProfile(apiClient, "Phone reload", fixture);
      const ineligible = await startReloadTask(
        apiClient,
        seedData,
        "Phone reload no restore",
        fixture,
        noRestoreProfile,
      );
      await changeReloadInputs(apiClient, seedData, fixture);
      await refuseFirstReload(testPage, "conflict", RELOAD_KEYS.rotated);

      await openTaskSession(testPage, eligible.taskId);
      const chatReload = testPage.getByTestId("env-chat-warning-reload");
      await expect(chatReload).toBeVisible({ timeout: 30_000 });
      const warning = testPage.getByTestId("env-chat-warning");
      await expectTouchAction(chatReload, warning);
      await expectTouchAction(testPage.getByTestId("env-chat-warning-open"), warning);
      await expectNoHorizontalOverflow(testPage);
      await captureReloadSurface(testPage, "phone/chat", "Full-width reload and view actions.");

      const panel = await openPhoneEnvironmentPanel(testPage);
      const panelReload = panel.getByTestId("env-apply-notice-reload");
      await expect(panelReload).toBeVisible();
      await expectTouchAction(panelReload, panel.getByTestId("env-apply-notice"));
      await expectNoHorizontalOverflow(testPage);
      await captureReloadSurface(testPage, "phone/panel", "Apply notice offers reload.");

      await panelReload.tap();
      const failure = panel.getByTestId("env-reload-failure");
      await expect(failure).toHaveAttribute("data-code", "conflict");
      await expect(failure).toContainText(RELOAD_KEYS.rotated);
      await expect(panelReload).toBeEnabled();
      await expectNoHorizontalOverflow(testPage);
      await captureReloadSurface(testPage, "phone/failure", "Localized conflict with retry.");

      await panelReload.tap();
      await expect(panel.getByTestId("env-apply-notice")).toBeHidden({ timeout: 90_000 });
      await switchMobileTaskView(testPage, "Chat");
      await expect(testPage.getByTestId("env-chat-warning")).toBeHidden();

      await openTaskSession(testPage, ineligible.taskId);
      await expect(testPage.getByTestId("env-chat-warning")).toBeVisible({ timeout: 30_000 });
      await expect(testPage.getByTestId("env-chat-warning-reload")).toHaveCount(0);
      const ineligiblePanel = await openPhoneEnvironmentPanel(testPage);
      await expect(
        ineligiblePanel.getByTestId("env-apply-notice-reload-unavailable"),
      ).toContainText("can't restore its conversation");
      await expect(ineligiblePanel.getByTestId("env-apply-notice-reload")).toHaveCount(0);
      await expectNoHorizontalOverflow(testPage);
      await captureReloadSurface(testPage, "phone/unavailable", "Reason line without an action.");
    } finally {
      await cleanupReloadFixture(apiClient, seedData, fixture);
    }
  });
});
