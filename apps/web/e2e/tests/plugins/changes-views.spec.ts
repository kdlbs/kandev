import { test, expect } from "../../fixtures/test-base";
import { installFixturePlugin } from "../../helpers/plugin-fixture";
import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { fileDiffTab } from "../git/diff-update-helpers";
import {
  openMobileChangesPanel,
  openDesktopChangesPanel,
} from "../git/changes-file-filter-helpers";
import {
  cleanupReview,
  capture,
  runningReview,
  expectLayerGroups,
  UI_FILE,
  TEST_FILE,
  DOC_FILE,
} from "./changes-views-helpers";

useWorkbenchMode(test);
test.afterEach(cleanupReview);

// @covers AC-PLUGINS-CHANGES-VIEWS-001.2 AC-PLUGINS-CHANGES-VIEWS-001.3 AC-PLUGINS-CHANGES-VIEWS-001.4 AC-PLUGINS-CHANGES-VIEWS-001.5 AC-PLUGINS-CHANGES-VIEWS-001.6
test("working file views retain live session, diff, and exact staged targets", async ({
  testPage: page,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120000);
  const { session, git, finish, url } = await runningReview(page, { apiClient, seedData, backend });
  const panel = session.changes;
  const trigger = panel.getByTestId("changes-view-trigger");
  const menu = page.getByTestId("changes-view-options");
  await openDesktopChangesPanel(session, UI_FILE);
  await expect(trigger).toHaveCount(0);
  await installFixturePlugin(page);
  await page.goto(url);
  await session.waitForLoad();
  await openDesktopChangesPanel(session, UI_FILE);
  await expect(trigger).toHaveText("Default");
  expect((await trigger.boundingBox())!.height).toBe(28);
  await capture(page, "desktop-default");
  const alpha = session.changesFileRow(UI_FILE);
  const scrollOwner = await panel.getByTestId("changes-panel-scroll-owner").elementHandle();
  await alpha.click();
  await expect(alpha).toHaveAttribute("data-active", "true");
  const diff = fileDiffTab(page, "alpha.ts");
  await expect(diff).toBeVisible();
  await trigger.press("Enter");
  await expect(menu).toContainText("kandev-plugin-e2e");
  await capture(page, "desktop-menu");
  await page.keyboard.press("Home");
  await expect(menu.getByRole("menuitemradio", { name: "Default" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(menu.getByRole("menuitemradio", { name: /By layer/ })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(trigger).toBeFocused();
  await expectLayerGroups(panel);
  await expect(diff).toBeVisible();
  expect(await scrollOwner?.evaluate((owner) => owner.isConnected)).toBe(true);
  await expect(page.getByRole("button", { name: "Collapse " + UI_FILE })).toBeVisible();
  await capture(page, "desktop-grouped");
  git.modifyFile(DOC_FILE, "First line\nSecond line\n");
  await expect(session.changesFileRow(DOC_FILE)).toContainText("+2", { timeout: 15000 });
  await session.clickSessionChatTab();
  await finish();
  await page.reload();
  await session.waitForLoad();
  await openDesktopChangesPanel(session, UI_FILE);
  await expectLayerGroups(panel);
  await panel.getByRole("button", { name: "Search files", exact: true }).click();
  const search = panel.getByPlaceholder("Search files...");
  await search.fill("alpha");
  await expect(session.changesFileRow(DOC_FILE)).toHaveCount(0);
  const choose = async (name: string | RegExp) => {
    await trigger.click();
    await expect(menu).toBeVisible();
    await menu.getByRole("menuitemradio", { name }).click();
    await expect(menu).toBeHidden();
  };
  await choose("Default");
  await expect(trigger).toHaveText("Default");
  await expect(search).toHaveValue("alpha");
  await choose(/By layer/);
  await search.fill("no-results");
  await expect(panel.getByText('No files match "no-results"')).toBeVisible();
  await expect(trigger).toHaveText("By layer");
  await expect(panel.getByRole("heading", { level: 4 })).toHaveCount(0);
  await panel.getByRole("button", { name: "Close search" }).click();
  await expectLayerGroups(panel);
  await alpha.click({ modifiers: ["ControlOrMeta"] });
  await session.changesFileRow(TEST_FILE).click({ modifiers: ["Shift"] });
  await expect(session.changesSelectedRows()).toHaveCount(2);
  await choose("Default");
  await expect(session.changesSelectedRows()).toHaveCount(2);
  await choose(/By layer/);
  await expect(session.changesSelectedRows()).toHaveCount(2);
  await session.changesBulkStageButton().click();
  await expect
    .poll(() => git.exec("git diff --cached --name-only").trim().split("\n"))
    .toEqual([UI_FILE, TEST_FILE]);
  await expect(
    panel.getByTestId("staged-files-section").locator("[data-changes-file]"),
  ).toHaveCount(2);
  git.createFile("tests/new.test.ts", "new file");
  await expect(session.changesFileRow("tests/new.test.ts")).toBeVisible();
  await choose(/Incomplete view/);
  const restore = panel.getByRole("button", { name: "Restore default" });
  await expect(restore).toBeVisible();
  await expect(session.changesFileRow(DOC_FILE)).toBeVisible();
  await capture(page, "desktop-fallback");
  await restore.press("Enter");
  await expect(trigger).toBeFocused();
  await expect(restore).toHaveCount(0);
  await page.reload();
  await session.waitForLoad();
  await openDesktopChangesPanel(session, UI_FILE);
  await expect(trigger).toHaveText("Default");
  await expect(restore).toHaveCount(0);
  await capture(page, "desktop-restored");
  await page.setViewportSize({ width: 650, height: 750 });
  await openMobileChangesPanel(page);
  const narrowTrigger = page
    .getByTestId("mobile-changes-panel")
    .getByTestId("changes-view-trigger");
  await expect(narrowTrigger).toBeVisible();
  expect((await narrowTrigger.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await narrowTrigger.click();
  await expect(menu.getByRole("button", { name: /By layer/ })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(narrowTrigger).toBeFocused();
});
