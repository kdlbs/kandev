import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { writeFileSync } from "node:fs";
import { expect, test, type Locator, type Page, type Route } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { observeToasts } from "../../helpers/toast-observation";
import { SessionPage } from "../../pages/session-page";
import { AppSidebarPage } from "../../pages/app-sidebar-page";
import { waitForTaskList } from "./task-list-archive-helpers";

function setConfirmArchivePreference(api: ApiClient, value: boolean | undefined) {
  return api.saveUserSettings({ confirm_task_archive: value });
}

type ImmediateArchiveSurface = {
  page: Page;
  mobile: boolean;
  session: SessionPage;
  sheet: Locator;
  rows: () => Locator;
  targetRow: () => Locator;
  press: (locator: Locator) => Promise<void>;
  openPicker: () => Promise<void>;
  openArchive: () => Promise<void>;
};

function immediateArchiveSurface(page: Page, mobile: boolean): ImmediateArchiveSurface {
  const session = new SessionPage(page);
  const sheet = page.getByRole("dialog", { name: "Tasks", exact: true });
  const rows = () => (mobile ? sheet : session.sidebar).getByTestId("sidebar-task-item");
  const targetRow = () => rows().filter({ hasText: "Archive immediately" });
  const press = async (locator: Locator) => {
    if (mobile) await locator.tap();
    else await locator.click();
  };
  const openPicker = async () => {
    if (mobile && !(await sheet.isVisible())) await openPhoneTaskSwitcher(page);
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
  return { page, mobile, session, sheet, rows, targetRow, press, openPicker, openArchive };
}

async function expectPendingArchiveRow(surface: ImmediateArchiveSurface, navTaskId: string) {
  await expect(surface.targetRow()).toBeVisible();
  await expect(surface.targetRow()).toHaveAttribute("aria-busy", "true");
  await expect(surface.targetRow()).toHaveClass(/opacity-60/);
  await expect(surface.targetRow().getByTestId("task-state-removal-pending")).toBeVisible();
  await expect(surface.rows().filter({ hasText: "Keep selected" })).toBeInViewport();
  await expect(surface.page).toHaveURL(new RegExp(`/t/${navTaskId}$`));
}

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
  await setConfirmArchivePreference(api, true);
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const nav = await api.seedTask(seed.workspaceId, "Keep selected", taskOptions);
  const target = await api.seedTask(seed.workspaceId, "Archive immediately", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}/archive`;
  let pending: Route | null = null;
  const handler = (route: Route) => {
    pending = route;
  };
  await page.route(path, handler);
  const surface = immediateArchiveSurface(page, mobile);
  const viewport = mobile ? "phone" : "desktop";
  let observation: Awaited<ReturnType<typeof observeToasts>> | null = null;
  const readHistory = () => observation!.read();
  const expectQuiet = async () => {
    expect(await readHistory()).toEqual({ messages: [], announcements: [] });
  };
  try {
    await page.goto(`/t/${nav.task_id}`);
    await surface.session.waitForLoad();
    observation = await observeToasts(page);

    await surface.openArchive();
    await surface.press(page.getByRole("button", { name: "Cancel", exact: true }));
    await surface.openPicker();
    await expect(surface.targetRow()).toBeVisible();
    expect(pending).toBeNull();
    await expectQuiet();
    await page.screenshot({
      path: test.info().outputPath(`archive-cancelled-${viewport}.png`),
      fullPage: true,
    });

    await surface.openArchive();
    await surface.press(page.getByTestId("archive-task-confirm"));
    await expect.poll(() => pending !== null).toBe(true);
    if (mobile) await surface.openPicker();
    await expectPendingArchiveRow(surface, nav.task_id);
    await expect(page.getByTestId("toast-message")).toHaveCount(0);
    await expectQuiet();
    await options.prCapture.screenshot(`archive-progress-${mobile ? "mobile" : "desktop"}`, {
      caption: `A ${viewport} task archive keeps its pending row busy without a progress toast.`,
      fullPage: true,
    });
    await page.screenshot({
      path: test.info().outputPath(`archive-pending-${viewport}.png`),
      fullPage: true,
    });

    await checkPendingWithModal(page, surface.sheet, mobile);
    if (mobile) await surface.openPicker();
    await expectPendingArchiveRow(surface, nav.task_id);
    await expectQuiet();

    await pending!.fulfill({
      status: 409,
      contentType: "application/json",
      body: JSON.stringify({ error: "Archive unavailable" }),
    });
    pending = null;
    if (mobile) {
      await surface.openPicker();
      const alert = page.getByTestId("mobile-task-action-error");
      await expect(alert).toBeVisible();
      await expect(alert).toContainText("Failed to archive task");
      await expect(
        page.getByRole("alert").filter({ hasText: "Failed to archive task" }),
      ).toBeVisible();
      writeFileSync(
        test.info().outputPath("archive-action-error-phone.json"),
        JSON.stringify(
          {
            role: await alert.getAttribute("role"),
            text: ((await alert.textContent()) ?? "").replace(/\s+/g, " ").trim(),
            visible: await alert.isVisible(),
          },
          null,
          2,
        ),
      );
      await expect.poll(async () => (await readHistory()).messages).toEqual([]);
    } else {
      await expect(
        page.getByTestId("toast-message").getByText("Failed to archive task", { exact: true }),
      ).toBeVisible();
      await expect
        .poll(async () => (await readHistory()).messages)
        .toEqual(["Failed to archive task"]);
      await expect
        .poll(async () => (await readHistory()).announcements)
        .toContain("Failed to archive task");
    }
    await expect(surface.targetRow()).toBeVisible();
    await expect(surface.targetRow()).not.toHaveAttribute("aria-busy");
    await expect(surface.targetRow().getByTestId("task-state-removal-pending")).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));
    await page.screenshot({
      path: test.info().outputPath(`archive-rejected-${viewport}.png`),
      fullPage: true,
    });

    const messagesBeforeSuccess = (await readHistory()).messages;
    await surface.openArchive();
    await surface.press(page.getByTestId("archive-task-confirm"));
    await expect.poll(() => pending !== null).toBe(true);
    await expect.poll(async () => (await readHistory()).messages).toEqual(messagesBeforeSuccess);
    const modal = await openArchiveModal(page, surface.sheet, mobile);
    await expect(page.getByTestId("mobile-task-action-error")).toHaveCount(0);
    if (mobile) {
      await expect(surface.targetRow()).toHaveAttribute("aria-busy", "true");
      await expect(surface.targetRow().getByTestId("task-state-removal-pending")).toBeVisible();
    }
    const modalAction = mobile
      ? modal.getByRole("button", { name: "New", exact: true })
      : modal.getByTestId("submit-cancel");
    await modalAction.focus();
    await expect(modalAction).toBeFocused();
    const settled = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        response.url().includes(`/api/v1/tasks/${target.task_id}/archive`) &&
        response.ok(),
    );
    await pending!.continue();
    pending = null;
    await settled;
    await expect.poll(async () => (await api.getTask(target.task_id)).archived_at).toBeTruthy();
    await expect.poll(async () => (await readHistory()).messages).toEqual(messagesBeforeSuccess);
    const successHistory = await readHistory();
    expect(
      successHistory.announcements.filter((text) => text !== "Failed to archive task"),
    ).toEqual([]);
    await expect(modal).toBeVisible();
    await expect(modalAction).toBeFocused();
    await expect(modal.getByTestId("toast-message")).toHaveCount(0);
    if (mobile) await expect(surface.targetRow()).toHaveCount(0);
    await options.prCapture.screenshot(`archive-complete-${viewport}-page`, {
      caption: "Archive completion updates the task list without a success toast.",
    });
    await page.screenshot({
      path: test.info().outputPath(`archive-settled-${viewport}.png`),
      fullPage: true,
    });
    if (!mobile) {
      await modal.getByTestId("submit-cancel").click();
      await expect(modal).toBeHidden();
    }
    await expect(surface.targetRow()).toHaveCount(0);
    if (observation) {
      writeFileSync(
        test.info().outputPath(`archive-toast-history-${viewport}.json`),
        JSON.stringify(await observation.read(), null, 2),
      );
    }
  } finally {
    if (observation) await observation.dispose().catch(() => undefined);
    if (pending) await (pending as Route).abort();
    await page.unroute(path, handler);
    await setConfirmArchivePreference(api, baseline);
  }
}

async function openArchiveModal(page: Page, sheet: Locator, mobile: boolean) {
  if (mobile) {
    if (!(await sheet.isVisible())) await openPhoneTaskSwitcher(page);
  } else {
    await new AppSidebarPage(page).expandNavigationIfCollapsed();
    await page.getByTestId("create-task-button").first().click();
  }
  const modal = mobile ? sheet : page.getByTestId("create-task-dialog");
  await expect(modal).toBeVisible();
  return modal;
}

// @covers AC-TASKS-REMOVAL-NAVIGATION-004.1
async function checkPendingWithModal(page: Page, sheet: Locator, mobile: boolean) {
  const modal = await openArchiveModal(page, sheet, mobile);
  const modalAction = mobile
    ? modal.getByRole("button", { name: "New", exact: true })
    : modal.getByTestId("submit-cancel");
  await expect(modal).toBeVisible();
  await expect(modal.getByTestId("toast-message")).toHaveCount(0);
  await modalAction.focus();
  await expect(modalAction).toBeFocused();
  if (mobile) {
    await page.keyboard.press("Escape");
    await expect(modal).toBeHidden();
  } else {
    await modalAction.click();
    await expect(modal).toBeHidden();
  }
}

// @covers AC-TASKS-REMOVAL-NAVIGATION-004.2
export async function checkLateArchiveFailureAfterNavigation(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
}) {
  const { page, api, seed } = options;
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const target = await api.seedTask(seed.workspaceId, "Late archive target", taskOptions);
  const destination = await api.seedTask(seed.workspaceId, "Late archive destination", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}/archive`;
  let pending: Route | null = null;
  const handler = (route: Route) => {
    pending = route;
  };
  await page.route(path, handler);
  let observation: Awaited<ReturnType<typeof observeToasts>> | null = null;
  try {
    await page.goto("/tasks?group=none");
    await expect(page.getByTestId("mobile-tasks-list-scroll")).toBeVisible();
    const rows = () => page.getByTestId("sidebar-task-item");
    const targetRow = () => rows().filter({ hasText: "Late archive target" });
    const destinationRow = () => rows().filter({ hasText: "Late archive destination" });
    await expect(targetRow()).toBeVisible();
    await expect(destinationRow()).toBeVisible();
    observation = await observeToasts(page);

    await targetRow().getByRole("button", { name: "Task actions" }).tap();
    await page
      .getByTestId("sidebar-task-action-sheet")
      .getByRole("button", { name: "Archive", exact: true })
      .tap();
    await page.getByTestId("archive-task-confirm").tap();
    await expect.poll(() => pending !== null).toBe(true);

    await destinationRow().tap();
    await expect(page).toHaveURL(new RegExp(`/t/${destination.task_id}(?:[?#]|$)`));
    await expect(page.getByTestId("mobile-task-picker-trigger")).toBeVisible();
    await expect.poll(async () => (await observation!.read()).messages).toEqual([]);

    await pending!.fulfill({
      status: 409,
      contentType: "application/json",
      body: JSON.stringify({ error: "Archive unavailable" }),
    });
    pending = null;
    await expect(
      page.getByTestId("toast-message").getByText("Failed to archive task", { exact: true }),
    ).toBeVisible();
    await expect
      .poll(async () => (await observation!.read()).messages)
      .toEqual(["Failed to archive task"]);
    await expect
      .poll(async () => (await observation!.read()).announcements)
      .toContain("Failed to archive task");
    expect((await api.getTask(target.task_id)).archived_at).toBeFalsy();
  } finally {
    if (observation) await observation.dispose().catch(() => undefined);
    if (pending) await (pending as Route).abort();
    await page.unroute(path, handler);
  }
}

