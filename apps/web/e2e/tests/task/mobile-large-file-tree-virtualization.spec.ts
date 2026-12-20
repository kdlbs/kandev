import { openMobileTaskViews, switchMobileTaskView } from "../../helpers/mobile-task-views";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { dwell } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  LARGE_FILE_TREE_COUNT,
  LARGE_FILE_TREE_DEEP_FILE,
  LARGE_FILE_TREE_DEEP_FOLDER,
  LARGE_FILE_TREE_FOLDER,
  LARGE_FILE_TREE_NESTED_FOLDER,
  expectContiguousVisibleFileTreeRows,
  expectVisibleFileTreePaths,
  largeFileTreePath,
  scrollToLastLargeFile,
  setupLargeFileTreeTask,
  visibleFileTreePaths,
  waitForFileTreeLayoutSettle,
} from "./large-file-tree-virtualization-helpers";

test.describe("Mobile large file tree virtualization", () => {
  // @covers AC-UI-MOBILE-TASK-LAYOUT-002.3
  test("keeps the row window bounded and preserves touch actions", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const session = await setupLargeFileTreeTask({
      testPage,
      apiClient,
      seedData,
      backend,
      title: "Mobile large file tree virtualization",
    });

    await testPage.setViewportSize({ width: 393, height: 851 });
    await switchMobileTaskView(testPage, "Files");
    const folder = session.fileTreeNode(LARGE_FILE_TREE_FOLDER);
    const viewport = session.fileTreeScrollViewport();
    const toolbar = testPage.getByTestId("file-browser-toolbar");
    await expect(folder).toBeVisible({ timeout: 15_000 });
    await expect(viewport).toBeVisible({ timeout: 15_000 });
    await waitForFileTreeLayoutSettle(testPage);
    await expectContiguousVisibleFileTreeRows(viewport);
    const collapsedPaths = await visibleFileTreePaths(viewport);

    await switchMobileTaskView(testPage, "Chat");
    await expect(viewport).toBeHidden();
    await switchMobileTaskView(testPage, "Files");
    await expect(folder).toBeVisible({ timeout: 15_000 });
    await waitForFileTreeLayoutSettle(testPage);
    await expectContiguousVisibleFileTreeRows(viewport);
    await expectVisibleFileTreePaths(viewport, collapsedPaths);

    await folder.tap();
    await expect(session.fileTreeNode(largeFileTreePath(0))).toBeVisible({ timeout: 15_000 });
    const nestedFolder = session.fileTreeNode(LARGE_FILE_TREE_NESTED_FOLDER);
    await expect(nestedFolder).toBeVisible();
    await nestedFolder.tap();
    const deepFolder = session.fileTreeNode(LARGE_FILE_TREE_DEEP_FOLDER);
    await expect(deepFolder).toBeVisible();
    await deepFolder.tap();
    const deepFile = session.fileTreeNode(LARGE_FILE_TREE_DEEP_FILE);
    await expect(deepFile).toBeVisible();
    await expectContiguousVisibleFileTreeRows(viewport);
    await expect
      .poll(() => session.visibleFileTreeNodes().count(), { timeout: 5_000 })
      .toBeLessThan(80);

    const directoryPaths = [
      LARGE_FILE_TREE_FOLDER,
      LARGE_FILE_TREE_NESTED_FOLDER,
      LARGE_FILE_TREE_DEEP_FOLDER,
    ];
    const directoryRows = [folder, nestedFolder, deepFolder];
    for (const width of [393, 669]) {
      await testPage.setViewportSize({ width, height: 851 });
      await waitForFileTreeLayoutSettle(testPage);
      await expect(toolbar).toHaveCSS("padding-left", "8px");
      await expect(toolbar).toHaveCSS("padding-right", "8px");
      const viewportBox = (await viewport.boundingBox())!;
      for (const [index, row] of directoryRows.entries()) {
        const rowBox = (await row.boundingBox())!;
        const menu = session.fileTreeNodeActions(directoryPaths[index]!);
        const menuBox = (await menu.boundingBox())!;
        expect(rowBox.height).toBe(44);
        expect(menuBox.width).toBeGreaterThanOrEqual(44);
        expect(menuBox.height).toBeGreaterThanOrEqual(44);
        expect(
          Math.abs(menuBox.x + menuBox.width - (viewportBox.x + viewportBox.width - 8)),
        ).toBeLessThanOrEqual(1);
      }
      await expect(deepFile).toHaveCSS("padding-left", "40px");
      expect((await deepFile.boundingBox())!.height).toBe(44);
      await expectContiguousVisibleFileTreeRows(viewport);
      await assertNoDocumentHorizontalOverflow(testPage, `mobile file tree at ${width}px`);
      await prCapture.screenshot(`mobile-files-${width}`, {
        caption: `Nested phone Files tree at ${width}px with aligned 44px rows and menu targets.`,
      });
    }

    const firstActions = session.fileTreeNodeActions(largeFileTreePath(0));
    await expect(firstActions).toBeVisible();
    const firstActionsBox = await firstActions.boundingBox();
    expect(firstActionsBox).not.toBeNull();
    expect(firstActionsBox!.width).toBeGreaterThanOrEqual(44);
    expect(firstActionsBox!.height).toBeGreaterThanOrEqual(44);

    await scrollToLastLargeFile(
      session.fileTreeNode(largeFileTreePath(LARGE_FILE_TREE_COUNT - 1)),
      viewport,
    );

    const lastFile = largeFileTreePath(LARGE_FILE_TREE_COUNT - 1);
    await expect(session.fileTreeNode(lastFile)).toBeVisible({ timeout: 15_000 });
    const lastActions = session.fileTreeNodeActions(lastFile);
    await expect(lastActions).toBeVisible();
    const lastActionsBox = await lastActions.boundingBox();
    expect(lastActionsBox).not.toBeNull();
    expect(lastActionsBox!.width).toBeGreaterThanOrEqual(44);
    expect(lastActionsBox!.height).toBeGreaterThanOrEqual(44);
    await expectContiguousVisibleFileTreeRows(viewport);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile large file tree");

    const selectedBeforeMenu = await session
      .fileTreeSelectedNodes()
      .evaluateAll((nodes) => nodes.map((node) => (node as HTMLElement).dataset.path));
    const lastFileMenu = session.fileTreeTouchMenu();
    for (const width of [393, 360, 320, 669]) {
      await testPage.setViewportSize({ width, height: 851 });
      await waitForFileTreeLayoutSettle(testPage);
      await scrollToLastLargeFile(session.fileTreeNode(lastFile), viewport);
      await lastActions.tap();
      await expect(lastFileMenu).toBeVisible();
      await expect(lastFileMenu.getByRole("menuitem", { name: "Copy path" })).toBeVisible();
      await expect(session.fileTreeTouchAddToChatContextItem()).toBeVisible();
      if (width === 393 || width === 320) {
        await waitForFiniteAnimations(lastFileMenu);
        await prCapture.screenshot(`mobile-files-last-menu-${width}`, {
          caption: `Final file action menu remains open after a center touch at ${width}px.`,
        });
      }
      await dwell(
        testPage,
        1_200,
        "negative-assertion",
        "No event reports a late action from the original touch; observe the menu for the reviewer-reported window.",
      );
      await expect(lastFileMenu).toBeVisible();
      await expect(testPage.getByTestId("mobile-file-viewer-panel")).toBeHidden();
      expect(
        await session
          .fileTreeSelectedNodes()
          .evaluateAll((nodes) => nodes.map((node) => (node as HTMLElement).dataset.path)),
      ).toEqual(selectedBeforeMenu);
      await testPage.keyboard.press("Escape");
      await expect(lastFileMenu).not.toBeVisible();
    }

    await scrollToLastLargeFile(session.fileTreeNode(lastFile), viewport);
    const viewsSheet = await openMobileTaskViews(testPage);
    await testPage.keyboard.press("Escape");
    await expect(viewsSheet).toBeHidden();
    await expect(testPage.getByTestId("mobile-task-views-trigger")).toBeFocused();
    let actionReachedByTab = false;
    let lastTabStop = "none";
    for (let tab = 0; tab < 80; tab += 1) {
      await testPage.keyboard.press("Tab");
      lastTabStop = await testPage.evaluate(() => {
        const active = document.activeElement;
        if (!(active instanceof HTMLElement)) return "none";
        return [active.tagName.toLowerCase(), active.dataset.testid, active.dataset.path]
          .filter(Boolean)
          .join(" ");
      });
      if (lastTabStop === `button file-tree-node-actions ${lastFile}`) {
        actionReachedByTab = true;
        break;
      }
    }
    expect(actionReachedByTab, `last Tab stop was ${lastTabStop}`).toBe(true);
    await expect(lastActions).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(lastFileMenu).toBeVisible();
    await expect(lastFileMenu.getByRole("menuitem", { name: "Copy path" })).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(lastFileMenu).not.toBeVisible();
    await expect(lastActions).toBeFocused();
    await testPage.keyboard.press("Space");
    await expect(lastFileMenu).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(lastFileMenu).not.toBeVisible();

    for (const width of [767, 393]) {
      await testPage.setViewportSize({ width, height: 851 });
      await waitForFileTreeLayoutSettle(testPage);
      await scrollToLastLargeFile(session.fileTreeNode(lastFile), viewport);
      await expect(session.fileTreeNode(lastFile)).toBeVisible();
      await expectContiguousVisibleFileTreeRows(viewport);
      expect(
        await session
          .fileTreeSelectedNodes()
          .evaluateAll((nodes) => nodes.map((node) => (node as HTMLElement).dataset.path)),
      ).toEqual(selectedBeforeMenu);
    }
    await prCapture.screenshot("mobile-files-last-path", {
      caption: "Phone Files tree keeps the final file and its menu target after resize and scroll.",
    });

    await switchMobileTaskView(testPage, "Chat");
    await expect(session.chatContextFile(lastFile)).toHaveCount(0);
    await switchMobileTaskView(testPage, "Files");
    await testPage.setViewportSize({ width: 393, height: 851 });
    await waitForFileTreeLayoutSettle(testPage);
    await scrollToLastLargeFile(session.fileTreeNode(lastFile), viewport);
    await lastActions.tap();
    await expect(lastFileMenu).toBeVisible();
    await session.fileTreeTouchAddToChatContextItem().tap();
    await expect(lastFileMenu).not.toBeVisible();
    await switchMobileTaskView(testPage, "Chat");
    await expect(session.chatContextFile(lastFile)).toHaveCount(1);

    await switchMobileTaskView(testPage, "Files");
    await session.fileTreeNode(lastFile).tap();
    const viewer = testPage.getByTestId("mobile-file-viewer-panel");
    await expect(viewer).toBeVisible({ timeout: 15_000 });
    await expect(viewer).toContainText(lastFile);
  });
});
