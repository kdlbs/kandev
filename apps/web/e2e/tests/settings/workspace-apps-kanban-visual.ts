import type { Page, Route, TestInfo } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import {
  HOME,
  MENU,
  SAVE,
  START_CHAT,
  SWITCH,
  capture,
  expectNoOverflow,
  homePath,
  readWorkspace,
  save,
  setKanban,
  settingsPath,
  workspaceApi,
} from "./workspace-apps-kanban-helpers";

type Layout = {
  size: { width: number; height: number };
  theme: "light" | "dark";
  mobile: boolean;
  taskPath: string;
};

export async function frameAppsSettings(page: Page, mobile: boolean) {
  const section = page.getByTestId("workspace-apps-settings");
  await section.evaluate((element) => element.scrollIntoView({ block: "center" }));
  const card = section.locator("[data-settings-group-card]");
  await expect(card).toBeInViewport({ ratio: 1 });
  if (mobile) {
    const nextHeading = page.getByTestId("workspace-idle-policy-card").getByRole("heading");
    await expect(nextHeading).toBeInViewport({ ratio: 1 });
    const bottom = await card.boundingBox();
    const following = await nextHeading.boundingBox();
    if (!bottom || !following) throw new Error("Expected the card and the next settings section");
    expect(following.y - (bottom.y + bottom.height)).toBeGreaterThanOrEqual(16);
  }
}

async function expectKanbanAlignment(page: Page) {
  const section = page.getByTestId("workspace-apps-settings");
  const icon = await section.getByTestId("workspace-kanban-icon").boundingBox();
  const label = await section.getByText("Kanban", { exact: true }).boundingBox();
  const toggle = await section.getByTestId(SWITCH).boundingBox();
  const row = await section.locator("[data-settings-row]").boundingBox();
  if (!icon || !label || !toggle || !row) throw new Error("Expected visible Kanban settings row");
  const midpoint = (box: { y: number; height: number }) => box.y + box.height / 2;
  expect(icon.width).toBeCloseTo(16, 0);
  expect(Math.abs(midpoint(icon) - midpoint(label))).toBeLessThanOrEqual(1);
  expect(Math.abs(midpoint(toggle) - midpoint(row))).toBeLessThanOrEqual(1);
}

async function captureSaveConflict(page: Page, info: TestInfo, id: string, suffix: string) {
  const url = new RegExp(`/api/v1/workspaces/${id}$`);
  const before = await readWorkspace(page, id);
  const concurrentUpdate = await page.request.patch(workspaceApi(id), {
    data: { name: `Workspace ${suffix}`, expected_updated_at: before.updated_at },
  });
  expect(concurrentUpdate.ok()).toBe(true);
  const release = Promise.withResolvers<void>();
  const holdSave = async (route: Route) => {
    if (route.request().method() === "PATCH") await release.promise;
    await route.continue();
  };
  await page.route(url, holdSave);
  const saved = save(page, id, 409);
  try {
    await expect(page.getByTestId(SAVE)).toHaveAttribute("data-status", "saving");
    await capture(page, info, `settings-saving-${suffix}.png`);
  } finally {
    release.resolve();
    await saved;
    await page.unroute(url, holdSave);
  }
  await expect(page.getByRole("button", { name: "Retry save" })).toBeVisible();
  await expect(
    page.getByTestId("toast-message").filter({ hasText: "Failed to save workspace" }),
  ).toHaveCount(0, { timeout: 8_000 });
  await capture(page, info, `settings-error-${suffix}.png`);
  await save(page, id, 200);
  await expect(page.getByTestId(SAVE)).toHaveAttribute("data-status", "saved");
}

async function capturePhoneMenu(page: Page, info: TestInfo, state: "on" | "off", suffix: string) {
  await page.getByTestId(MENU).tap();
  const sheet = page.getByRole("dialog", { name: "Menu" });
  await expect(sheet.getByRole("link", { name: "Home", exact: true })).toBeVisible();
  await expect(sheet).toBeInViewport({ ratio: 0.98 });
  if (state === "off") {
    await expect(sheet.getByRole("link", { name: /^(Tasks|Threads)$/ })).toHaveCount(0);
    await expect(sheet.getByTestId("mobile-new-task-button")).toHaveCount(0);
  } else {
    await expect(sheet.getByTestId("mobile-new-task-button")).toBeVisible();
  }
  await capture(page, info, `menu-${state}-${suffix}.png`);
  const settings = sheet.getByRole("link", { name: "Settings", exact: true });
  await settings.scrollIntoViewIfNeeded();
  await expect(settings).toBeInViewport();
  await capture(page, info, `menu-settings-${state}-${suffix}.png`);
}

