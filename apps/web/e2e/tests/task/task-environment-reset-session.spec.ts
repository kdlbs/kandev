import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import {
  bindReloadSecrets,
  captureReloadSurface,
  changeReloadInputs,
  cleanupReloadFixture,
  createNoRestoreProfile,
  newReloadFixture,
  startReloadTask,
} from "./task-environment-reload-helpers";

test.describe("Task environment reset from the reload warning", () => {
  test("warns about uncommitted files, then replaces the composer of the reset session", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture = newReloadFixture();
    try {
      await bindReloadSecrets(apiClient, seedData, "Reset session", fixture);
      const profile = await createNoRestoreProfile(apiClient, "Reset session", fixture);
      const task = await startReloadTask(apiClient, seedData, "Reset session", fixture, profile);
      fs.writeFileSync(path.join(task.workspacePath, "reset-draft.txt"), "uncommitted\n");
      await changeReloadInputs(apiClient, seedData, fixture);

      await openTaskSession(testPage, task.taskId);
      const fix = testPage.getByTestId("env-chat-warning-fix");
      await expect(fix).toHaveAttribute("data-fix", "reset", { timeout: 30_000 });
      await expect(testPage.getByTestId("env-chat-warning-reason")).toContainText(
        "then start a new session",
      );
      await fix.click();

      const dialog = testPage.getByRole("alertdialog");
      await expect(dialog.getByTestId("reset-env-uncommitted")).toContainText(
        "1 uncommitted file",
        { timeout: 30_000 },
      );
      // The task branch has no commits, so there is nothing to push.
      await expect(dialog.getByRole("checkbox", { name: /push the current branch/i })).toHaveCount(
        0,
      );
      await captureReloadSurface(testPage, "desktop/reset-dialog", "Names the uncommitted file.");
      await dialog.getByRole("checkbox", { name: /I understand/i }).click();
      await dialog.getByTestId("reset-env-confirm").click();
      await expect(dialog).toBeHidden({ timeout: 60_000 });

      const banner = testPage.getByTestId("environment-removed-banner");
      await expect(banner).toContainText("environment was reset", { timeout: 30_000 });
      await expect(testPage.getByTestId("env-chat-warning")).toHaveCount(0);
      await expect(
        new SessionPage(testPage).activeChat().locator(".tiptap.ProseMirror"),
      ).toHaveCount(0);
      await captureReloadSurface(testPage, "desktop/reset-session", "Banner replaces composer.");

      await banner.getByTestId("environment-removed-new-session").click();
      await expect(testPage.getByRole("dialog")).toBeVisible();
    } finally {
      await cleanupReloadFixture(apiClient, seedData, fixture);
    }
  });
});
