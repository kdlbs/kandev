import type { Locator, Page, Request } from "@playwright/test";
import type { StoreApi } from "zustand";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { AppState } from "../../../lib/state/store";
import { captureGatewayRequests } from "../../helpers/archived-session-recovery";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  useCoordinatorParentLevel,
  type CoordinatorParentLevel,
} from "../../helpers/coordinator-level";

type Context = {
  testPage: Page;
  backend: BackendContext;
  apiClient: ApiClient;
  seedData: SeedData;
};
type StoreWindow = Window & { __KANDEV_E2E_STORE__?: StoreApi<AppState> };
const VIEWS = ["overview", "activity", "workspaces", "providers", "history"];

async function setup(context: Context, level: CoordinatorParentLevel = "default") {
  const { backend, apiClient, seedData } = context;
  // The disabled upgrade seeds its conversation at the unmodified E2E default,
  // then restarts with all Coordinator bits off.
  let release: (() => Promise<void>) | undefined;
  if (level === "proposals") {
    release = await useCoordinatorParentLevel(backend, "proposals");
  }
  let workspace: Awaited<ReturnType<ApiClient["createWorkspace"]>> | undefined;
  try {
    workspace = await apiClient.createWorkspace("Integrated Beta");
    const coordinator = await apiClient.createCoordinator(workspace.id, {
      name: "Original Beta coordinator",
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      task_agent_profile_id: seedData.agentProfileId,
      task_executor_profile_id: seedData.worktreeExecutorProfileId,
    });
    const opened = await apiClient.rawRequest(
      "POST",
      `/api/v1/workspaces/${workspace.id}/coordinators/${coordinator.id}/conversation`,
      {},
    );
    expect(opened.ok).toBe(true);
    const original = (await opened.json()) as { task_id: string; session_id: string };
    const extra = await apiClient.seedAutomationTaskSession(
      original.task_id,
      "WAITING_FOR_INPUT",
      false,
    );
    if (level === "disabled") {
      release = await useCoordinatorParentLevel(backend, "disabled");
    }
    return {
      workspace,
      coordinator,
      original,
      extraSessionId: extra.id,
      dispose: async () => {
        try {
          await apiClient.deleteWorkspace(workspace.id, workspace.name);
        } finally {
          if (release) await release();
        }
      },
    };
  } catch (error) {
    if (workspace) {
      await apiClient.deleteWorkspace(workspace.id, workspace.name).catch(() => undefined);
    }
    if (release) await release().catch(() => undefined);
    throw error;
  }
}

async function workspaceOverviewCountRead(
  context: Context,
  level: CoordinatorParentLevel = "proposals",
) {
  const { backend, apiClient, seedData, testPage: page } = context;
  const release = await useCoordinatorParentLevel(backend, level, {
    KANDEV_FEATURES_OFFICE: "false",
  });
  let zeroWorkspace: Awaited<ReturnType<typeof apiClient.createWorkspace>> | undefined;
  let taskId: string | undefined;
  const countRequests: string[] = [];
  const observeCountRequest = (request: Request) => {
    const url = new URL(request.url());
    if (url.pathname === "/api/v1/workspaces/overview/counts") {
      countRequests.push(`${request.method()} ${url.pathname}`);
    }
  };
  try {
    zeroWorkspace = await apiClient.createWorkspace(`Overview Counts Zero ${Date.now()}`);
    const workspaces = await apiClient.listWorkspaces();
    expect(workspaces.workspaces.length).toBeGreaterThanOrEqual(2);
    expect(workspaces.workspaces.some((workspace) => workspace.id === seedData.workspaceId)).toBe(
      true,
    );
    expect(workspaces.workspaces.some((workspace) => workspace.id === zeroWorkspace!.id)).toBe(
      true,
    );

    const waitingTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Workspace Overview Waiting Task",
    );
    taskId = waitingTask.task_id;
    await apiClient.seedAutomationTaskSession(taskId, "WAITING_FOR_INPUT", true);

    await page.goto("/control/overview");
    await expect(page.getByTestId("integrated-control-page")).toBeVisible();
    const officeRouteStatus = await page.evaluate(
      async () => (await fetch("/api/v1/office/workspaces/aggregate")).status,
    );
    expect(officeRouteStatus).toBe(404);
    page.on("request", observeCountRequest);
    const result = await page.evaluate(async () => {
      const response = await fetch("/api/v1/workspaces/overview/counts");
      return {
        status: response.status,
        cacheControl: response.headers.get("cache-control"),
        body: (await response.json()) as {
          partial: boolean;
          workspaces: Array<{
            workspace_id: string;
            name: string;
            status: string;
            waiting_input_tasks?: number;
          }>;
        },
      };
    });
    expect(countRequests).toEqual(["GET /api/v1/workspaces/overview/counts"]);
    expect(result.status).toBe(200);
    expect(result.cacheControl).toBe("no-store");
    expect(result.body.partial).toBe(false);
    expect(result.body.workspaces).toHaveLength(workspaces.workspaces.length);
    expect(result.body.workspaces.map((workspace) => workspace.workspace_id).sort()).toEqual(
      workspaces.workspaces.map((workspace) => workspace.id).sort(),
    );
    expect(result.body.workspaces).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          workspace_id: seedData.workspaceId,
          status: "ready",
          waiting_input_tasks: 1,
        }),
        expect.objectContaining({
          workspace_id: zeroWorkspace!.id,
          status: "ready",
          waiting_input_tasks: 0,
        }),
      ]),
    );
  } finally {
    page.off("request", observeCountRequest);
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (zeroWorkspace) await apiClient.deleteWorkspace(zeroWorkspace.id, zeroWorkspace.name);
    } finally {
      await release();
    }
  }
}

