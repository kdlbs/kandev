import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { installFixturePlugin } from "../../helpers/plugin-fixture";
import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { openMobileChangesPanel } from "../git/changes-file-filter-helpers";
import {
  cleanupReview,
  capture,
  runningReview,
  expectLayerGroups,
  UI_FILE,
  DOC_FILE,
} from "./changes-views-helpers";

useWorkbenchMode(test);
test.afterEach(cleanupReview);

async function expectTarget(control: Locator) {
  await expect(control).toBeInViewport({ ratio: 1 });
  const box = await control.boundingBox();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
}

// @covers AC-PLUGINS-CHANGES-VIEWS-001.2 AC-PLUGINS-CHANGES-VIEWS-001.3 AC-PLUGINS-CHANGES-VIEWS-001.4 AC-PLUGINS-CHANGES-VIEWS-001.5 AC-PLUGINS-CHANGES-VIEWS-001.6
test("touch picker retains a running task and restores working files after a bad view", async ({
  testPage: page,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120000);
  await installFixturePlugin(page);
  const { session, git, finish } = await runningReview(page, { apiClient, seedData, backend });
  const panel = page.getByTestId("mobile-changes-panel");
  const trigger = panel.getByTestId("changes-view-trigger");
  const options = page.getByTestId("changes-view-options");
  const drawer = options.locator("xpath=ancestor::*[@data-slot='drawer-content'][1]");
  const layers = options.getByRole("button", { name: /By layer/ });
  const broken = options.getByRole("button", { name: /Incomplete view/ });
  const row = (path: string) => panel.locator('[data-changes-file="' + path + '"]');
  const open = async () => {
    await trigger.tap();
    await expect(drawer).toHaveAttribute("data-state", "open");
    await waitForFiniteAnimations(drawer);
  };
  await openMobileChangesPanel(page);
  await expect(trigger).toHaveText("Default");
  await expect(row(UI_FILE)).toBeVisible();
  await expectTarget(trigger);
  await capture(page, "phone-default");
  await open();
  await expectTarget(layers);
  await expectTarget(broken);
  await expect(layers).toContainText("kandev-plugin-e2e");
  await expect(options.getByRole("button", { name: "Default" })).toHaveAttribute(
    "aria-current",
    "true",
  );
  expect(await options.evaluate((element) => getComputedStyle(element).overflowY)).toBe("auto");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
  await capture(page, "phone-picker");
  const close = drawer.getByRole("button", { name: "Close", exact: true });
  await expectTarget(close);
  await expect(close).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(options.getByRole("button", { name: "Default" })).toBeFocused();
  await close.tap();
  await expect(options).toBeHidden();
  await expect(trigger).toBeFocused();
  await open();
  await layers.tap();
  await expect(options).toBeHidden();
  await expect(trigger).toBeFocused();
  await expectLayerGroups(panel);
  await capture(page, "phone-grouped");
  await row(UI_FILE).tap();
  const diff = page.getByTestId("mobile-diff-sheet");
  await expect(diff).toContainText("alpha.ts");
  await diff.getByTestId("mobile-diff-sheet-close").tap();
  await expect(diff).toBeHidden();
  await switchMobileTaskView(page, "Chat");
  await finish();
  await page.reload();
  await session.waitForLoad();
  await openMobileChangesPanel(page);
  await expectLayerGroups(panel);
  await panel.getByRole("button", { name: "Search files", exact: true }).tap();
  await panel.getByPlaceholder("Search files...").fill("alpha");
  await expect(row(DOC_FILE)).toHaveCount(0);
  await panel.getByRole("button", { name: "Close search" }).tap();
  await expectLayerGroups(panel);
  git.createFile("tests/new.test.ts", "new file");
  await expect(row("tests/new.test.ts")).toBeVisible();
  await open();
  await expect(layers).toHaveAttribute("aria-current", "true");
  await broken.tap();
  await expect(options).toBeHidden();
  const restore = panel.getByRole("button", { name: "Restore default" });
  await expectTarget(restore);
  await expect(row(DOC_FILE)).toBeVisible();
  await capture(page, "phone-fallback");
  await restore.tap();
  await expect(restore).toHaveCount(0);
  await page.reload();
  await session.waitForLoad();
  await openMobileChangesPanel(page);
  await expect(trigger).toHaveText("Default");
  await expect(restore).toHaveCount(0);
  await expect(row(DOC_FILE)).toBeVisible();
  await capture(page, "phone-restored");
  await page.setViewportSize({ width: 568, height: 320 });
  await open();
  await expectTarget(broken);
  await page.keyboard.press("Escape");
  await expect(options).toBeHidden();
  await expect(trigger).toBeFocused();
});
