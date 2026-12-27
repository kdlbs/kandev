import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import type { Locator, Page, TestInfo } from "@playwright/test";
import { expect, test } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  openInstallDialog,
  PACKAGE_PATH,
  PLUGIN_ID,
  uninstallPluginFixture,
  uploadPackage,
} from "../tests/plugins/plugin-test-helpers";
import { assertNoDocumentHorizontalOverflow, requireBox } from "./layout-assertions";

const repository = "kdlbs/kandev-plugin-template";
const nextVersion = "1.1.0";
const hostChangelogPrefix = "host-changelog-";
const hostChangelogSelector = `[data-testid^="${hostChangelogPrefix}"]`;
const desktopWidth = 1280;
const phoneWidth = 390;

type PickerSurface = "desktop" | "phone";

function buildPluginUpdate(dir: string) {
  mkdirSync(dir, { recursive: true });
  execFileSync("tar", ["-xzf", PACKAGE_PATH, "-C", dir]);
  const manifest = join(dir, "manifest.yaml");
  const original = readFileSync(manifest, "utf8");
  const updated = original.replace(/^version: (?:"1\.0\.0"|1\.0\.0)$/m, `version: ${nextVersion}`);
  expect(updated).not.toBe(original);
  writeFileSync(manifest, updated);
  const digest = createHash("sha256").update(readFileSync(manifest)).digest("hex");
  const checksums = join(dir, "checksums.txt");
  writeFileSync(
    checksums,
    readFileSync(checksums, "utf8").replace(/^[a-f0-9]{64}(?= {2}manifest\.yaml$)/m, digest),
  );
  const archive = join(dir, `${PLUGIN_ID}-${nextVersion}.tar.gz`);
  execFileSync("tar", [
    "-czf",
    archive,
    "-C",
    dir,
    "manifest.yaml",
    "server",
    "ui",
    "checksums.txt",
  ]);
  return archive;
}

function composeFixtureReleases(dir: string) {
  mkdirSync(join(dir, ".changelog"), { recursive: true });
  const git = (...args: string[]) => execFileSync("git", args, { cwd: dir, stdio: "pipe" });
  git("init", "-b", "main");
  git("config", "user.name", "Fixture Author");
  git("config", "user.email", "fixture@example.com");
  git("commit", "--allow-empty", "-m", "chore: initial");
  const release = (pr: number, version: string, category: string, summary: string) => {
    writeFileSync(
      join(dir, ".changelog", `pr-${pr}.json`),
      JSON.stringify({ schemaVersion: 2, summary, category }),
    );
    git("add", ".");
    git("commit", "-m", `feat: fixture (#${pr})`);
    git("tag", `v${version}`);
  };
  release(9, "1.0.0", "warning", "Large previews may take longer.");
  release(10, nextVersion, "breaking", "Open Settings to migrate saved diagrams.");
  const root = resolve(__dirname, "../../../..");
  const result = execFileSync(
    process.execPath,
    [
      join(root, "scripts/release/pr-changelog.mjs"),
      "plugin",
      PLUGIN_ID,
      repository,
      `v${nextVersion}`,
    ],
    { cwd: dir, encoding: "utf8" },
  );
  return JSON.parse(result).releases;
}

function writeEvidence(info: TestInfo, filename: string, data: unknown) {
  writeFileSync(info.outputPath(filename), `${JSON.stringify(data, null, 2)}\n`);
}

function pickerTrigger(dialog: Locator) {
  return dialog.getByTestId("release-version-picker-trigger");
}

function clickOrTap(locator: Locator, isMobile: boolean) {
  return isMobile ? locator.tap() : locator.click();
}

async function openWhatsNew(page: Page, isMobile: boolean) {
  const height = page.viewportSize()?.height ?? 851;
  if (isMobile) await page.setViewportSize({ width: desktopWidth, height });
  await page.getByTestId("sidebar-footer-more-button").click();
  await page.getByTestId("sidebar-release-notes-button").click();
  if (isMobile) await page.setViewportSize({ width: phoneWidth, height });
}

