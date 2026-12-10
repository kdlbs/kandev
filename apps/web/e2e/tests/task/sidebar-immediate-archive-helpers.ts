import { expect, type Locator, type Page, type Route } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { SessionPage } from "../../pages/session-page";
import { AppSidebarPage } from "../../pages/app-sidebar-page";

// @covers AC-TASKS-REMOVAL-NAVIGATION-003.1, AC-TASKS-REMOVAL-NAVIGATION-003.2, AC-TASKS-REMOVAL-NAVIGATION-003.3, AC-TASKS-REMOVAL-NAVIGATION-004.1, AC-TASKS-REMOVAL-NAVIGATION-004.2, AC-TASKS-REMOVAL-NAVIGATION-004.3
export async function checkImmediateArchive(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  mobile: boolean;
  prCapture: PrAssetCapture;
}) {
  const { page, api, seed, mobile } = options;
  const { settings } = await api.getUserSettings();
  const baseline =
    typeof settings.confirm_task_archive === "boolean" ? settings.confirm_task_archive : undefined;
  await api.saveUserSettings({ confirm_task_archive: true });
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const nav = await api.seedTask(seed.workspaceId, "Keep selected", taskOptions);
  const target = await api.seedTask(seed.workspaceId, "Archive immediately", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}/archive`;
  let pending: Route | null = null;
  const handler = (route: Route) => {
    pending = route;
  };
  await page.route(path, handler);
  const session = new SessionPage(page);
  const sheet = page.getByRole("dialog", { name: "Tasks", exact: true });
  const progressToast = () =>
    page.getByTestId("toast-message").filter({ hasText: "Archiving in progress" });
  const rows = () => (mobile ? sheet : session.sidebar).getByTestId("sidebar-task-item");
  const targetRow = () => rows().filter({ hasText: "Archive immediately" });
  const press = async (locator: ReturnType<Page["getByTestId"]>) => {
    if (mobile) await locator.tap();
    else await locator.click();
  };
  const openPicker = async () => {
    if (mobile && !(await sheet.isVisible()))
      await page.getByTestId("mobile-task-picker-trigger").tap();
  };
  const openArchive = async () => {
    await openPicker();
    if (mobile) {
      await targetRow().getByRole("button", { name: "Task actions" }).tap();
      await page
        .getByTestId("sidebar-task-action-sheet")
        .getByRole("button", { name: "Archive", exact: true })
        .tap();
      await expect(sheet).toBeHidden();
    } else {
      await session.openSidebarMenuAndClick("Archive immediately", "Archive");
    }
  };
  try {
    await page.goto(`/t/${nav.task_id}`);
    await session.waitForLoad();
    await openArchive();
    await press(page.getByRole("button", { name: "Cancel", exact: true }));
    await openPicker();
    await expect(targetRow()).toBeVisible();
    expect(pending).toBeNull();
    await expect(progressToast()).toHaveCount(0);

    await openArchive();
    await press(page.getByTestId("archive-task-confirm"));
    await expect.poll(() => pending !== null).toBe(true);
    await expect(progressToast()).toBeVisible();
    await expect(progressToast().locator("svg.animate-spin")).toHaveCount(1);
    const announcer = page.getByTestId("toast-announcer");
    await expect(announcer).toHaveAttribute("aria-live", "polite");
    await expect(announcer).toContainText("Archiving in progress");
    await expect(progressToast()).toBeInViewport();
    await expect(page.getByText("Kandev update available", { exact: true })).toBeHidden();
    await expectAtPageCorner(page, progressToast());
    await options.prCapture.screenshot(
      mobile ? "archive-progress-mobile" : "archive-progress-desktop",
      {
        caption: mobile
          ? "A phone task archive stays visibly in progress while the request is pending."
          : "A desktop task archive stays visibly in progress while the request is pending.",
        fullPage: true,
      },
    );
    await checkProgressWithModal(page, progressToast(), sheet, mobile, options.prCapture);
    if (mobile) await openPicker();
    await expect(targetRow()).toBeVisible();
    await expect(targetRow()).toHaveAttribute("aria-busy", "true");
    await expect(targetRow()).toHaveClass(/opacity-60/);
    await expect(targetRow().getByTestId("task-state-removal-pending")).toBeVisible();
    await expect(rows().filter({ hasText: "Keep selected" })).toBeInViewport();
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));
    await expect(progressToast()).toBeVisible();
    await expect(rows().filter({ hasText: "Keep selected" })).toBeInViewport();
    await pending!.fulfill({
      status: 503,
      contentType: "application/json",
      body: JSON.stringify({ error: "Archive unavailable" }),
    });
    pending = null;
    await expect(progressToast()).toHaveCount(0);
    if (mobile) {
      await openPicker();
    } else {
      await expect(page.getByText("Failed to archive task", { exact: true })).toBeVisible();
    }
    await expect(targetRow()).toBeVisible();
    await expect(targetRow()).not.toHaveAttribute("aria-busy");
    await expect(targetRow().getByTestId("task-state-removal-pending")).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));

    await openArchive();
    await press(page.getByTestId("archive-task-confirm"));
    await expect.poll(() => pending !== null).toBe(true);
    await expect(progressToast()).toBeVisible();
    const modal = await openArchiveModal(page, sheet, mobile);
    if (mobile) {
      await expect(targetRow()).toBeVisible();
      await expect(targetRow()).toHaveAttribute("aria-busy", "true");
      await expect(targetRow().getByTestId("task-state-removal-pending")).toBeVisible();
    }
    const modalAction = mobile
      ? modal.getByRole("button", { name: "New", exact: true })
      : modal.getByTestId("submit-cancel");
    await modalAction.focus();
    await expect(modalAction).toBeFocused();
    await pending!.continue();
    pending = null;
    await expect(progressToast()).toHaveCount(0);
    const success = page.getByTestId("toast-message").filter({ hasText: "Archived 1 task." });
    await expect(modal.getByTestId("toast-message")).toHaveCount(0);
    await expectAtPageCorner(page, success);
    await expect(page.getByTestId("toast-container")).toHaveAttribute("inert", "");
    await expect(modal.getByTestId("toast-announcer")).toContainText("Archived 1 task.");
    await expect(modal).toBeVisible();
    await expect(modalAction).toBeFocused();
    await options.prCapture.screenshot(
      mobile ? "archive-complete-phone-page" : "archive-complete-desktop-page",
      { caption: "Archive completion stays in the page stack while the modal stays open." },
    );
    if (!mobile) await modal.getByTestId("submit-cancel").click();
    await expect(targetRow()).toHaveCount(0);
  } finally {
    if (pending) await (pending as Route).abort();
    await page.unroute(path, handler);
    await api.saveUserSettings({ confirm_task_archive: baseline });
  }
}

async function openArchiveModal(page: Page, sheet: Locator, mobile: boolean) {
  if (mobile) {
    await page.getByTestId("mobile-task-picker-trigger").tap();
  } else {
    await new AppSidebarPage(page).expandNavigationIfCollapsed();
    await page.getByTestId("create-task-button").first().click();
  }
  const modal = mobile ? sheet : page.getByTestId("create-task-dialog");
  await expect(modal).toBeVisible();
  return modal;
}

async function expectAtPageCorner(page: Page, toast: Locator) {
  await expect(toast).toHaveCount(1);
  await expect(toast).toBeInViewport();
  await expect.poll(async () => Math.round((await toast.boundingBox())?.x ?? -1)).toBe(16);
  const viewport = page.viewportSize()!;
  const box = (await toast.boundingBox())!;
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
  expect(viewport.height - box.y - box.height).toBeGreaterThanOrEqual(0);
  expect(viewport.height - box.y - box.height).toBeLessThanOrEqual(80);
}

// @covers AC-UI-TOAST-INTERACTION-001.3, AC-UI-TOAST-INTERACTION-001.6, AC-UI-TOAST-INTERACTION-001.7
async function checkProgressWithModal(
  page: Page,
  toast: Locator,
  sheet: Locator,
  mobile: boolean,
  prCapture: PrAssetCapture,
) {
  const before = await toast.boundingBox();
  expect(before).not.toBeNull();
  const modal = await openArchiveModal(page, sheet, mobile);
  const closeOrNew = mobile
    ? modal.getByRole("button", { name: "New", exact: true })
    : modal.getByTestId("submit-cancel");
  await expect(modal).toBeVisible();
  await expect(
    modal.getByTestId("toast-message").filter({ hasText: "Archiving in progress" }),
  ).toHaveCount(0);
  await expect(toast).toHaveCount(1);
  await expect.poll(() => toast.boundingBox()).toEqual(before);
  const overlay = page.locator(`[data-slot="${mobile ? "drawer" : "dialog"}-overlay"]:visible`);
  const viewportStack = toast.locator("xpath=ancestor::div[@inert][1]");
  const [toastLayer, overlayLayer] = await Promise.all(
    [viewportStack, overlay].map((layer) =>
      layer.evaluate((element) => Number(getComputedStyle(element).zIndex)),
    ),
  );
  expect(toastLayer).toBeLessThan(overlayLayer);
  const dismiss = toast.locator("button");
  await dismiss.evaluate((button) => button.focus());
  await expect(dismiss).not.toBeFocused();
  await closeOrNew.click({ trial: true });
  await prCapture.screenshot(
    mobile ? "archive-toast-under-task-picker" : "archive-toast-at-page-corner",
    {
      caption: mobile
        ? "The phone Tasks drawer keeps its controls while the archive toast stays behind it."
        : "The archive toast stays in the page corner when Start Task opens.",
      fullPage: true,
    },
  );
  if (mobile) {
    const box = await modal.boundingBox();
    const viewport = page.viewportSize()!;
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(viewport.width);
    await page.keyboard.press("Escape");
  } else {
    await closeOrNew.click();
  }
  await expect(modal).toBeHidden();
  await expect
    .poll(() => dismiss.evaluate((button) => button.closest("[inert]") !== null))
    .toBe(false);
  await dismiss.click({ trial: true });
}