async function workspaceOverviewPicker(
  context: Context,
  mobile: boolean,
  prCapture: PrAssetCapture,
  level: CoordinatorParentLevel = "proposals",
) {
  const { backend, apiClient, seedData, testPage: page } = context;
  const release = await useCoordinatorParentLevel(backend, level, {
    KANDEV_FEATURES_OFFICE: "false",
  });
  let other: Awaited<ReturnType<typeof apiClient.createWorkspace>> | undefined;
  let taskId: string | undefined;
  try {
    other = await apiClient.createWorkspace(`Overview Picker Zero ${Date.now()}`);
    const task = await apiClient.seedTask(seedData.workspaceId, "Overview Waiting Task");
    taskId = task.task_id;
    await apiClient.seedAutomationTaskSession(taskId, "WAITING_FOR_INPUT", true);

    await page.goto(`/kanban?workspace=${seedData.workspaceId}`);
    const updateToast = page
      .getByTestId("toast-message")
      .filter({ hasText: "Kandev update available" });
    if (await updateToast.count()) await updateToast.getByRole("button").click();
    await expect(updateToast).toHaveCount(0);
    await openPicker(page, mobile);
    await expect(page.getByTestId("workspace-picker-workspace-overview")).toBeVisible();
    await expect(page.getByTestId("workspace-picker-integrated-control")).toBeVisible();
    await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-workspace-picker`);
    await page.getByTestId("workspace-picker-workspace-overview").click();
    await expect(page).toHaveURL(/\/control\/workspace-overview$/);
    const overview = page.getByTestId("workspace-overview");
    const total = overview.getByTestId("workspace-overview-total");
    await expect(total).toContainText("1");
    // The e2e profile enables the Needs-you Inbox, so the total links to it.
    await expect(total.getByRole("link")).toHaveAttribute("href", "/needs-you-inbox");
    await expect(overview.getByTestId("workspace-overview-partial")).toHaveCount(0);
    await expect(overview.getByRole("heading", { name: "Needs your attention" })).toBeVisible();
    await expect(overview.getByTestId("workspace-overview-running")).toContainText(
      "No tasks are running.",
    );
    await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-workspace-overview`);
    const row = overview.getByTestId(`workspace-overview-row-${seedData.workspaceId}`);
    await expect(row).toContainText("Waiting for input");
    const link = row.getByRole("link", { name: "Overview Waiting Task" });
    await expect(link).toHaveAttribute("href", `/t/${taskId}`);
    await assertTarget(link, mobile);
    await expect(overview.getByTestId(`workspace-overview-row-${other.id}`)).toContainText("0");

    // A failed per-workspace task read keeps the other rows and marks the totals Partial.
    await page.route(`**/api/v1/workspaces/${other.id}/overview/tasks*`, (route) =>
      route.fulfill({ status: 503, json: { error: "unavailable" } }),
    );
    await overview.getByRole("button", { name: "Refresh" }).click();
    await expect(overview.getByTestId("workspace-overview-partial")).toBeVisible();
    await expect(row).toContainText("Overview Waiting Task");
    await overview.evaluate((element) => {
      element.scrollTop = 0;
    });
    await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-workspace-overview-partial`);
    await page.unroute(`**/api/v1/workspaces/${other.id}/overview/tasks*`);
    await overview.getByRole("button", { name: "Retry" }).click();
    await expect(total).toContainText("1");
    await expect(overview.getByTestId("workspace-overview-partial")).toHaveCount(0);
    await expect(
      overview.locator("[data-testid^=workspace-overview-row-]").first(),
    ).toHaveAttribute("data-testid", `workspace-overview-row-${seedData.workspaceId}`);
    await link.click();
    await expect(page).toHaveURL(new RegExp(`/t/${taskId}`));
  } finally {
    await page.unrouteAll({ behavior: "ignoreErrors" });
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (other) await apiClient.deleteWorkspace(other.id, other.name);
    } finally {
      await release();
    }
  }
}

async function navigation(page: Page, mobile: boolean): Promise<Locator> {
  if (mobile) {
    await page.getByTestId("app-nav-trigger").click();
    const sheet = page.getByTestId("app-nav-sheet");
    await expect(sheet).toBeVisible();
    await waitForFiniteAnimations(sheet);
    return sheet.getByTestId("integrated-control-navigation");
  }
  return page.getByTestId("app-sidebar").getByTestId("integrated-control-navigation");
}

export async function openPicker(page: Page, mobile: boolean) {
  if (mobile) {
    await page.getByTestId("app-nav-trigger").click();
    const sheet = page.getByTestId("app-nav-sheet");
    await expect(sheet).toBeVisible();
    await waitForFiniteAnimations(sheet);
    await sheet.getByTestId("mobile-workspace-trigger").click();
  } else await page.getByTestId("sidebar-workspace-trigger").click();
}

export async function assertTarget(target: Locator, touch: boolean, pointer = true) {
  await target.scrollIntoViewIfNeeded();
  const box = await target.boundingBox();
  expect(box).not.toBeNull();
  if (touch) expect(box!.height).toBeGreaterThanOrEqual(44);
  if (pointer)
    expect(await target.evaluate((element) => getComputedStyle(element).cursor)).toBe("pointer");
  expect(
    await target.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      return hit !== null && element.contains(hit);
    }),
  ).toBe(true);
}

function observe(page: Page) {
  const gateway = captureGatewayRequests(page);
  const writes: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (
      (request.method() !== "GET" && /\/conversation(?:\?|$)/.test(url.pathname)) ||
      /capabilities.*discover|discover.*capabilities|\/api\/v1\/agents\/available$/.test(
        url.pathname,
      )
    )
      writes.push(request.method() + " " + url.pathname);
  });
  return {
    begin: () => {
      writes.length = 0;
      gateway.length = 0;
    },
    assertNoExecution: async () => {
      const refreshed = waitForHttp(page, "GET", /\/api\/v1\/workspaces(?:\?|$)/);
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await refreshed;
      await expect(
        page
          .getByTestId("integrated-control-page")
          .getByRole("button", { name: "Refresh", exact: true }),
      ).toBeEnabled();
      expect(writes).toEqual([]);
      expect(
        gateway.filter((frame) =>
          /session\.(launch|ensure|fork|recover|restore|resume|prompt)|task\.(prepare|resume|start)|agent\.capabilities/.test(
            frame.action ?? "",
          ),
        ),
      ).toEqual([]);
    },
  };
}

async function storeSelection(page: Page) {
  return page.evaluate(() => {
    const state = (window as StoreWindow).__KANDEV_E2E_STORE__!.getState();
    return {
      activeWorkspaceId: state.workspaces.activeId,
      activeTaskId: state.tasks.activeTaskId,
      activeSessionId: state.tasks.activeSessionId,
      prs: state.taskPRs,
    };
  });
}

async function originalConversation(context: Context, mobile: boolean) {
  const { testPage: page } = context;
  const seeded = await setup(context, "default");
  const observation = observe(page);
  try {
    await page.goto(`/kanban?workspace=${context.seedData.workspaceId}`);
    await openPicker(page, mobile);
    const before = await storeSelection(page);
    observation.begin();
    await page.getByTestId("workspace-picker-integrated-control").click();
    await expect(page.getByTestId("control-dashboard-overview")).toBeVisible();
    for (const view of VIEWS) {
      const nav = await navigation(page, mobile);
      const link = nav.getByTestId(`control-nav-${view}`);
      await assertTarget(link, mobile);
      await link.click();
      if (mobile) await expect(page.getByTestId("app-nav-sheet")).toHaveCount(0);
      await expect(page.getByTestId(`control-dashboard-${view}`)).toBeVisible();
    }
    const nav = await navigation(page, mobile);
    await nav.getByTestId(`control-conversation-${seeded.coordinator.id}`).click();
    const conversation = page.getByTestId("integrated-control-conversation");
    await expect(conversation).toHaveAttribute("data-task-id", seeded.original.task_id);
    await expect(conversation).toHaveAttribute("data-workspace-id", seeded.workspace.id);
    const selector = conversation.getByRole("combobox");
    await assertTarget(selector, mobile, false);
    await selector.selectOption(seeded.extraSessionId);
    await expect(conversation).toHaveAttribute("data-session-id", seeded.extraSessionId);
    const editor = conversation.getByTestId("chat-input-editor");
    await expect(editor).toHaveAttribute("contenteditable", "true");
    await editor.fill("Original Beta session draft");
    await expect(editor).toContainText("Original Beta session draft");
    const backNav = await navigation(page, mobile);
    await backNav.getByTestId("control-nav-overview").click();
    const returnNav = await navigation(page, mobile);
    await returnNav.getByTestId(`control-conversation-${seeded.coordinator.id}`).click();
    await expect(conversation).toHaveAttribute("data-session-id", seeded.extraSessionId);
    await expect(conversation.getByTestId("chat-input-editor")).toContainText(
      "Original Beta session draft",
    );
    expect(await storeSelection(page)).toEqual(before);
    await page.goBack();
    await expect(page.getByTestId("control-dashboard-overview")).toBeVisible();
    await observation.assertNoExecution();
  } finally {
    await seeded.dispose();
  }
}

async function refreshCollections(page: Page, path: string) {
  const loaded = waitForHttp(page, "GET", new RegExp(`${path}$`));
  const button = page
    .getByTestId("integrated-control-page")
    .getByRole("button", { name: "Refresh", exact: true });
  await button.click();
  await loaded;
  await expect(button).toBeEnabled();
}

async function unavailableCollections(context: Context, mobile: boolean) {
  const seeded = await setup(context, "default");
  const page = context.testPage;
  const observation = observe(page);
  try {
    const path = `/api/v1/workspaces/${seeded.workspace.id}/coordinators`;
    await page.route(`**${path}`, (route) =>
      route.fulfill({ status: 403, json: { error: "denied" } }),
    );
    const ordinaryCatalogReady = waitForHttp(page, "GET", /\/api\/v1\/agents\/available$/);
    await page.goto(`/kanban?workspace=${context.seedData.workspaceId}`);
    await ordinaryCatalogReady;
    await openPicker(page, mobile);
    observation.begin();
    await page.getByTestId("workspace-picker-integrated-control").click();
    await expect(page.getByTestId("control-dashboard-overview")).toBeVisible();
    const errorNav = await navigation(page, mobile);
    await errorNav.getByTestId("control-nav-workspaces").click();
    await expect(page.getByTestId("control-dashboard-workspaces").getByRole("alert")).toContainText(
      ["Could not load this collection.", "Some workspace data could not be loaded."],
    );
    await page.unroute(`**${path}`);
    await refreshCollections(page, path);
    const restoredNav = await navigation(page, mobile);
    await restoredNav.getByTestId(`control-conversation-${seeded.coordinator.id}`).click();
    await expect(page.getByTestId("integrated-control-conversation")).toHaveAttribute(
      "data-task-id",
      seeded.original.task_id,
    );
    await page.route(`**${path}`, (route) => route.fulfill({ json: { coordinators: [] } }));
    await refreshCollections(page, path);
    await expect(
      page.getByText("This conversation is unavailable or no longer accessible.", { exact: true }),
    ).toBeVisible();
    await expect(page.getByTestId("integrated-control-conversation")).toHaveCount(0);
    await page.unroute(`**${path}`);
    const missingNav = await navigation(page, mobile);
    await missingNav.getByTestId("control-nav-overview").click();
    await refreshCollections(page, path);
    await page.route(`**/api/v1/tasks/${seeded.original.task_id}`, (route) =>
      route.fulfill({ status: 404, json: { error: "missing" } }),
    );
    const taskNav = await navigation(page, mobile);
    await taskNav.getByTestId(`control-conversation-${seeded.coordinator.id}`).click();
    await expect(page.getByRole("alert")).toContainText(
      "This conversation is unavailable or no longer accessible.",
    );
    await observation.assertNoExecution();
  } finally {
    await seeded.dispose();
  }
}

export function controlNavigationCases(mobile: boolean) {
  test("Workspace overview counts are available at Proposals with Office disabled", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    await workspaceOverviewCountRead({ testPage, backend, apiClient, seedData }, "proposals");
  });

  test("Workspace overview opens from the picker with reasons, task links and Partial", async ({
    testPage,
    backend,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await workspaceOverviewPicker(
      { testPage, backend, apiClient, seedData },
      mobile,
      prCapture,
      "proposals",
    );
  });

  test("OFF hides the dashboard but exposes Kanban overview without reading coordinators", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const context = { testPage, backend, apiClient, seedData };
    const seeded = await setup(context, "disabled");
    const reads: string[] = [];
    context.testPage.on("request", (request) => {
      if (request.url().includes(`/workspaces/${seeded.workspace.id}/coordinators`))
        reads.push(request.url());
    });
    try {
      await context.testPage.goto(`/control?workspace=${context.seedData.workspaceId}`);
      await expect(context.testPage.getByTestId("integrated-control-page")).toHaveCount(0);
      await openPicker(context.testPage, mobile);
      await expect(context.testPage.getByTestId("workspace-picker-integrated-control")).toHaveCount(
        0,
      );
      const overviewEntry = context.testPage.getByTestId("workspace-picker-workspace-overview");
      await expect(overviewEntry).toBeVisible();
      await expect(overviewEntry).toContainText("Kanban overview");
      await overviewEntry.click();
      await expect(context.testPage).toHaveURL(/\/control\/workspace-overview$/);
      await expect(context.testPage.getByTestId("workspace-overview")).toBeVisible();
      await expect(context.testPage.getByTestId("integrated-control-page")).toHaveCount(0);
      await expect(
        context.testPage
          .getByTestId("workspace-overview")
          .getByRole("heading", { name: "Needs your attention" }),
      ).toBeVisible();
      expect(reads).toEqual([]);
    } finally {
      await seeded.dispose();
    }
  });

  test("opt-in navigation preserves the second workspace's original conversation, draft and selected runtime without execution", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const context = { testPage, backend, apiClient, seedData };
    await originalConversation(context, mobile);
  });

  test("denied, failed and missing collections stay visible and never create a replacement", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    await unavailableCollections({ testPage, backend, apiClient, seedData }, mobile);
  });
}

export function controlPhoneGeometryCase() {
  test("phone navigation has one contained scroll owner, usable targets and keyboard dismissal", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const context = { testPage, backend, apiClient, seedData };
    const seeded = await setup(context, "default");
    const page = context.testPage;
    try {
      for (let index = 0; index < 4; index++) {
        await context.apiClient.createCoordinator(seeded.workspace.id, {
          name: `Additional coordinator ${index}`,
          agent_profile_id: context.seedData.agentProfileId,
          executor_profile_id: context.seedData.worktreeExecutorProfileId,
          task_agent_profile_id: context.seedData.agentProfileId,
          task_executor_profile_id: context.seedData.worktreeExecutorProfileId,
        });
      }
      await page.goto("/control/overview");
      const nav = await navigation(page, true);
      await assertTarget(nav.getByTestId("control-nav-history"), true);
      await assertTarget(nav.getByRole("button", { name: "Refresh", exact: true }), true);
      await assertTarget(nav.getByText(seeded.workspace.name, { exact: true }), true);
      await assertTarget(nav.getByText(seeded.coordinator.name, { exact: true }), true);
      await assertTarget(nav.getByTestId(`control-conversation-${seeded.coordinator.id}`), true);
      const sheet = page.getByTestId("app-nav-sheet");
      await sheet.evaluate(async (element) => {
        await Promise.all(
          element
            .getAnimations({ subtree: true })
            .filter((animation) =>
              Number.isFinite(animation.effect?.getComputedTiming().iterations),
            )
            .map((animation) => animation.finished.catch(() => undefined)),
        );
      });
      const box = await sheet.boundingBox();
      const viewport = page.viewportSize()!;
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.y).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width);
      expect(box!.y + box!.height).toBeLessThanOrEqual(viewport.height);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
      const owners = await sheet.evaluate(
        (element) =>
          [...element.querySelectorAll("nav, [data-testid=integrated-control-navigation]")].filter(
            (child) => getComputedStyle(child).overflowY === "auto",
          ).length,
      );
      expect(owners).toBe(1);
      const scroll = await sheet.locator("nav").evaluate((element) => {
        element.scrollTop = 0;
        element.scrollTop = element.scrollHeight;
        return {
          top: element.scrollTop,
          overflow: element.scrollHeight - element.clientHeight,
          documentTop: document.documentElement.scrollTop,
        };
      });
      expect(scroll.overflow).toBeGreaterThan(0);
      expect(scroll.top).toBeGreaterThan(0);
      expect(scroll.documentTop).toBe(0);
      await page.keyboard.press("Escape");
      await expect(sheet).toHaveCount(0);
      await expect(page.getByTestId("app-nav-trigger")).toBeFocused();
    } finally {
      await seeded.dispose();
    }
  });
}

export function controlCircuitCases() {
  test("provider circuits show active blocks and expired availability", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const context = { testPage, backend, apiClient, seedData };
    const seeded = await setup(context, "default");
    const page = context.testPage;
    try {
      await page.route("**/api/v1/routing/circuits", (route) =>
        route.fulfill({
          json: {
            circuits: [
              {
                resource_key: "credential:active",
                scope: "credential",
                scope_value: "active-account",
                state: "open",
                code: "rate_limited",
                until: "2099-01-01T00:00:00Z",
                failures: 2,
              },
              {
                resource_key: "profile:expired",
                scope: "profile",
                scope_value: "expired-profile",
                state: "open",
                code: "provider_unavailable",
                until: "2020-01-01T00:00:00Z",
                failures: 1,
              },
            ],
          },
        }),
      );
      const loaded = waitForHttp(page, "GET", /\/api\/v1\/routing\/circuits$/);
      await page.goto("/control/providers");
      await loaded;
      const card = page.getByRole("region", { name: "Provider resource circuits" });
      await expect(card).toBeVisible();
      await expect(card).toContainText("1 circuit is blocking routing");
      const expired = card.getByTestId("control-provider-circuit").filter({ hasText: "expired-" });
      await expect(expired).toHaveCount(1);
      await expect(expired).toContainText("Available");
      await expect(expired).not.toContainText("Next attempt");
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
    } finally {
      await seeded.dispose();
    }
  });
}

export function workspaceRecentActivityCase(mobile: boolean) {
  test("lists a recorded task in the selected workspace's recent activity", async ({
    apiClient,
    seedData,
    testPage,
    backend,
    prCapture,
  }) => {
    const release = await useCoordinatorParentLevel(backend, "default", {
      KANDEV_FEATURES_OFFICE: "true",
    });
    let taskId: string | undefined;
    try {
      const other = (await apiClient.listWorkspaces()).workspaces.find(
        (workspace) => workspace.id !== seedData.workspaceId,
      );
      if (!other) throw new Error("Missing second workspace");
      const task = await apiClient.seedTask(seedData.workspaceId, "Recent activity task");
      taskId = task.task_id;
      await testPage.goto(`/kanban?workspace=${seedData.workspaceId}`);
      await openPicker(testPage, mobile);
      await testPage.getByTestId("workspace-picker-workspace-overview").click();
      const activity = testPage.getByRole("region", { name: "Recent activity (24 hours)" });
      const selector = activity.getByRole("combobox", { name: "Workspace" });
      await selector.selectOption(seedData.workspaceId);
      const link = activity
        .getByRole("link", { name: "Recent activity task", exact: true })
        .first();
      await expect(link).toHaveAttribute("href", `/t/${taskId}`);
      await assertTarget(link, mobile);
      await prCapture.screenshot(`${mobile ? "phone" : "desktop"}-recent-activity`);
      await selector.selectOption(other.id);
      await expect(link).toHaveCount(0);
      await expect(activity.getByText("No activity in the past 24 hours.")).toBeVisible();
    } finally {
      try {
        if (taskId) await apiClient.deleteTask(taskId);
      } finally {
        await release();
      }
    }
  });
}