async function assertHitTarget(locator: Locator, label: string) {
  await expect
    .poll(
      () =>
        locator.evaluate((node) => {
          const box = node.getBoundingClientRect();
          const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
          return hit ? node.contains(hit) : false;
        }),
      { message: `${label} center is covered` },
    )
    .toBe(true);
}

async function assertPickerGeometry(
  dialog: Locator,
  trigger: Locator,
  closeButton: Locator,
  surface: PickerSurface,
) {
  const height = () => trigger.boundingBox().then((box) => Math.round(box?.height ?? 0));
  if (surface === "desktop") {
    await expect.poll(height, { message: "desktop trigger height" }).toBeGreaterThanOrEqual(27);
    await expect.poll(height, { message: "desktop trigger height" }).toBeLessThanOrEqual(29);
  } else {
    await expect.poll(height, { message: "phone trigger height" }).toBeGreaterThanOrEqual(44);
  }
  const title = dialog.getByRole("heading").first();
  const [dialogBox, titleBox, triggerBox, closeBox] = await Promise.all([
    requireBox(dialog, `${surface} dialog`),
    requireBox(title, `${surface} title`),
    requireBox(trigger, `${surface} trigger`),
    requireBox(closeButton, `${surface} close`),
  ]);
  const padding = await trigger.evaluate((node) => {
    const style = getComputedStyle(node);
    return { left: style.paddingLeft, right: style.paddingRight };
  });
  expect(padding.left, `${surface}: trigger inline padding`).toBe("12px");
  expect(padding.right, `${surface}: trigger inline padding`).toBe("12px");
  const chevron = trigger.locator("svg");
  await expect(chevron).toHaveCount(1);
  const [labelBox, chevronBox] = await Promise.all([
    requireBox(trigger.locator("span").first(), `${surface} trigger label`),
    requireBox(chevron, `${surface} trigger chevron`),
  ]);
  expect(labelBox.x, `${surface}: label past inline padding`).toBeGreaterThanOrEqual(
    triggerBox.x + 11,
  );
  expect(labelBox.x + labelBox.width, `${surface}: chevron overlaps label`).toBeLessThanOrEqual(
    chevronBox.x,
  );
  expect(
    chevronBox.x + chevronBox.width,
    `${surface}: chevron past inline padding`,
  ).toBeLessThanOrEqual(triggerBox.x + triggerBox.width - 11);
  await assertHitTarget(trigger, `${surface} trigger`);
  await assertHitTarget(closeButton, `${surface} close`);
  if (surface === "desktop") {
    expect(titleBox.x + titleBox.width).toBeLessThanOrEqual(triggerBox.x);
    expect(triggerBox.x + triggerBox.width).toBeLessThanOrEqual(closeBox.x);
    const titleCenter = titleBox.y + titleBox.height / 2;
    const triggerCenter = triggerBox.y + triggerBox.height / 2;
    const closeCenter = closeBox.y + closeBox.height / 2;
    expect(Math.abs(titleCenter - triggerCenter)).toBeLessThanOrEqual(2);
    expect(Math.abs(closeCenter - triggerCenter)).toBeLessThanOrEqual(2);
  } else {
    const innerLeft = dialogBox.x + 17;
    const innerRight = dialogBox.x + dialogBox.width - 17;
    expect(Math.abs(triggerBox.x - innerLeft)).toBeLessThanOrEqual(2);
    expect(Math.abs(triggerBox.x + triggerBox.width - innerRight)).toBeLessThanOrEqual(2);
    expect(triggerBox.y).toBeGreaterThanOrEqual(titleBox.y + titleBox.height);
    expect(closeBox.width).toBeGreaterThanOrEqual(44);
    expect(closeBox.height).toBeGreaterThanOrEqual(44);
    expect(triggerBox.y).toBeGreaterThanOrEqual(closeBox.y + closeBox.height);
    const titleCenter = titleBox.y + titleBox.height / 2;
    const closeCenter = closeBox.y + closeBox.height / 2;
    expect(Math.abs(closeCenter - titleCenter)).toBeLessThanOrEqual(2);
  }
}

