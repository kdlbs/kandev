import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { KanbanPage } from "../../pages/kanban-page";

export const LONG_SUMMARY_DESCRIPTION = Array.from(
  { length: 10 },
  (_, index) =>
    `Paragraph ${index + 1}: this deliberately long task description exists to force the board snapshot into the bounded summary projection while preserving every byte for the canonical edit read.`,
).join("\n\n");

export async function seedLongDescriptionTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
) {
  return apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    description: LONG_SUMMARY_DESCRIPTION,
  });
}

export function editTaskDialog(page: Page) {
  return page.getByTestId("create-task-dialog");
}

export async function openDesktopEditFromBoard(page: Page, taskId: string) {
  const kanban = new KanbanPage(page);
  await kanban.openTaskActionsMenu(taskId);
  await page.getByRole("menuitem", { name: "Edit", exact: true }).click();
  const dialog = editTaskDialog(page);
  await expect(dialog).toBeVisible();
  return dialog;
}

export async function openMobileEditFromDrawer(page: Page, taskId: string) {
  await openPhoneTaskSwitcher(page);
  const drawer = page.getByRole("dialog", { name: "Tasks" });
  const row = drawer.locator(`[data-task-row-id="${taskId}"]`);
  await expect(row).toHaveCount(1);
  await row.getByRole("button", { name: "Task actions", exact: true }).tap();
  await page
    .getByTestId("sidebar-task-action-sheet")
    .getByRole("button", { name: "Edit", exact: true })
    .tap();
  await expect(drawer).toBeHidden();
  const dialog = editTaskDialog(page);
  await expect(dialog).toBeVisible();
  return dialog;
}

export async function blockCanonicalTaskReads(page: Page, taskId: string) {
  const canonicalPath = `/api/v1/tasks/${taskId}`;
  let reads = 0;
  await page.route(`**/api/v1/tasks/${taskId}`, (route) => {
    const request = route.request();
    if (request.method() !== "GET" || new URL(request.url()).pathname !== canonicalPath) {
      return route.continue();
    }
    // The edit-dependency projection reads the same endpoint. Its effect runs
    // before hydration, so let the first read settle while every canonical
    // hydration attempt fails.
    reads += 1;
    return reads === 1 ? route.continue() : route.abort();
  });
}

export async function allowCanonicalTaskReads(page: Page, taskId: string) {
  await page.unroute(`**/api/v1/tasks/${taskId}`);
}

export async function retryHydration(page: Page, dialog: ReturnType<typeof editTaskDialog>) {
  await expect(page.getByTestId("edit-task-hydration-error")).toBeVisible();
  await page.getByTestId("edit-task-hydration-retry").click();
  await expect(page.getByTestId("edit-task-hydration-error")).toHaveCount(0);
  await expect(dialog.getByTestId("task-description-input")).toHaveValue(LONG_SUMMARY_DESCRIPTION);
}

export async function saveTitleOnly(
  page: Page,
  dialog: ReturnType<typeof editTaskDialog>,
  taskId: string,
  title: string,
  mobile: boolean,
) {
  await dialog.getByTestId("task-title-input").fill(title);
  await expect(page.getByTestId("edit-task-hydration-loading")).toHaveCount(0);
  await expect(page.getByTestId("edit-task-hydration-error")).toHaveCount(0);
  await expect(page.getByTestId("task-edit-dependencies-loading")).toHaveCount(0);
  const requestPromise = page.waitForRequest(
    (request) =>
      request.method() === "PATCH" && new URL(request.url()).pathname === `/api/v1/tasks/${taskId}`,
  );
  if (mobile) {
    const update = dialog.getByRole("button", { name: "Update", exact: true });
    const submit = (await update.count()) > 0 ? update : await phoneTaskCreationAction(dialog);
    await expect(submit).toBeEnabled();
    await submit.tap();
  } else {
    await dialog.getByTestId("submit-start-agent-chevron").click();
    const alt = page.getByTestId("submit-create-without-agent");
    await expect(alt).toBeEnabled();
    await alt.click();
  }
  const request = await requestPromise;
  expect(request.postDataJSON()).not.toHaveProperty("description");
  await expect(dialog).toHaveCount(0);
}

export async function expectSummarySnapshotWire(
  page: Page,
  backendBaseURL: string,
  workflowId: string,
) {
  const response = await page.request.get(
    `${backendBaseURL}/api/v1/workflows/${workflowId}/snapshot?view=summary`,
    { headers: { "Accept-Encoding": "gzip" } },
  );
  expect(response.ok()).toBe(true);
  expect(response.headers()["content-encoding"] ?? "").toContain("gzip");
  expect(response.headers()["vary"] ?? "").toContain("Accept-Encoding");
  const snapshot = (await response.json()) as {
    tasks: Array<{ projection?: string; description_truncated?: boolean; description?: string }>;
  };
  expect(snapshot.tasks.length).toBeGreaterThan(0);
  expect(
    snapshot.tasks.every(
      (task) => task.projection === "summary" && Array.from(task.description ?? "").length <= 512,
    ),
  ).toBe(true);
  expect(snapshot.tasks.some((task) => task.description_truncated === true)).toBe(true);
}