// @covers AC-TASKS-REMOVAL-NAVIGATION-004.1, AC-TASKS-REMOVAL-NAVIGATION-004.2
export async function checkTasksPageArchive(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  prCapture: PrAssetCapture;
}) {
  const { page, api, seed, prCapture } = options;
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const keep = await api.seedTask(seed.workspaceId, "Listing keep task", taskOptions);
  const target = await api.seedTask(seed.workspaceId, "Listing archive target", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}/archive`;
  let pending: Route | null = null;
  const handler = (route: Route) => {
    pending = route;
  };
  await page.route(path, handler);
  let observation: Awaited<ReturnType<typeof observeToasts>> | null = null;
  try {
    await page.goto(`/tasks?group=none`);
    const rowTitle = (title: string) =>
      page.getByTestId("tasks-list-row-title").filter({ hasText: title });
    await expect(rowTitle("Listing keep task")).toBeVisible();
    await expect(rowTitle("Listing archive target")).toBeVisible();
    observation = await observeToasts(page);

    const targetRow = page
      .getByTestId("tasks-list-row")
      .filter({ has: rowTitle("Listing archive target") });
    await targetRow.getByRole("button", { name: "Archive task", exact: true }).click();
    await expect(page.getByTestId("archive-task-confirm")).toBeVisible();
    await page.getByTestId("archive-task-confirm").click();
    await expect.poll(() => pending !== null).toBe(true);

    await expect(page.getByTestId("toast-message")).toHaveCount(0);
    expect(await observation.read()).toEqual({ messages: [], announcements: [] });
    await prCapture.screenshot("listing-archive-pending", {
      caption: "The desktop Tasks list keeps the pending archive row without a progress toast.",
    });
    await page.screenshot({
      path: test.info().outputPath("listing-archive-pending.png"),
      fullPage: true,
    });

    const refreshed = waitForTaskList(page, "active");
    await pending!.continue();
    pending = null;
    await refreshed;
    await expect.poll(async () => (await api.getTask(target.task_id)).archived_at).toBeTruthy();
    await expect.poll(async () => (await observation!.read()).messages).toEqual([]);
    await expect.poll(async () => (await observation!.read()).announcements).toEqual([]);
    await expect(rowTitle("Listing archive target")).toHaveCount(0);
    await expect(rowTitle("Listing keep task")).toBeVisible();
    await expect(page.getByTestId("toast-message")).toHaveCount(0);
    await prCapture.screenshot("listing-archive-settled", {
      caption: "The desktop Tasks list refreshes after archive without a success toast.",
    });
    await page.screenshot({
      path: test.info().outputPath("listing-archive-settled.png"),
      fullPage: true,
    });
    expect((await api.getTask(keep.task_id)).archived_at).toBeFalsy();
    writeFileSync(
      test.info().outputPath("listing-archive-toast-history.json"),
      JSON.stringify(await observation.read(), null, 2),
    );
  } finally {
    if (observation) await observation.dispose().catch(() => undefined);
    if (pending) await (pending as Route).abort();
    await page.unroute(path, handler);
  }
}