async function assertMenuLayout(page: Page, menu: Locator, surface: PickerSurface) {
  await menu.evaluate(async (node) => {
    await Promise.allSettled(node.getAnimations().map((animation) => animation.finished));
  });
  const group = page.getByRole("menuitemradio", { name: "3 new releases", exact: true });
  await expect(group).toBeVisible();
  await expect(group).toHaveAttribute("aria-checked", "true");
  await expect(menu.getByRole("separator")).toHaveCount(1);
  const versions = page.getByRole("menuitemradio", { name: /^v\d/ });
  await expect(versions.first()).toBeVisible();
  await expect(versions.first()).toHaveAttribute("aria-checked", "false");
  const [groupBox, separatorBox, versionBox] = await Promise.all([
    requireBox(group, "checked group option"),
    requireBox(menu.getByRole("separator"), "group separator"),
    requireBox(versions.first(), "first version option"),
  ]);
  expect(groupBox.y).toBeLessThan(separatorBox.y);
  expect(separatorBox.y).toBeLessThan(versionBox.y);
  const scroll = await menu.evaluate((node) => {
    const style = getComputedStyle(node);
    return {
      overflowY: style.overflowY,
      scrollHeight: node.scrollHeight,
      clientHeight: node.clientHeight,
    };
  });
  expect(scroll.overflowY).toMatch(/auto|scroll/);
  expect(scroll.scrollHeight).toBeGreaterThan(scroll.clientHeight);
  if (surface === "phone") {
    expect(groupBox.height).toBeGreaterThanOrEqual(44);
    expect(versionBox.height).toBeGreaterThanOrEqual(44);
  }
  return { groupBox, separatorBox, versionBox, scroll };
}

