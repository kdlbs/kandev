import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import {
  cloneEmbeddedRepository,
  createEmbeddedRepositorySource,
  expectEmbeddedRepositoryMenu,
  expectEmbeddedRepositoryVisible,
  expectEmbeddedRowContained,
  expectNoHorizontalOverflow,
  expandEmbeddedRepositorySection,
  moveEmbeddedRepositoryOut,
  openEmbeddedRepositoryMenu,
  openEmbeddedRepositorySession,
  seedEmbeddedRepositoryTask,
  waitForEmbeddedRepositoryRemoved,
  waitForEmbeddedRepositorySession,
} from "./embedded-repository-helpers";

test.describe("Mobile embedded repository", () => {
  // @covers AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1, AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2
  test("shows tree and list rows with menu help and clears on removal", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const initialLayout = (await apiClient.getUserSettings()).settings.changes_panel_layout;
    const source = createEmbeddedRepositorySource(backend.tmpDir);
    let clonePath = "";
    let movedPath = "";

    try {
      await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
      const task = await seedEmbeddedRepositoryTask({
        apiClient,
        seedData,
        backend,
        title: "Embedded repository mobile",
      });
      clonePath = cloneEmbeddedRepository(source.sourcePath, task.worktreePath, task.gitEnv);
      await openEmbeddedRepositorySession(testPage, task.taskId, task.sessionId);

      await switchMobileTaskView(testPage, /Changes$/);
      const panel = testPage.getByTestId("mobile-changes-panel");
      await expect(panel).toBeVisible({ timeout: 15_000 });
      await expandEmbeddedRepositorySection(panel, "tap");
      let row = await expectEmbeddedRepositoryVisible(panel);
      await expectEmbeddedRowContained(row, true);
      await expectNoHorizontalOverflow(row);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("phone-tree", {
        caption: "Phone Tree Changes shows the embedded repository leaf with its identity cue.",
      });

      const { trigger, menu } = await openEmbeddedRepositoryMenu(testPage, row, "tap");
      await expectEmbeddedRepositoryMenu(testPage, menu);
      await prCapture.screenshot("phone-help", {
        caption: "Phone action menu repeats the full path and embedded repository guidance.",
      });
      await testPage.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      await expect(trigger).toBeFocused();

      await apiClient.saveUserSettings({ changes_panel_layout: "flat" });
      await testPage.reload();
      await waitForEmbeddedRepositorySession(testPage, task.sessionId);
      await switchMobileTaskView(testPage, /Changes$/);
      const listPanel = testPage.getByTestId("mobile-changes-panel");
      await expect(listPanel).toBeVisible({ timeout: 15_000 });
      await expandEmbeddedRepositorySection(listPanel, "tap");
      row = await expectEmbeddedRepositoryVisible(listPanel);
      await expectEmbeddedRowContained(row, true);
      await expectNoHorizontalOverflow(row);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("phone-list", {
        caption: "Phone List Changes keeps the embedded repository leaf and actions contained.",
      });

      movedPath = moveEmbeddedRepositoryOut(clonePath, backend.tmpDir);
      clonePath = "";
      await waitForEmbeddedRepositoryRemoved(listPanel, task.worktreePath, task.gitEnv);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("phone-removed", {
        caption: "Phone Changes clears the embedded repository row and count after removal.",
      });
    } finally {
      if (clonePath) fs.rmSync(clonePath, { recursive: true, force: true });
      if (movedPath) fs.rmSync(path.dirname(movedPath), { recursive: true, force: true });
      source.cleanup();
      if (initialLayout) await apiClient.saveUserSettings({ changes_panel_layout: initialLayout });
    }
  });
});
