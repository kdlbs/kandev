import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { writeFileSync } from "node:fs";
import { expect, test, type Page, type Route } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { observeToasts, type ToastObservation } from "../../helpers/toast-observation";
import { SessionPage } from "../../pages/session-page";

function isTaskDeleteAnnouncement(text: string) {
  return text === "Failed to delete task" || text.startsWith("Deleted ");
}

async function readTaskDeleteFeedback(observation: ToastObservation) {
  const state = await observation.read();
  return { ...state, announcements: state.announcements.filter(isTaskDeleteAnnouncement) };
}

// @covers AC-TASKS-REMOVAL-NAVIGATION-002.4
export async function checkLateDeleteFailureAfterNavigation(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
}) {
  const { page, api, seed } = options;
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const target = await api.seedTask(seed.workspaceId, "Late delete target", taskOptions);
  const destination = await api.seedTask(seed.workspaceId, "Late delete destination", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}*`;
  let pending: Route | null = null;
  const handler = async (route: Route) => {
    if (route.request().method() !== "DELETE") return route.continue();
    pending = route;
  };
  await page.route(path, handler);
  let observation: Awaited<ReturnType<typeof observeToasts>> | null = null;
  try {
    await page.goto("/tasks?group=none");
    await expect(page.getByTestId("mobile-tasks-list-scroll")).toBeVisible();
    const rows = () => page.getByTestId("sidebar-task-item");
    const targetRow = () => rows().filter({ hasText: "Late delete target" });
    const destinationRow = () => rows().filter({ hasText: "Late delete destination" });
    await expect(targetRow()).toBeVisible();
    await expect(destinationRow()).toBeVisible();
    observation = await observeToasts(page);

    await targetRow().getByRole("button", { name: "Task actions" }).tap();
    await page
      .getByTestId("sidebar-task-action-sheet")
      .getByRole("button", { name: "Delete", exact: true })
      .tap();
    const dialog = page.getByRole("alertdialog");
    const confirm = dialog.getByRole("button", { name: "Delete", exact: true });
    await expect(confirm).toBeEnabled();
    await confirm.tap();
    await expect.poll(() => pending !== null).toBe(true);
    await expect(dialog).toBeHidden();

    await destinationRow().tap();
    await expect(page).toHaveURL(new RegExp(`/t/${destination.task_id}(?:[?#]|$)`));
    await expect(page.getByTestId("mobile-task-picker-trigger")).toBeVisible();
    await expect.poll(async () => (await observation!.read()).messages).toEqual([]);

    await pending!.fulfill({
      status: 409,
      contentType: "application/json",
      body: JSON.stringify({ error: "Delete unavailable" }),
    });
    pending = null;
    await expect(
      page.getByTestId("toast-message").getByText("Failed to delete task", { exact: true }),
    ).toBeVisible();
    await expect
      .poll(async () => (await observation!.read()).messages)
      .toEqual(["Failed to delete task"]);
    await expect
      .poll(async () => (await observation!.read()).announcements)
      .toContain("Failed to delete task");
    expect((await api.getTask(target.task_id)).id).toBe(target.task_id);
  } finally {
    if (observation) await observation.dispose().catch(() => undefined);
    if (pending) await (pending as Route).abort();
    await page.unroute(path, handler);
  }
}

// @covers AC-TASKS-REMOVAL-NAVIGATION-005.1, AC-TASKS-REMOVAL-NAVIGATION-005.2, AC-TASKS-REMOVAL-NAVIGATION-002.4
export async function checkImmediateDelete(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  mobile: boolean;
}) {
  const { page, api, seed, mobile } = options;
  const taskOptions = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const nav = await api.seedTask(seed.workspaceId, "Keep selected", taskOptions);
  const target = await api.seedTask(seed.workspaceId, "Delete target", taskOptions);
  const path = `**/api/v1/tasks/${target.task_id}*`;
  let pending: Route | null = null;
  let deleteRequests = 0;
  const refreshPath = `**/api/v1/workspaces/${seed.workspaceId}/sidebar/query*`;
  // Covered inventories render locally; block any server replacement when one is needed.
  const holdRefresh = () => undefined;
  const handler = async (route: Route) => {
    if (route.request().method() !== "DELETE") return route.continue();
    deleteRequests += 1;
    pending = route;
  };
  await page.route(path, handler);
  const session = new SessionPage(page);
  const sheet = page.getByRole("dialog", { name: "Tasks", exact: true });
  const rows = () => (mobile ? sheet : session.sidebar).getByTestId("sidebar-task-item");
  const targetRow = () => rows().filter({ hasText: "Delete target" });
  const openPicker = async () => {
    if (mobile && !(await sheet.isVisible())) await openPhoneTaskSwitcher(page);
  };
  const openDelete = async () => {
    await openPicker();
    await expect(targetRow()).toHaveCount(1);
    if (mobile) {
      await targetRow().getByRole("button", { name: "Task actions" }).tap();
      await page
        .getByTestId("sidebar-task-action-sheet")
        .getByRole("button", { name: "Delete", exact: true })
        .tap();
      await expect(sheet).toBeHidden();
    } else {
      await targetRow().click({ button: "right" });
      await page.getByRole("menuitem", { name: "Delete", exact: true }).click();
    }
  };
  const confirmDelete = async () => {
    const button = page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Delete", exact: true });
    await expect(button).toBeEnabled();
    if (mobile) await button.tap();
    else await button.click();
    await expect.poll(() => pending !== null).toBe(true);
    await expect(page.getByRole("alertdialog")).toBeHidden();
    if (mobile) await openPhoneTaskSwitcher(page);
    await expect(targetRow()).toHaveAttribute("aria-busy", "true");
    await expect(targetRow()).toHaveAttribute("aria-disabled", "true");
    await expect(targetRow()).toHaveClass(/opacity-60/);
    await expect(targetRow().getByTestId("task-state-removal-pending")).toBeVisible();
    await expect(targetRow()).toBeInViewport({ ratio: 1 });
    await expect(rows().filter({ hasText: "Keep selected" })).not.toHaveAttribute("aria-busy");
    // The row is aria-disabled, so use DOM activation to exercise its own guard.
    await targetRow().evaluate((row: HTMLElement) => row.click());
    await targetRow().focus();
    await page.keyboard.press("Enter");
    await page.keyboard.press("Space");
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));
  };
  let observation: Awaited<ReturnType<typeof observeToasts>> | null = null;
  try {
    await page.goto(`/t/${nav.task_id}`);
    await session.waitForLoad();
    observation = await observeToasts(page);
    await openDelete();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Cancel", exact: true })
      .click();
    await openPicker();
    await dwell(page, 150, "negative-assertion", "Cancelling delete must not issue a mutation");
    expect(deleteRequests).toBe(0);
    await expect(targetRow()).not.toHaveAttribute("aria-busy");
    expect(await readTaskDeleteFeedback(observation)).toEqual({ messages: [], announcements: [] });

    await openDelete();
    await confirmDelete();
    expect(await readTaskDeleteFeedback(observation)).toEqual({ messages: [], announcements: [] });
    await page.screenshot({
      animations: "disabled",
      path: test.info().outputPath(`delete-pending-${mobile ? "phone" : "desktop"}.png`),
    });
    await pending!.fulfill({
      status: 409,
      contentType: "application/json",
      body: JSON.stringify({ error: "Delete unavailable" }),
    });
    pending = null;
    await expect(targetRow()).not.toHaveAttribute("aria-busy");
    await expect(targetRow().getByTestId("task-state-removal-pending")).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));
    if (mobile) {
      const alert = page.getByTestId("mobile-task-action-error");
      await expect(alert).toBeVisible();
      await expect(alert).toContainText("Failed to delete task");
      await expect(
        page.getByRole("alert").filter({ hasText: "Failed to delete task" }),
      ).toBeVisible();
      writeFileSync(
        test.info().outputPath("delete-action-error-phone.json"),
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
      await expect.poll(async () => (await observation!.read()).messages).toEqual([]);
    } else {
      await expect(
        page.getByTestId("toast-message").getByText("Failed to delete task", { exact: true }),
      ).toBeVisible();
      await expect
        .poll(async () => (await observation!.read()).messages)
        .toEqual(["Failed to delete task"]);
    }
    await page.screenshot({
      animations: "disabled",
      path: test.info().outputPath(`delete-rejected-${mobile ? "phone" : "desktop"}.png`),
    });

    const messagesBeforeSuccess = (await observation.read()).messages;
    await openDelete();
    await confirmDelete();
    await page.route(refreshPath, holdRefresh);
    const deletion = page.waitForResponse(
      (response) =>
        response.request().method() === "DELETE" &&
        response.url().includes(`/api/v1/tasks/${target.task_id}`),
    );
    await pending!.continue();
    pending = null;
    expect((await deletion).ok()).toBe(true);
    await expect(targetRow()).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`/t/${nav.task_id}$`));
    await expect
      .poll(async () => (await observation!.read()).messages)
      .toEqual(messagesBeforeSuccess);
    const settledHistory = await observation.read();
    expect(settledHistory.messages).toEqual(messagesBeforeSuccess);
    expect(settledHistory.announcements.filter((text) => text.startsWith("Deleted "))).toEqual([]);
    await expect(page.getByTestId("mobile-task-action-error")).toHaveCount(0);
    await page.screenshot({
      animations: "disabled",
      path: test.info().outputPath(`delete-settled-${mobile ? "phone" : "desktop"}.png`),
    });
    writeFileSync(
      test.info().outputPath(`delete-toast-history-${mobile ? "phone" : "desktop"}.json`),
      JSON.stringify(await observation.read(), null, 2),
    );
  } finally {
    if (observation) await observation.dispose().catch(() => undefined);
    if (!page.isClosed()) {
      if (pending) await (pending as Route).abort();
      await page.unroute(path, handler);
      await page.unroute(refreshPath, holdRefresh);
    }
  }
}
