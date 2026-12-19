import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { resizeColumnViaSplitview } from "../../helpers/dockview-resize";
import {
  cloneEmbeddedRepository,
  createEmbeddedRepositorySource,
  EMBEDDED_REPOSITORY_PATH,
  embeddedRepositoryRow,
  expectEmbeddedRepositoryTooltip,
  expectEmbeddedRepositoryVisible,
  expectEmbeddedRowContained,
  expectNoHorizontalOverflow,
  moveEmbeddedRepositoryOut,
  openEmbeddedRepositoryChanges,
  openEmbeddedRepositorySession,
  seedEmbeddedRepositoryTask,
  waitForEmbeddedRepositoryRemoved,
  waitForEmbeddedRepositorySession,
} from "./embedded-repository-helpers";

test.describe("Embedded repository in Changes", () => {
  // @covers AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1, AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2
  test("shows one named embedded repository leaf and clears it on removal", async ({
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
      await testPage.setViewportSize({ width: 1366, height: 900 });
      await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
      const task = await seedEmbeddedRepositoryTask({
        apiClient,
        seedData,
        backend,
        title: "Embedded repository desktop",
      });
      clonePath = cloneEmbeddedRepository(source.sourcePath, task.worktreePath, task.gitEnv);
      const session = await openEmbeddedRepositorySession(testPage, task.taskId, task.sessionId);
      await session.waitForDockviewReady();
      await openEmbeddedRepositoryChanges(session, "click");

      let row = await expectEmbeddedRepositoryVisible(session.changes);
      const width = await resizeColumnViaSplitview(testPage, "right", 180);
      expect(width).toBe(180);
      await expect
        .poll(async () => Math.round((await session.changes.boundingBox())?.width ?? 0))
        .toBe(180);

      row = await expectEmbeddedRepositoryVisible(session.changes);
      await expectEmbeddedRowContained(row, false);
      await expectNoHorizontalOverflow(row);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("desktop-tree", {
        caption: "Desktop Tree Changes shows one nested/ leaf for the embedded repository.",
      });

      const identity = row.locator(`button[title="${EMBEDDED_REPOSITORY_PATH}"]`).first();
      await identity.hover();
      await expectEmbeddedRepositoryTooltip(testPage);
      await prCapture.screenshot("desktop-help", {
        caption:
          "Desktop hover explanation identifies the attached repository and the inner-branch review path.",
      });
      await testPage.mouse.move(0, 0);
      await expect(testPage.getByRole("tooltip")).toHaveCount(0);

      const sectionToggle = session.changes.getByTestId("unstaged-files-section-collapse-toggle");
      await sectionToggle.click();
      await sectionToggle.click();
      await expect(sectionToggle).toBeFocused();
      for (let step = 0; step < 12; step += 1) {
        await testPage.keyboard.press("Tab");
        if (await identity.evaluate((element) => element === document.activeElement)) break;
      }
      await expect(identity).toBeFocused();
      await expectEmbeddedRepositoryTooltip(testPage);
      await testPage.keyboard.press("Escape");
      await expect(testPage.getByRole("tooltip")).toHaveCount(0);
      await expect(identity).toBeFocused();

      await apiClient.saveUserSettings({ changes_panel_layout: "flat" });
      await testPage.reload();
      await waitForEmbeddedRepositorySession(testPage, task.sessionId);
      await session.waitForDockviewReady();
      await openEmbeddedRepositoryChanges(session, "click");
      await resizeColumnViaSplitview(testPage, "right", 180);
      await expect
        .poll(async () => Math.round((await session.changes.boundingBox())?.width ?? 0))
        .toBe(180);

      row = await expectEmbeddedRepositoryVisible(session.changes);
      await expectEmbeddedRowContained(row, false);
      await expectNoHorizontalOverflow(row);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("desktop-list", {
        caption:
          "Desktop List Changes keeps the named embedded repository leaf and metadata apart.",
      });

      movedPath = moveEmbeddedRepositoryOut(clonePath, backend.tmpDir);
      clonePath = "";
      await waitForEmbeddedRepositoryRemoved(session.changes, task.worktreePath, task.gitEnv);
      await expect(embeddedRepositoryRow(session.changes)).toHaveCount(0);
      await expectNoHorizontalOverflow(testPage.locator("html"));
      await prCapture.screenshot("desktop-removed", {
        caption: "Moving the embedded clone out clears the Changes row and count completely.",
      });
    } finally {
      if (clonePath) fs.rmSync(clonePath, { recursive: true, force: true });
      if (movedPath) fs.rmSync(path.dirname(movedPath), { recursive: true, force: true });
      source.cleanup();
      if (initialLayout) await apiClient.saveUserSettings({ changes_panel_layout: initialLayout });
    }
  });
});
