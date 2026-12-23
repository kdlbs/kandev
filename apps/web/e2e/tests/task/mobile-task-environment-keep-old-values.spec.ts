import { expect, test } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import { expectNoHorizontalOverflow } from "./task-environment-panel-helpers";
import {
  bindReloadSecrets,
  captureReloadSurface,
  changeReloadInputs,
  cleanupReloadFixture,
  expectTouchAction,
  newReloadFixture,
  startReloadTask,
} from "./task-environment-reload-helpers";

test.describe("Mobile keep old environment values", () => {
  test("keeps old values behind a touch-sized toolbar icon", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture = newReloadFixture();
    try {
      await bindReloadSecrets(apiClient, seedData, "Phone keep", fixture);
      const task = await startReloadTask(apiClient, seedData, "Phone keep", fixture);
      await changeReloadInputs(apiClient, seedData, fixture);

      await openTaskSession(testPage, task.taskId);
      const warning = testPage.getByTestId("env-chat-warning");
      const keep = warning.getByTestId("env-chat-warning-keep");
      await expect(keep).toBeVisible({ timeout: 30_000 });
      await expectTouchAction(keep, warning);
      await keep.tap();

      const chip = testPage.getByTestId("env-kept-chip");
      await expect(chip).toBeVisible();
      const box = await chip.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
      expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);
      await expectNoHorizontalOverflow(testPage);
      await captureReloadSurface(testPage, "phone/kept-icon", "Touch-sized toolbar icon.");

      await chip.tap();
      await expect(testPage.getByTestId("env-chat-warning-why")).toBeVisible({ timeout: 30_000 });
    } finally {
      await cleanupReloadFixture(apiClient, seedData, fixture);
    }
  });
});
