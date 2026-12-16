import { expect, type BrowserContext } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import {
  addWorkspaceMember,
  capture,
  createSignedInContext,
  createTaskInWorkspace,
  createWorkspace,
  openOfficeTaskPage,
  removeWorkspaceMember,
  rosterPath,
  seedAccounts,
  setTaskAssignee,
  signInOwner,
  taskAssigneeId,
  waitForAssigneeUpdate,
  waitForRoster,
  type AssigneeIds,
} from "./task-assignees-helpers";

const TASK_TITLE = "Mobile office assignment task";

test.describe.serial("mobile Office task assignee controls", () => {
  let admin: BrowserContext;
  let ids: AssigneeIds;
  let workspaceId = "";
  let taskId = "";

  test.beforeAll(async ({ backend, browser }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "kandev-task-assignees-mobile.db"),
    });
    admin = await createSignedInContext(browser, backend, { mobile: true });
    ids = await seedAccounts(admin, backend);
    workspaceId = await createWorkspace(admin.request, backend.baseUrl, "Mobile Assignee Board");
    taskId = await createTaskInWorkspace(admin.request, backend.baseUrl, workspaceId, TASK_TITLE);
  });

  test.afterAll(async ({ backend }) => {
    await admin?.close();
    await backend.restart();
  });

  test("solo Office on a phone omits the row and keeps agent assignment", async ({
    backend,
    browser,
  }) => {
    const context = await createSignedInContext(browser, backend, { mobile: true });
    await signInOwner(context, backend);
    const page = await context.newPage();
    watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    expect((await rosterPromise).ids).toEqual([ids.ownerId]);
    await expect(page.getByText("Assigned to", { exact: true })).toHaveCount(0);
    await expect(page.getByTestId("human-assignee-picker-trigger")).toHaveCount(0);
    await expect(page.getByTestId("task-assignee-control")).toHaveCount(0);
    await expect(page.getByTestId("assignee-picker-trigger")).toBeVisible();
    await capture(page, "phone-solo-office", page.getByTestId("task-properties"));
    await context.close();
  });

  test("team Office on a phone searches self and selects a peer by touch", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    const context = await createSignedInContext(browser, backend, { mobile: true });
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    const roster = await rosterPromise;
    expect([...roster.ids].sort()).toEqual([ids.ownerId, ids.peerId].sort());
    await expect(page.getByText("Assigned to", { exact: true })).toBeVisible();
    const trigger = page.getByTestId("human-assignee-picker-trigger");
    await expect(trigger).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-label", "Unassigned");
    const triggerBox = await trigger.boundingBox();
    expect(triggerBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await capture(page, "phone-team-office", page.getByTestId("task-properties"));

    await trigger.tap();
    await expect(page.getByPlaceholder("Search people")).toBeVisible();
    await expect(page.getByRole("option")).toHaveCount(3);
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toBeVisible();
    const peerOption = page.getByRole("option", { name: "Bruno Costa" });
    await expect(peerOption).toBeVisible();
    const optionBox = await peerOption.boundingBox();
    expect(optionBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await capture(page, "phone-team-menu");

    const search = page.getByPlaceholder("Search people");
    await search.fill("Ferreira");
    await expect(page.getByRole("option", { name: "Assign to me" })).toBeVisible();
    await expect(page.getByRole("option")).toHaveCount(1);
    await expect(page.getByRole("option", { name: "Bruno Costa" })).toHaveCount(0);
    const selfSaved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/office/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const selfUpdated = waitForAssigneeUpdate(ws, taskId, ids.ownerId);
    await page.getByRole("option", { name: "Assign to me" }).tap();
    await Promise.all([selfSaved, selfUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(trigger).toContainText("Ana Ferreira");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.ownerId);

    await trigger.tap();
    await page.getByPlaceholder("Search people").fill("Bruno");
    await expect(peerOption).toBeVisible();
    const peerSaved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/office/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const peerUpdated = waitForAssigneeUpdate(ws, taskId, ids.peerId);
    await peerOption.tap();
    await Promise.all([peerSaved, peerUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(trigger).toContainText("Bruno Costa");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.peerId);

    const reloadRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await reloadRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(trigger).toContainText("Bruno Costa");
    await capture(page, "phone-team-assigned", page.getByTestId("task-properties"));
    await context.close();
  });

  test("former owner remains clearable on phone Office and focus stays usable", async ({
    backend,
    browser,
  }) => {
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.peerId);
    await removeWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    const context = await createSignedInContext(browser, backend, { mobile: true });
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    expect((await rosterPromise).ids).toEqual([ids.ownerId]);
    const trigger = page.getByTestId("human-assignee-picker-trigger");
    await expect(trigger).toHaveAttribute(
      "aria-label",
      new RegExp(`^Assigned to (${ids.peerId}|Bruno Costa)$`),
    );
    await expect(trigger).toBeVisible();
    const formerOwnerBox = await trigger.boundingBox();
    expect(formerOwnerBox).not.toBeNull();
    expect(formerOwnerBox!.x).toBeGreaterThanOrEqual(0);
    expect(formerOwnerBox!.x + formerOwnerBox!.width).toBeLessThanOrEqual(
      page.viewportSize()!.width + 1,
    );
    await capture(page, "phone-former-owner", page.getByTestId("task-properties"));
    await trigger.tap();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    const cleared = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/office/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const clearedUpdated = waitForAssigneeUpdate(ws, taskId, "");
    await page.getByRole("option", { name: "Unassigned" }).tap();
    await Promise.all([cleared, clearedUpdated]);
    await expect(page.getByText("Assigned to", { exact: true })).toHaveCount(0);
    await expect(page.getByTestId("human-assignee-picker-trigger")).toHaveCount(0);
    await expect
      .poll(() =>
        page.evaluate(() => {
          const active = document.activeElement as HTMLElement | null;
          return Boolean(
            active &&
            active !== document.body &&
            active.isConnected &&
            (active.tagName === "BUTTON" ||
              active.getAttribute("role") === "combobox" ||
              active.tagName === "INPUT" ||
              active.tagName === "A"),
          );
        }),
      )
      .toBe(true);
    await expect.poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId)).toBe("");
    await capture(page, "phone-cleared", page.getByTestId("task-properties"));

    const reloadRoster = waitForRoster(page, workspaceId);
    await page.reload();
    expect((await reloadRoster).ids).toEqual([ids.ownerId]);
    await expect(page.getByText("Assigned to", { exact: true })).toHaveCount(0);
    await expect(page.getByTestId("human-assignee-picker-trigger")).toHaveCount(0);
    await context.close();
  });

  test("recovery on phone Office preserves owner, rolls back rejected save and retries", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.peerId);
    const context = await createSignedInContext(browser, backend, { mobile: true });
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);
    const trigger = page.getByTestId("human-assignee-picker-trigger");

    let releaseFailure!: () => void;
    const failureGate = new Promise<void>((resolve) => {
      releaseFailure = resolve;
    });
    let rosterRequests = 0;
    await page.route(`**/api/v1/workspaces/${workspaceId}/task-assignees`, async (route) => {
      rosterRequests += 1;
      if (rosterRequests > 1) {
        await route.continue();
        return;
      }
      await failureGate;
      await route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({ error: "roster unavailable" }),
      });
    });
    const firstRequest = page.waitForRequest(
      (request) =>
        request.method() === "GET" && rosterPath(workspaceId).test(new URL(request.url()).pathname),
    );
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    await firstRequest;
    await expect(trigger).toHaveAttribute(
      "aria-label",
      new RegExp(`^Assigned to (${ids.peerId}|Bruno Costa)$`),
    );
    await capture(page, "phone-recovery-loading", page.getByTestId("task-properties"));
    await trigger.tap();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toHaveCount(0);
    await expect(page.getByRole("option", { name: "Bruno Costa" })).toHaveCount(0);
    await page.keyboard.press("Escape");

    const failedRead = waitForHttp(page, "GET", rosterPath(workspaceId), {
      predicate: (response) => response.status() === 503,
    });
    releaseFailure();
    await failedRead;
    await expect(trigger).toBeVisible();
    await expect(trigger).toHaveAttribute(
      "aria-label",
      new RegExp(`^Assigned to (${ids.peerId}|Bruno Costa)$`),
    );
    const triggerBox = await trigger.boundingBox();
    expect(triggerBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await capture(page, "phone-recovery-error", page.getByTestId("task-properties"));

    await page.unroute(`**/api/v1/workspaces/${workspaceId}/task-assignees`);
    const reopenedRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await reopenedRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");

    let patchAttempts = 0;
    await page.route(`**/api/v1/office/tasks/${taskId}`, async (route, request) => {
      if (request.method() === "PATCH" && patchAttempts === 0) {
        patchAttempts += 1;
        await route.fulfill({
          status: 400,
          contentType: "application/json",
          body: JSON.stringify({ error: "that person cannot see this workspace" }),
        });
        return;
      }
      await route.continue();
    });
    await trigger.tap();
    const refreshRoster = waitForHttp(page, "GET", rosterPath(workspaceId), {
      predicate: (response) => response.ok(),
    });
    await page.getByRole("option", { name: "Assign to me" }).tap();
    await refreshRoster;
    await expect(page.getByText("that person cannot see this workspace")).toBeVisible();
    await capture(page, "phone-recovery-rejected");
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(trigger).toContainText("Bruno Costa");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.peerId);

    await page.unroute(`**/api/v1/office/tasks/${taskId}`);
    await trigger.tap();
    const retried = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/office/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const retriedUpdated = waitForAssigneeUpdate(ws, taskId, ids.ownerId);
    await page.getByRole("option", { name: "Assign to me" }).tap();
    await Promise.all([retried, retriedUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(trigger).toContainText("Ana Ferreira");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.ownerId);
    await expect(page.getByText("that person cannot see this workspace")).toHaveCount(0, {
      timeout: 10_000,
    });
    await capture(page, "phone-recovery-retry", page.getByTestId("task-properties"));

    const finalRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await finalRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await context.close();
  });

  test("viewer-owned Office task keeps saved name and clear option while the roster is pending or fails", async ({
    backend,
    browser,
  }) => {
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.ownerId);
    const context = await createSignedInContext(browser, backend, { mobile: true });
    await signInOwner(context, backend);
    const page = await context.newPage();
    watchWs(page);
    const trigger = page.getByTestId("human-assignee-picker-trigger");

    let releaseFailure!: () => void;
    const failureGate = new Promise<void>((resolve) => {
      releaseFailure = resolve;
    });
    let rosterRequests = 0;
    await page.route(`**/api/v1/workspaces/${workspaceId}/task-assignees`, async (route) => {
      rosterRequests += 1;
      if (rosterRequests > 1) {
        await route.continue();
        return;
      }
      await failureGate;
      await route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({ error: "roster unavailable" }),
      });
    });
    const firstRequest = page.waitForRequest(
      (request) =>
        request.method() === "GET" && rosterPath(workspaceId).test(new URL(request.url()).pathname),
    );
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    await firstRequest;
    await expect(page.getByText("Assigned to", { exact: true })).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(trigger).toContainText("Ana Ferreira");
    await expect(trigger).not.toContainText("Unassigned");
    await capture(page, "phone-self-loading", page.getByTestId("task-properties"));
    await trigger.tap();
    await expect(page.getByRole("option")).toHaveCount(2);
    await expect(page.getByRole("option", { name: "Ana Ferreira" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toHaveCount(0);
    await page.keyboard.press("Escape");

    const failedRead = waitForHttp(page, "GET", rosterPath(workspaceId), {
      predicate: (response) => response.status() === 503,
    });
    releaseFailure();
    await failedRead;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(trigger).toContainText("Ana Ferreira");
    await expect(trigger).not.toContainText("Unassigned");
    await capture(page, "phone-self-error", page.getByTestId("task-properties"));
    await trigger.tap();
    await expect(page.getByRole("option")).toHaveCount(2);
    await expect(page.getByRole("option", { name: "Ana Ferreira" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toHaveCount(0);
    await page.keyboard.press("Escape");
    await page.unroute(`**/api/v1/workspaces/${workspaceId}/task-assignees`);
    const reopened = waitForRoster(page, workspaceId);
    await page.reload();
    await reopened;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(trigger).toContainText("Ana Ferreira");
    await expect(trigger).not.toContainText("Unassigned");
    await context.close();
  });
});
