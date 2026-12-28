import { expect, test } from "../../fixtures/test-base";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { openMobileChangesPanel } from "./changes-file-filter-helpers";
import {
  seedIgnoredFilesTask,
  writeIgnoredImageDuringTurn,
} from "./ignored-files-visibility-helpers";

const SHOW_IGNORED = "Show ignored files";
const MIN_TOUCH_TARGET = 44;

test.describe("Mobile ignored files visibility", () => {
  test.afterEach(async ({ apiClient }) => {
    await apiClient.saveUserSettings({
      changes_panel_show_ignored: false,
      files_panel_show_ignored: true,
    });
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-001.5, 001.6, 002.1, 004.1
  test("turns ignored files on from the phone settings sheet", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const { session, git } = await seedIgnoredFilesTask(
      testPage,
      { apiClient, seedData, backend },
      "Ignored files phone",
    );
    await openMobileChangesPanel(testPage);
    const changes = testPage.getByTestId("mobile-changes-panel");
    // Below the overflow width the one settings menu also carries Diff.
    const viewport = testPage.viewportSize()!;
    await testPage.setViewportSize({ width: 320, height: viewport.height });
    const settings = changes.getByTestId("changes-view-settings");
    const box = await settings.boundingBox();
    expect(box!.width).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET);
    expect(box!.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET);
    await settings.tap();
    const choice = testPage.getByRole("menuitemcheckbox", { name: SHOW_IGNORED });
    await expect(testPage.getByRole("menuitem", { name: "Diff" })).toBeVisible();
    await prCapture.screenshot("ignored-files-phone-sheet", { caption: "Phone settings sheet" });
    await choice.tap();
    await expect(choice).toHaveAttribute("aria-checked", "true");
    await testPage.keyboard.press("Escape");
    await expect(choice).toBeHidden();
    await testPage.setViewportSize(viewport);

    await switchMobileTaskView(testPage, /Chat$/);
    await writeIgnoredImageDuringTurn(session, git, backend.tmpDir, (script) =>
      session.sendMessageViaButton(script),
    );

    await openMobileChangesPanel(testPage);
    const folder = changes.getByTestId("ignored-dir-.e2e-shots");
    await expect(folder).toBeVisible({ timeout: 20_000 });
    await folder.tap();
    await expect(changes.getByTestId("ignored-file-.e2e-shots-mockup.png")).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("ignored-files-phone-changes", { caption: "Phone Changes" });

    await switchMobileTaskView(testPage, "Files");
    await testPage.getByTestId("files-workspace-actions").tap();
    await expect(testPage.getByRole("menuitemcheckbox", { name: SHOW_IGNORED })).toBeVisible();
    await expect(testPage.getByRole("menuitem", { name: "Open workspace folder" })).toBeVisible();
    await prCapture.screenshot("ignored-files-phone-files-sheet", {
      caption: "Phone Files settings sheet",
    });
  });
});
