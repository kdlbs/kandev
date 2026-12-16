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
  openTaskPage,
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

const TASK_TITLE = "Team assignment task";
const OTHER_TASK_TITLE = "Reopen navigation task";

test.describe.serial("task assignee eligibility and control", () => {
  let admin: BrowserContext;
  let ids: AssigneeIds;
  let workspaceId = "";
  let taskId = "";

  test.beforeAll(async ({ backend, browser }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "kandev-task-assignees-desktop.db"),
    });
    admin = await createSignedInContext(browser, backend);
    ids = await seedAccounts(admin, backend);
    workspaceId = await createWorkspace(admin.request, backend.baseUrl, "Assignee Board");
    taskId = await createTaskInWorkspace(admin.request, backend.baseUrl, workspaceId, TASK_TITLE);
    await createTaskInWorkspace(admin.request, backend.baseUrl, workspaceId, OTHER_TASK_TITLE);
  });

  test.afterAll(async ({ backend }) => {
    await admin?.close();
    await backend.restart();
  });

  test("solo workspace hides the desktop control and Office row after the roster settles", async ({
    backend,
    browser,
  }) => {
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openTaskPage(page, taskId, TASK_TITLE);
    const roster = await rosterPromise;
    expect(roster.ids).toEqual([ids.ownerId]);

    await expect(page.getByTestId("task-assignee-control")).toHaveCount(0);
    await expect(page.locator('[aria-label="Assigned to"]:visible')).toHaveCount(0);
    await expect(page.getByTestId("task-topbar")).toBeVisible();
    await capture(page, "desktop-solo-topbar", page.getByTestId("task-topbar"));

    const officeRoster = waitForRoster(page, workspaceId);
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    expect((await officeRoster).ids).toEqual([ids.ownerId]);
    await expect(page.getByText("Assigned to", { exact: true })).toHaveCount(0);
    await expect(page.getByTestId("human-assignee-picker-trigger")).toHaveCount(0);
    await expect(page.getByTestId("assignee-picker-trigger")).toBeVisible();
    await capture(page, "desktop-office-solo", page.getByTestId("task-properties"));
    await context.close();
  });

  test("team workspace shows unique options, assigns self, then selects a peer by keyboard", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openTaskPage(page, taskId, TASK_TITLE);
    const roster = await rosterPromise;
    expect([...roster.ids].sort()).toEqual([ids.ownerId, ids.peerId].sort());
    expect(roster.ids).not.toContain(ids.unrelatedId);

    const trigger = page.getByTestId("task-assignee-control");
    await expect(trigger).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-label", "Unassigned");
    await expect(page.getByTestId("task-assignee-add-icon")).toBeVisible();
    await expect(page.getByTestId("task-assignee-avatar")).toHaveCount(0);
    await capture(page, "desktop-team-unassigned", page.getByTestId("task-topbar"));

    await trigger.hover();
    await expect(
      page.locator('[data-slot="tooltip-content"]:not([data-state="closed"])'),
    ).toContainText("Unassigned");

    await trigger.click();
    await expect(page.getByPlaceholder("Search people")).toBeVisible();
    await expect(page.getByRole("option")).toHaveCount(3);
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Bruno Costa" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Ana Ferreira" })).toHaveCount(0);
    await capture(page, "desktop-team-menu");

    const search = page.getByPlaceholder("Search people");
    await search.fill("Ferreira");
    await expect(page.getByRole("option", { name: "Assign to me" })).toBeVisible();
    await expect(page.getByRole("option")).toHaveCount(1);
    await expect(page.getByRole("option", { name: "Bruno Costa" })).toHaveCount(0);
    const selfSaved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const selfUpdated = waitForAssigneeUpdate(ws, taskId, ids.ownerId);
    await page.getByRole("option", { name: "Assign to me" }).click();
    await Promise.all([selfSaved, selfUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("AF");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.ownerId);
    await capture(page, "desktop-team-self", page.getByTestId("task-topbar"));

    await trigger.hover();
    await expect(
      page.locator('[data-slot="tooltip-content"]:not([data-state="closed"])'),
    ).toContainText("Assigned to Ana Ferreira");
    await trigger.click();
    await page.getByPlaceholder("Search people").fill("Bruno");
    await expect(page.getByRole("option", { name: "Bruno Costa" })).toBeVisible();
    const peerSaved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const peerUpdated = waitForAssigneeUpdate(ws, taskId, ids.peerId);
    await page.keyboard.press("Enter");
    await Promise.all([peerSaved, peerUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("BC");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.peerId);

    const reloadRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await reloadRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("BC");
    await capture(page, "desktop-team-assigned", page.getByTestId("task-topbar"));

    const officeRoster = waitForRoster(page, workspaceId);
    await openOfficeTaskPage(page, taskId, TASK_TITLE);
    await officeRoster;
    await expect(page.getByText("Assigned to", { exact: true })).toBeVisible();
    const officeTrigger = page.getByTestId("human-assignee-picker-trigger");
    await expect(officeTrigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(officeTrigger).toContainText("Bruno Costa");
    await capture(page, "desktop-office-team", page.getByTestId("task-properties"));
    await officeTrigger.click();
    await page.getByPlaceholder("Search people").fill("Ana");
    await expect(page.getByRole("option", { name: "Assign to me" })).toBeVisible();
    const officeSaved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/office/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const officeUpdated = waitForAssigneeUpdate(ws, taskId, ids.ownerId);
    await page.getByRole("option", { name: "Assign to me" }).click();
    await Promise.all([officeSaved, officeUpdated]);
    await expect(officeTrigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(officeTrigger).toContainText("Ana Ferreira");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.ownerId);

    const officeReloadRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await officeReloadRoster;
    await expect(officeTrigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(officeTrigger).toContainText("Ana Ferreira");
    await context.close();
  });

  test("former owner stays readable and clear removes the desktop control with focus recovery", async ({
    backend,
    browser,
  }) => {
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.peerId);
    await removeWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openTaskPage(page, taskId, TASK_TITLE);
    expect((await rosterPromise).ids).toEqual([ids.ownerId]);
    const trigger = page.getByTestId("task-assignee-control");
    await expect(trigger).toHaveAttribute(
      "aria-label",
      new RegExp(`^Assigned to (${ids.peerId}|Bruno Costa)$`),
    );
    await expect(trigger).toBeVisible();
    await capture(page, "desktop-former-owner", page.getByTestId("task-topbar"));
    await trigger.click();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    const cleared = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const clearedUpdated = waitForAssigneeUpdate(ws, taskId, "");
    await page.getByRole("option", { name: "Unassigned" }).click();
    await Promise.all([cleared, clearedUpdated]);
    await expect(page.getByTestId("task-assignee-control")).toHaveCount(0);
    await expect
      .poll(() =>
        page.evaluate(() => {
          const active = document.activeElement as HTMLElement | null;
          return Boolean(
            active &&
            active !== document.body &&
            active.isConnected &&
            active.closest('[data-testid="task-topbar"]'),
          );
        }),
      )
      .toBe(true);
    await expect.poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId)).toBe("");
    await capture(page, "desktop-cleared", page.getByTestId("task-topbar"));

    const reloadRoster = waitForRoster(page, workspaceId);
    await page.reload();
    expect((await reloadRoster).ids).toEqual([ids.ownerId]);
    await expect(page.getByTestId("task-assignee-control")).toHaveCount(0);
    await context.close();
  });

  test("recovery preserves the saved owner through loading, failed read and rejected save", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.peerId);
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);
    const trigger = page.getByTestId("task-assignee-control");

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
    await openTaskPage(page, taskId, TASK_TITLE);
    await firstRequest;
    await expect(trigger).toHaveAttribute(
      "aria-label",
      new RegExp(`^Assigned to (${ids.peerId}|Bruno Costa)$`),
    );
    await capture(page, "desktop-recovery-loading", page.getByTestId("task-topbar"));
    await trigger.click();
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
    await capture(page, "desktop-recovery-error", page.getByTestId("task-topbar"));

    await page.unroute(`**/api/v1/workspaces/${workspaceId}/task-assignees`);
    const otherRoster = waitForRoster(page, workspaceId);
    await page.getByTestId("sidebar-task-item").filter({ hasText: OTHER_TASK_TITLE }).click();
    await expect(page.getByTestId("task-topbar-title")).toHaveText(OTHER_TASK_TITLE);
    await otherRoster;
    const reopenedRoster = waitForRoster(page, workspaceId);
    await page.getByTestId("sidebar-task-item").filter({ hasText: TASK_TITLE }).click();
    await expect(page.getByTestId("task-topbar-title")).toHaveText(TASK_TITLE);
    await reopenedRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");

    let patchAttempts = 0;
    await page.route(`**/api/v1/tasks/${taskId}`, async (route, request) => {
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
    await trigger.click();
    const refreshRoster = waitForHttp(page, "GET", rosterPath(workspaceId), {
      predicate: (response) => response.ok(),
    });
    await page.getByRole("option", { name: "Assign to me" }).click();
    await refreshRoster;
    await expect(page.getByText("that person cannot see this workspace")).toBeVisible();
    await capture(page, "desktop-recovery-rejected");
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.peerId);

    await page.unroute(`**/api/v1/tasks/${taskId}`);
    await trigger.click();
    const retried = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const retriedUpdated = waitForAssigneeUpdate(ws, taskId, ids.ownerId);
    await page.getByRole("option", { name: "Assign to me" }).click();
    await Promise.all([retried, retriedUpdated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect
      .poll(() => taskAssigneeId(admin.request, backend.baseUrl, taskId))
      .toBe(ids.ownerId);
    await expect(page.getByText("that person cannot see this workspace")).toHaveCount(0, {
      timeout: 10_000,
    });
    await capture(page, "desktop-recovery-retry", page.getByTestId("task-topbar"));

    const finalRoster = waitForRoster(page, workspaceId);
    await page.reload();
    await finalRoster;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await context.close();
  });

  test("viewer-owned task keeps saved avatar and clear option while the roster is pending or fails", async ({
    backend,
    browser,
  }) => {
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.ownerId);
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    watchWs(page);
    const trigger = page.getByTestId("task-assignee-control");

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
    await openTaskPage(page, taskId, TASK_TITLE);
    await firstRequest;
    await expect(trigger).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("AF");
    await expect(page.getByTestId("task-assignee-add-icon")).toHaveCount(0);
    await expect(trigger).not.toContainText("Unassigned");
    await trigger.click();
    await expect(page.getByRole("option")).toHaveCount(2);
    await expect(page.getByRole("option", { name: "Ana Ferreira" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toHaveCount(0);
    await page.keyboard.press("Escape");
    await capture(page, "desktop-self-loading", page.getByTestId("task-topbar"));

    const failedRead = waitForHttp(page, "GET", rosterPath(workspaceId), {
      predicate: (response) => response.status() === 503,
    });
    releaseFailure();
    await failedRead;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("AF");
    await expect(trigger).not.toContainText("Unassigned");
    await trigger.click();
    await expect(page.getByRole("option")).toHaveCount(2);
    await expect(page.getByRole("option", { name: "Ana Ferreira" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Unassigned" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Assign to me" })).toHaveCount(0);
    await page.keyboard.press("Escape");
    await capture(page, "desktop-self-error", page.getByTestId("task-topbar"));
    await page.unroute(`**/api/v1/workspaces/${workspaceId}/task-assignees`);
    const reopened = waitForRoster(page, workspaceId);
    await page.reload();
    await reopened;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("AF");
    await context.close();
  });

  test("desktop topbar assignment trigger stays 44px square inside the viewport on coarse pointers", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    const context = await createSignedInContext(browser, backend, {
      viewport: { width: 1024, height: 768 },
      hasTouch: true,
    });
    await signInOwner(context, backend);
    const page = await context.newPage();
    watchWs(page);

    const rosterPromise = waitForRoster(page, workspaceId);
    await openTaskPage(page, taskId, TASK_TITLE);
    await rosterPromise;
    const trigger = page.getByTestId("task-assignee-control");
    await expect(trigger).toBeVisible();
    expect(await page.evaluate(() => window.matchMedia("(pointer: coarse)").matches)).toBe(true);
    const viewport = page.viewportSize();
    const box = await trigger.boundingBox();
    expect(viewport).not.toBeNull();
    expect(box).not.toBeNull();
    expect(box!.width).toBeGreaterThanOrEqual(44);
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.y).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width);
    expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height);
    await trigger.tap();
    await expect(page.getByPlaceholder("Search people")).toBeVisible();
    await expect(page.getByRole("option").first()).toBeVisible();
    await context.close();
  });

  test("pending assignment keeps a centered spinner inside the compact topbar trigger", async ({
    backend,
    browser,
  }) => {
    await addWorkspaceMember(admin.request, backend.baseUrl, workspaceId, ids.peerId);
    await setTaskAssignee(admin.request, backend.baseUrl, taskId, ids.ownerId);
    const context = await createSignedInContext(browser, backend);
    await signInOwner(context, backend);
    const page = await context.newPage();
    const ws = watchWs(page);
    const trigger = page.getByTestId("task-assignee-control");

    let releasePatch!: () => void;
    const patchGate = new Promise<void>((resolve) => {
      releasePatch = resolve;
    });
    let markPatchStarted!: () => void;
    const patchStarted = new Promise<void>((resolve) => {
      markPatchStarted = resolve;
    });
    await page.route(`**/api/v1/tasks/${taskId}`, async (route, request) => {
      if (request.method() === "PATCH") {
        markPatchStarted();
        await patchGate;
      }
      await route.continue();
    });

    const rosterPromise = waitForRoster(page, workspaceId);
    await openTaskPage(page, taskId, TASK_TITLE);
    await rosterPromise;
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("AF");
    await trigger.click();
    const saved = waitForHttp(page, "PATCH", new RegExp(`^/api/v1/tasks/${taskId}$`), {
      predicate: (response) => response.ok(),
    });
    const updated = waitForAssigneeUpdate(ws, taskId, ids.peerId);
    await page.getByRole("option", { name: "Bruno Costa" }).click();
    await patchStarted;
    const spinner = trigger.locator(".animate-spin");
    try {
      await expect(spinner).toBeVisible();
      await expect(trigger).toHaveAttribute("aria-label", "Assigned to Ana Ferreira");
      await expect(page.getByTestId("task-assignee-avatar")).toHaveCount(0);
      const buttonBox = await trigger.boundingBox();
      const spinnerBox = await spinner.boundingBox();
      expect(buttonBox).not.toBeNull();
      expect(spinnerBox).not.toBeNull();
      expect(buttonBox!.width).toBeLessThanOrEqual(28.5);
      expect(buttonBox!.height).toBeLessThanOrEqual(28.5);
      expect(spinnerBox!.x).toBeGreaterThanOrEqual(buttonBox!.x - 0.01);
      expect(spinnerBox!.y).toBeGreaterThanOrEqual(buttonBox!.y - 0.01);
      expect(spinnerBox!.x + spinnerBox!.width).toBeLessThanOrEqual(
        buttonBox!.x + buttonBox!.width + 0.01,
      );
      expect(spinnerBox!.y + spinnerBox!.height).toBeLessThanOrEqual(
        buttonBox!.y + buttonBox!.height + 0.01,
      );
      expect(
        Math.abs(buttonBox!.x + buttonBox!.width / 2 - (spinnerBox!.x + spinnerBox!.width / 2)),
      ).toBeLessThanOrEqual(1);
      expect(
        Math.abs(buttonBox!.y + buttonBox!.height / 2 - (spinnerBox!.y + spinnerBox!.height / 2)),
      ).toBeLessThanOrEqual(1);
      await capture(page, "desktop-pending-contained", page.getByTestId("task-topbar"));
    } finally {
      releasePatch();
    }
    await Promise.all([saved, updated]);
    await expect(trigger).toHaveAttribute("aria-label", "Assigned to Bruno Costa");
    await expect(page.getByTestId("task-assignee-avatar")).toHaveText("BC");
    await page.unroute(`**/api/v1/tasks/${taskId}`);
    await context.close();
  });
});