async function verifyLayoutScenario(args: {
  page: Page;
  dialog: Locator;
  info: TestInfo;
  surface: PickerSurface;
  isMobile: boolean;
}) {
  const { page, dialog, info, surface, isMobile } = args;
  const trigger = pickerTrigger(dialog);
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAccessibleName("Kandev release: 3 new releases");
  const scroller = dialog.getByTestId("release-notes-scroll");
  await expect(scroller).toBeVisible();
  const closeButton = dialog.getByRole("button", { name: "Close" });
  await assertPickerGeometry(dialog, trigger, closeButton, surface);
  await page.screenshot({ path: info.outputPath(`whats-new-${surface}-closed.png`) });

  const before = await requireBox(trigger, `${surface} trigger before scroll`);
  await scroller.evaluate((node) => {
    node.scrollTop = Math.min(240, Math.max(0, node.scrollHeight - node.clientHeight));
  });
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBeGreaterThan(0);
  const scrollTop = await scroller.evaluate((node) => node.scrollTop);
  const after = await requireBox(trigger, `${surface} trigger after scroll`);
  expect(Math.abs(after.y - before.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(after.x - before.x)).toBeLessThanOrEqual(1);

  await clickOrTap(trigger, isMobile);
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  const menuEvidence = await assertMenuLayout(page, menu, surface);
  await page.screenshot({ path: info.outputPath(`whats-new-${surface}-expanded.png`) });

  if (isMobile) await page.touchscreen.tap(8, 8);
  else await page.mouse.click(8, 8);
  await expect(menu).toHaveCount(0);
  await expect(dialog).toBeVisible();
  await expect(dialog.locator(hostChangelogSelector)).toHaveCount(3);
  await expect(trigger).toHaveAccessibleName("Kandev release: 3 new releases");
  expect(await scroller.evaluate((node) => node.scrollTop)).toBe(scrollTop);
  writeEvidence(info, `whats-new-${surface}-layout.json`, {
    viewport: page.viewportSize(),
    triggerBefore: before,
    triggerAfter: after,
    scrollTop,
    menu: menuEvidence,
  });
}

async function scrollGroupedNotes(scroller: Locator) {
  await scroller.evaluate((node) => {
    node.scrollTop = Math.min(240, Math.max(0, node.scrollHeight - node.clientHeight));
  });
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBeGreaterThan(0);
  return scroller.evaluate((node) => node.scrollTop);
}

async function chooseFromPicker(
  page: Page,
  trigger: Locator,
  optionName: string,
  isMobile: boolean,
) {
  await clickOrTap(trigger, isMobile);
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  const option = page.getByRole("menuitemradio", { name: optionName, exact: true });
  await expect(option).toBeVisible();
  await clickOrTap(option, isMobile);
  await expect(menu).toHaveCount(0);
}

async function focusPickerByKeyboard(page: Page, trigger: Locator) {
  const isFocused = () => trigger.evaluate((node) => document.activeElement === node);
  if (await isFocused()) {
    await page.keyboard.press("Shift+Tab");
    await expect(trigger).not.toBeFocused();
    await page.keyboard.press("Tab");
    await expect(trigger).toBeFocused();
    return;
  }
  for (let step = 0; step < 20; step++) {
    await page.keyboard.press("Tab");
    if (await isFocused()) return;
  }
  await expect(trigger).toBeFocused();
}

async function arrowToOption(page: Page, option: Locator) {
  const activeText = () => page.evaluate(() => document.activeElement?.textContent?.trim() ?? "");
  for (let step = 0; step < 20; step++) {
    if (await option.evaluate((node) => document.activeElement === node)) return;
    const before = await activeText();
    await page.keyboard.press("ArrowDown");
    await expect.poll(activeText).not.toBe(before);
  }
  await expect(option).toBeFocused();
}

async function verifyKeyboardScenario(args: {
  page: Page;
  dialog: Locator;
  trigger: Locator;
  info: TestInfo;
  previous: string;
}) {
  const { page, dialog, trigger, info, previous } = args;
  const scroller = dialog.getByTestId("release-notes-scroll");
  await scroller.evaluate((node) => {
    node.scrollTop = Math.min(240, Math.max(0, node.scrollHeight - node.clientHeight));
  });
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBeGreaterThan(0);
  const scrollBefore = await scroller.evaluate((node) => node.scrollTop);
  await focusPickerByKeyboard(page, trigger);
  await expect(trigger).toBeFocused();
  await page.keyboard.press("Enter");
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  await expect(
    page.getByRole("menuitemradio", { name: "3 new releases", exact: true }),
  ).toHaveAttribute("aria-checked", "true");
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(dialog).toBeVisible();
  await expect(trigger).toBeFocused();
  const scrollAfterEscape = await scroller.evaluate((node) => node.scrollTop);
  expect(scrollAfterEscape).toBe(scrollBefore);
  await expect(dialog.locator(hostChangelogSelector)).toHaveCount(3);
  await expect(trigger).toHaveAccessibleName("Kandev release: 3 new releases");

  await page.keyboard.press("Enter");
  await expect(menu).toBeVisible();
  const olderOption = page.getByRole("menuitemradio", { name: `v${previous}`, exact: true });
  await expect(olderOption).toBeVisible();
  await arrowToOption(page, olderOption);
  await expect(olderOption).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(menu).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await expect(trigger).toHaveAccessibleName(`Kandev release: v${previous}`);
  await expect(dialog.locator(hostChangelogSelector)).toHaveCount(1);
  await expect(
    dialog.getByTestId(`host-changelog-${previous}`).getByRole("heading", {
      name: `Kandev v${previous}`,
    }),
  ).toBeVisible();
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBe(0);
  await page.screenshot({ path: info.outputPath("whats-new-desktop-keyboard-selected.png") });
  writeEvidence(info, "whats-new-desktop-keyboard.json", {
    scrollBefore,
    scrollAfterEscape,
    triggerAfterSelection: await trigger.getAttribute("aria-label"),
    focusedAfterSelection: await trigger.evaluate((node) => document.activeElement === node),
    heading: `Kandev v${previous}`,
  });
}

async function verifySingleRelease(args: {
  dialog: Locator;
  trigger: Locator;
  scroller: Locator;
  previous: string;
  isMobile: boolean;
}) {
  const { dialog, trigger, scroller, previous, isMobile } = args;
  await expect(dialog.locator(hostChangelogSelector)).toHaveCount(1);
  const older = dialog.getByTestId(`host-changelog-${previous}`);
  await expect(older).toBeVisible();
  await expect(older.getByRole("heading", { name: `Kandev v${previous}` })).toBeVisible();
  await expect(trigger).toHaveAccessibleName(`Kandev release: v${previous}`);
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBe(0);
  const [scrollerBox, olderBox] = await Promise.all([
    requireBox(scroller, "notes scroller"),
    requireBox(older, "selected release article"),
  ]);
  expect(olderBox.y).toBeGreaterThanOrEqual(scrollerBox.y);
  expect(olderBox.y - scrollerBox.y).toBeLessThanOrEqual(48);
  await expect(older.getByRole("link", { name: "View on GitHub" })).toHaveAttribute(
    "href",
    `https://github.com/kdlbs/kandev/releases/tag/v${previous}`,
  );
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  await expect(dialog.getByRole("link", { name: "Changelog" })).toBeVisible();
  await clickOrTap(older.getByRole("button", { name: "View commits" }), isMobile);
  await expect(older.getByRole("button", { name: "View entries" })).toBeVisible();
}

async function assertRestoredGroup(args: {
  dialog: Locator;
  trigger: Locator;
  scroller: Locator;
  shipped: string[];
}) {
  const { dialog, trigger, scroller, shipped } = args;
  const releases = dialog.locator(hostChangelogSelector);
  await expect(releases).toHaveCount(3);
  for (const [index, version] of shipped.entries()) {
    await expect(releases.nth(index)).toHaveAttribute(
      "data-testid",
      `${hostChangelogPrefix}${version}`,
    );
  }
  await expect(trigger).toHaveAccessibleName("Kandev release: 3 new releases");
  await expect.poll(() => scroller.evaluate((node) => node.scrollTop)).toBe(0);
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  await expect(dialog.getByRole("link", { name: "Changelog" })).toBeVisible();
}

async function assertReopenedSingle(args: {
  page: Page;
  dialog: Locator;
  trigger: Locator;
  shipped: string[];
  isMobile: boolean;
}) {
  const { page, dialog, trigger, shipped, isMobile } = args;
  await expect(dialog).toBeVisible();
  const releases = dialog.locator(hostChangelogSelector);
  await expect(releases).toHaveCount(1);
  await expect(releases.first()).toHaveAttribute(
    "data-testid",
    `${hostChangelogPrefix}${shipped[0]}`,
  );
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  await expect(trigger).toHaveAccessibleName(`Kandev release: v${shipped[0]}`);
  await clickOrTap(trigger, isMobile);
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  await expect(
    page.getByRole("menuitemradio", { name: "3 new releases", exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("menuitemradio", { name: "1 new release", exact: true })).toHaveCount(
    0,
  );
  await expect(menu.getByRole("separator")).toHaveCount(0);
  await expect(
    page.getByRole("menuitemradio", { name: `v${shipped[0]}`, exact: true }),
  ).toHaveAttribute("aria-checked", "true");
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(dialog).toBeVisible();
  await expect(trigger).toBeFocused();
}

async function verifySwitchScenario(args: {
  page: Page;
  dialog: Locator;
  trigger: Locator;
  info: TestInfo;
  surface: PickerSurface;
  isMobile: boolean;
  shipped: string[];
  previous: string;
}) {
  const { page, dialog, trigger, info, surface, isMobile, shipped, previous } = args;
  const scroller = dialog.getByTestId("release-notes-scroll");
  const groupedScroll = await scrollGroupedNotes(scroller);
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  await chooseFromPicker(page, trigger, `v${previous}`, isMobile);
  await verifySingleRelease({ dialog, trigger, scroller, previous, isMobile });
  await page.screenshot({ path: info.outputPath(`whats-new-${surface}-selected.png`) });
  await chooseFromPicker(page, trigger, "3 new releases", isMobile);
  await assertRestoredGroup({ dialog, trigger, scroller, shipped });
  await page.screenshot({ path: info.outputPath(`whats-new-${surface}-restored.png`) });
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await openWhatsNew(page, isMobile);
  await assertReopenedSingle({ page, dialog, trigger, shipped, isMobile });
  writeEvidence(info, `whats-new-${surface}-switch.json`, {
    groupedScroll,
    selectedVersion: previous,
    restoredVersions: shipped,
    reopenedVersion: shipped[0],
  });
}

async function verifyLocalizedLabel(args: {
  page: Page;
  apiClient: ApiClient;
  dialog: Locator;
  info: TestInfo;
  previous: string;
}) {
  const { page, apiClient, dialog, info, previous } = args;
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await apiClient.saveUserSettings({ release_notes_last_seen_version: previous });
  const original = page.viewportSize();
  const origin = new URL(page.url()).origin;
  await page.context().addCookies([{ name: "kandev_locale", value: "fr", url: origin }]);
  await page.setViewportSize({ width: desktopWidth, height: original?.height ?? 851 });
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("lang", "fr", { timeout: 15_000 });
  await page.getByTestId("sidebar-footer-more-button").click();
  await page.getByTestId("sidebar-release-notes-button").click();
  await page.setViewportSize({ width: 320, height: original?.height ?? 851 });
  const localizedDialog = page.getByRole("dialog");
  await expect(localizedDialog).toBeVisible();
  const trigger = pickerTrigger(localizedDialog);
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAccessibleName("Version de Kandev: 3 nouvelles versions");
  await assertPickerGeometry(
    localizedDialog,
    trigger,
    localizedDialog.getByRole("button", { name: "Close" }),
    "phone",
  );
  await assertNoDocumentHorizontalOverflow(page, "320px localized What's New");
  const triggerOverflow = await trigger.evaluate((node) => ({
    scrollWidth: node.scrollWidth,
    clientWidth: node.clientWidth,
  }));
  expect(triggerOverflow.scrollWidth).toBeLessThanOrEqual(triggerOverflow.clientWidth + 1);
  await page.screenshot({ path: info.outputPath("whats-new-phone-320-fr.png") });
  writeEvidence(info, "whats-new-phone-localized.json", {
    label: await trigger.locator("span").first().textContent(),
    accessibleName: await trigger.getAttribute("aria-label"),
    viewport: page.viewportSize(),
    triggerOverflow,
  });
  await page.keyboard.press("Escape");
  await expect(localizedDialog).toHaveCount(0);
  await page.context().clearCookies({ name: "kandev_locale" });
  if (original) await page.setViewportSize(original);
  await apiClient.saveUserSettings({ release_notes_last_seen_version: previous });
}

async function checkWhatsNew(page: Page, apiClient: ApiClient, info: TestInfo, isMobile: boolean) {
  const releaseCards = page.locator(hostChangelogSelector);
  await page.goto("/settings/changelog?product=%40host");
  await expect(releaseCards.nth(3)).toBeVisible();
  const [newest, middle, oldest, previous] = await releaseCards.evaluateAll(
    (cards, idPrefix) =>
      cards.slice(0, 4).map((card) => card.getAttribute("data-testid")?.slice(idPrefix.length)),
    hostChangelogPrefix,
  );
  expect(previous).toBeTruthy();
  if (!previous) throw new Error("Missing the test account's previous release");
  const shipped = [newest, middle, oldest];
  await apiClient.saveUserSettings({ release_notes_last_seen_version: previous });
  await page.goto("/");

  const originalViewport = page.viewportSize();
  await openWhatsNew(page, isMobile);
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  const releases = dialog.locator(hostChangelogSelector);
  await expect(releases).toHaveCount(3);
  for (const [index, version] of shipped.entries()) {
    await expect(releases.nth(index)).toHaveAttribute(
      "data-testid",
      `${hostChangelogPrefix}${version}`,
    );
  }
  await expect(dialog.getByTestId(`${hostChangelogPrefix}${previous}`)).toHaveCount(0);
  const trigger = pickerTrigger(dialog);
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAccessibleName("Kandev release: 3 new releases");

  if (isMobile) {
    await verifyLayoutScenario({ page, dialog, info, surface: "phone", isMobile: true });
    await verifySwitchScenario({
      page,
      dialog,
      trigger,
      info,
      surface: "phone",
      isMobile: true,
      shipped,
      previous,
    });
    await verifyLocalizedLabel({ page, apiClient, dialog, info, previous });
    if (originalViewport) await page.setViewportSize(originalViewport);
    return;
  }
  await verifyKeyboardScenario({ page, dialog, trigger, info, previous });
  await chooseFromPicker(page, trigger, "3 new releases", false);
  await expect(releases).toHaveCount(3);
  await verifyLayoutScenario({ page, dialog, info, surface: "desktop", isMobile: false });
  await verifySwitchScenario({
    page,
    dialog,
    trigger,
    info,
    surface: "desktop",
    isMobile: false,
    shipped,
    previous,
  });
}

export function testPluginChangelog() {
  test("browses independent plugin releases before and after a real package update", async ({
    testPage,
    apiClient,
    isMobile,
  }, info) => {
    test.setTimeout(120_000);
    const releases = composeFixtureReleases(info.outputPath("plugin-repository"));
    const upgrade = buildPluginUpdate(info.outputPath("upgrade"));
    let installed = "1.0.0";
    await testPage.route("**/api/plugins/marketplace", (route) =>
      route.fulfill({
        json: {
          plugins: [
            {
              id: PLUGIN_ID,
              version: nextVersion,
              changelog: releases,
              installed_version: installed,
              install_state: installed === nextVersion ? "installed" : "update_available",
            },
            {
              id: "uninstalled-plugin",
              version: nextVersion,
              install_state: "available",
              changelog: releases,
            },
          ],
          sources: [{ id: "fixture", enabled: true, healthy: true }],
        },
      }),
    );
    try {
      await openInstallDialog(testPage);
      await uploadPackage(testPage, PACKAGE_PATH);
      await expect(testPage.getByTestId(`plugin-row-${PLUGIN_ID}`)).toBeVisible();

      await checkWhatsNew(testPage, apiClient, info, isMobile);

      await testPage.goto("/settings/changelog");
      await testPage.getByTestId("changelog-page-2").press("Enter");
      await expect(testPage).toHaveURL(/[?&]page=2/);
      const filter = testPage.getByLabel("Product");
      await expect(filter.locator(`[value="${PLUGIN_ID}"]`)).toBeAttached();
      await expect(testPage.locator('[data-testid^="host-changelog-"]').first()).toBeVisible();
      await filter.selectOption(PLUGIN_ID);
      const entry = testPage.getByTestId(`plugin-changelog-${PLUGIN_ID}-${nextVersion}`);
      await expect(entry.getByText("Installed v1.0.0")).toBeVisible();
      await expect(entry.getByText("Available v1.1.0")).toBeVisible();
      await expect(entry.getByText("Breaking change", { exact: true })).toBeVisible();
      await expect(entry.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
      await expect(entry.getByRole("link", { name: "View on GitHub" })).toHaveAttribute(
        "href",
        `https://github.com/${repository}/releases/tag/v1.1.0`,
      );
      await expect(entry.getByRole("link", { name: "PR #10" })).toHaveAttribute(
        "href",
        `https://github.com/${repository}/pull/10`,
      );
      await expect(testPage.getByText("Warning", { exact: true })).toBeVisible();
      await expect(testPage.locator('[data-testid^="host-changelog-"]')).toHaveCount(0);
      await expect(filter.locator('[value="uninstalled-plugin"]')).toHaveCount(0);
      if (isMobile) await assertNoDocumentHorizontalOverflow(testPage, "phone changelog timeline");

      await openInstallDialog(testPage);
      const upload = testPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" && response.url().includes("/api/plugins/install"),
      );
      await uploadPackage(testPage, upgrade);
      const response = await upload;
      expect(response.ok(), await response.text()).toBe(true);
      installed = nextVersion;
      await testPage.goto(`/settings/changelog?product=${PLUGIN_ID}`);
      await expect(entry.getByText("Installed v1.1.0")).toBeVisible();
      await expect(entry.getByText("Available v1.1.0")).toHaveCount(0);
      await expect(entry.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
    } finally {
      await uninstallPluginFixture(apiClient);
    }
  });
}