async function captureEnabledHome(
  page: Page,
  info: TestInfo,
  id: string,
  suffix: string,
  mobile: boolean,
) {
  await page.goto(`${homePath(id)}&home=overview`);
  await expect(page.getByTestId("kanban-board")).toBeVisible();
  if (mobile) await expect(page.getByTestId(MENU)).toBeVisible();
  else
    await expect(page.getByTestId("app-sidebar").getByTestId("create-task-button")).toBeVisible();
  await expect(page.getByTestId(HOME)).toHaveCount(0);
  await expectNoOverflow(page);
  await capture(page, info, `home-on-${suffix}.png`);
  if (mobile) await capturePhoneMenu(page, info, "on", suffix);
}

async function expectDefaultSidebarUtilities(page: Page) {
  const sidebar = page.getByTestId("app-sidebar");
  const utilities = sidebar.getByTestId("sidebar-labelled-utilities");
  await expect(utilities.getByRole("button", { name: "Quick Chat", exact: true })).toBeVisible();
  await expect(
    utilities.getByRole("button", { name: "Quick terminal", exact: true }),
  ).toBeVisible();
  await expect(sidebar.getByRole("button", { name: "Quick Chat", exact: true })).toHaveCount(1);
  await expect(sidebar.getByTestId("create-task-button")).toHaveCount(0);
  const row = await utilities.boundingBox();
  const home = await sidebar.getByRole("link", { name: "Home", exact: true }).boundingBox();
  if (!row || !home) throw new Error("Expected default desktop utility and Home rows");
  expect(row.y + row.height).toBeLessThanOrEqual(home.y);
}

async function captureDisabledHome(
  page: Page,
  info: TestInfo,
  id: string,
  suffix: string,
  mobile: boolean,
) {
  await page.goto(homePath(id));
  await expect(page.getByTestId(HOME)).toBeVisible();
  await expect(page.getByTestId("topbar-phone-home")).toHaveCount(0);
  await expectNoOverflow(page);
  if (mobile) {
    const launch = page.getByRole("button", { name: START_CHAT, exact: true });
    const dimensions = await launch.evaluate((button) => {
      const style = window.getComputedStyle(button);
      return {
        height: button.getBoundingClientRect().height,
        left: Number.parseFloat(style.paddingLeft),
        right: Number.parseFloat(style.paddingRight),
        rem: Number.parseFloat(window.getComputedStyle(document.documentElement).fontSize),
      };
    });
    expect(dimensions.height).toBeGreaterThanOrEqual(44);
    expect(dimensions.left).toBe(dimensions.right);
    expect(dimensions.left).toBeCloseTo(dimensions.rem * 0.75, 0);
  } else {
    await expectDefaultSidebarUtilities(page);
  }
  await capture(page, info, `home-off-${suffix}.png`);
  if (mobile) {
    await capturePhoneMenu(page, info, "off", suffix);
  } else {
    await page.keyboard.press(process.platform === "darwin" ? "Meta+k" : "Control+k");
    const palette = page.getByRole("dialog");
    await palette.getByRole("combobox").fill("Go to");
    await expect(palette.getByText("Go to Home", { exact: true })).toBeVisible();
    await expect(palette.getByText("Go to Archived Tasks", { exact: true })).toHaveCount(0);
    await capture(page, info, `palette-${suffix}.png`);
  }
}

async function captureTaskBackPath(
  page: Page,
  info: TestInfo,
  path: string,
  suffix: string,
  mobile: boolean,
) {
  await page.goto(path);
  await expect(page.getByTestId("session-chat")).toBeVisible();
  const home = page.getByRole("link", {
    name: mobile ? "Task overview" : "Kandev home",
    exact: true,
  });
  await expect(home).toBeInViewport();
  await capture(page, info, `task-off-${suffix}.png`);
}

export async function captureLayout(
  page: Page,
  info: TestInfo,
  id: string,
  { size, theme, mobile, taskPath }: Layout,
) {
  await page.setViewportSize(size);
  await page.evaluate((value) => localStorage.setItem("theme", value), theme);
  await setKanban(page, id, true);
  const suffix = `${size.width}x${size.height}-${theme}`;
  await captureEnabledHome(page, info, id, suffix, mobile);
  await page.goto(settingsPath(id));
  const toggle = page.getByTestId(SWITCH);
  await expect(toggle).toBeChecked();
  await frameAppsSettings(page, mobile);
  await expectKanbanAlignment(page);
  await expect(page.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
  await expectNoOverflow(page);
  await capture(page, info, `settings-on-${suffix}.png`);
  await toggle.click();
  await expect(toggle).not.toBeChecked();
  await expect(page.getByTestId(SAVE)).toHaveAttribute("data-status", "dirty");
  await expect(page.getByRole("button", { name: "Save changes" })).toBeInViewport();
  await capture(page, info, `settings-unsaved-${suffix}.png`);
  await captureSaveConflict(page, info, id, suffix);
  await page.reload();
  await expect(toggle).not.toBeChecked();
  await frameAppsSettings(page, mobile);
  await expectKanbanAlignment(page);
  await capture(page, info, `settings-off-${suffix}.png`);
  await captureDisabledHome(page, info, id, suffix, mobile);
  await captureTaskBackPath(page, info, taskPath, suffix, mobile);
}
