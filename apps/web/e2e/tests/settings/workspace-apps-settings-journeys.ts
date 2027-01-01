import { useWorkbenchMode } from "../../helpers/workbench-mode";
import type { Locator, Page } from "@playwright/test";
import { expect, setupPage, test } from "../../fixtures/test-base";
import { waitForWebSocketConnected } from "../../helpers/session-store";
import {
  capture,
  expectNoOverflow,
  homePath,
  save,
  settingsPath,
  SWITCH,
  readWorkspace,
  setKanban,
} from "./workspace-apps-kanban-helpers";

const APP_PATH = "/settings/apps/kanban";
const SETTINGS_CATALOGUE = (url: URL) => url.pathname === "/api/v1/workspaces";

export function workspaceAppsSettingsJourneys(mobile: boolean) {
  useWorkbenchMode(test);
  const menuHost = mobile ? "settings-index" : "app-sidebar";
  test("second visual capture of the Kanban settings page", async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    test.setTimeout(75_000);
    const size = mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 };
    await testPage.setViewportSize(size);
    const { workspaces } = await apiClient.listWorkspaces();
    const previous = await Promise.all(workspaces.map((item) => readWorkspace(testPage, item.id)));
    const existing = workspaces.find((item) => item.id !== seedData.workspaceId);
    const short = existing ?? (await apiClient.createWorkspace("Platform Engineering"));
    const long = await apiClient.createWorkspace(
      "Enterprise platform engineering, developer infrastructure, deployment coordination, production observability, service reliability and internal developer productivity planning",
    );
    const fixtureIds = new Set([seedData.workspaceId, short.id, long.id]);

    try {
      for (const workspace of workspaces) {
        await setKanban(testPage, workspace.id, fixtureIds.has(workspace.id));
      }
      await testPage.goto(homePath(seedData.workspaceId));
      for (const theme of ["light", "dark"] as const) {
        await openAppInTheme(testPage, theme);
        const rows = testPage.getByTestId("app-settings-workspace-row");
        await expect(rows).toHaveCount(3);
        const seed = workspaces.find((workspace) => workspace.id === seedData.workspaceId);
        if (!seed) throw new Error("Missing current workspace in settings capture");
        const names = [seed.name, ...[short.name, long.name].sort((a, b) => a.localeCompare(b))];
        await expect(testPage.getByTestId("app-settings-workspace-name")).toHaveText(names);
        for (const row of await rows.all()) await expectWorkspaceRowGeometry(row, mobile);
        const longName = testPage
          .getByTestId("app-settings-workspace-name")
          .filter({ hasText: long.name });
        expect(
          await longName.evaluate((element) => element.scrollWidth > element.clientWidth),
        ).toBe(true);
        await expectNoOverflow(testPage);
        const suffix = `${size.width}x${size.height}-${theme}`;
        await capture(testPage, info, `settings-kanban-page-${suffix}.png`);
      }

      for (const id of fixtureIds) await setKanban(testPage, id, false);
      const stateTheme = mobile ? "dark" : "light";
      const suffix = `${size.width}x${size.height}-${stateTheme}`;
      await openAppInTheme(testPage, stateTheme);
      await expect(
        testPage.getByText("Kanban is off in all your workspaces", { exact: true }),
      ).toBeVisible();
      await capture(testPage, info, `settings-kanban-off-${suffix}.png`);

      await testPage.route(SETTINGS_CATALOGUE, (route) => route.fulfill({ status: 503 }));
      await testPage.reload();
      await expect(testPage.getByRole("alert")).toHaveText("This page couldn't load");
      await capture(testPage, info, `settings-kanban-error-${suffix}.png`);
      await testPage.unroute(SETTINGS_CATALOGUE);
    } finally {
      for (const [index, workspace] of workspaces.entries()) {
        await setKanban(
          testPage,
          workspace.id,
          previous[index].app_preferences?.enabled?.kanban !== false,
        );
      }
      await apiClient.deleteWorkspace(long.id, long.name);
      if (!existing) await apiClient.deleteWorkspace(short.id, short.name);
    }
  });

  // @covers AC-UI-WORKSPACE-APPS-002.1 AC-UI-WORKSPACE-APPS-002.2
  test("settings search and recovery follow readable enabled workspaces", async ({
    testPage,
    apiClient,
  }) => {
    const { workspaces } = await apiClient.listWorkspaces();
    const previous = await Promise.all(workspaces.map((item) => readWorkspace(testPage, item.id)));
    try {
      for (const workspace of workspaces) await setKanban(testPage, workspace.id, false);
      await testPage.goto(APP_PATH);
      await expect(
        testPage.getByText("Kanban is off in all your workspaces", { exact: true }),
      ).toBeVisible();
      await expect(
        testPage.getByRole("link", { name: "Manage apps", exact: true }),
      ).toHaveAttribute("href", /#workspace-apps$/);
      await testPage.goto("/settings");
      await expect(testPage.getByTestId(menuHost).getByTestId("settings-section-apps")).toHaveCount(
        0,
      );

      await setKanban(testPage, workspaces[0].id, true);
      await testPage.goto("/settings");
      const menu = testPage.getByTestId(menuHost);
      await menu.getByRole("searchbox", { name: "Search settings" }).fill("Kanban");
      const results = menu.getByTestId("settings-search-results");
      const workspace = workspaces[0];
      await expect(
        results.getByTestId(`settings-search-result-workspace:${workspace.id}:workflows`),
      ).toHaveAttribute("href", `/settings/workspaces/${workspace.id}/workflows`);
      await expect(
        results.getByTestId(`settings-search-result-workspace:${workspace.id}:apps`),
      ).toHaveAttribute("href", `/settings/workspaces/${workspace.id}#workspace-apps`);
      await expect(
        results.getByTestId("settings-search-result-appearance-startup-page"),
      ).toHaveAttribute("href", "/settings/preferences/appearance#setting-startup-page");
      await results.getByTestId("settings-search-result-app:kanban").click();
      await expect(testPage).toHaveURL(new RegExp(`${APP_PATH}$`));
      await expect(
        testPage.getByRole("link", { name: `Workflows in ${workspaces[0].name}`, exact: true }),
      ).toHaveAttribute("href", `/settings/workspaces/${workspaces[0].id}/workflows`);
      if (!mobile) {
        await testPage.goto("/settings");
        await expect(testPage).toHaveURL(new RegExp(`${APP_PATH}$`));
      }
      const manageApps = testPage.getByRole("link", {
        name: `Manage apps in ${workspace.name}`,
        exact: true,
      });
      await manageApps.click();
      await expect(testPage).toHaveURL(
        new RegExp(`/settings/workspaces/${workspace.id}#workspace-apps$`),
      );
      const card = testPage.getByTestId("workspace-apps-settings");
      await expect(card).toBeInViewport();
      await expect(card.getByTestId(SWITCH)).toBeFocused();
    } finally {
      for (const [index, workspace] of workspaces.entries()) {
        await setKanban(
          testPage,
          workspace.id,
          previous[index].app_preferences?.enabled?.kanban !== false,
        );
      }
    }
  });

  // @covers AC-UI-WORKSPACE-APPS-002.1
  test("a readable workspace without configure permission keeps its Workflows link", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { workspaces } = await apiClient.listWorkspaces();
    const workspace = workspaces.find((item) => item.id === seedData.workspaceId);
    if (!workspace) throw new Error("Missing workspace for permissions test");
    await testPage.route(SETTINGS_CATALOGUE, async (route) => {
      const response = await route.fetch();
      const catalogue = await response.json();
      await route.fulfill({
        response,
        json: {
          ...catalogue,
          total: 1,
          workspaces: [{ ...workspace, scopes: ["workspace.read"] }],
        },
      });
    });
    await testPage.goto(APP_PATH);
    const row = testPage.getByTestId("app-settings-workspace-row");
    await expect(row).toHaveCount(1);
    await expect(
      row.getByRole("link", { name: `Manage apps in ${workspace.name}`, exact: true }),
    ).toHaveCount(0);
    await row.getByRole("link", { name: `Workflows in ${workspace.name}`, exact: true }).click();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/workspaces/${seedData.workspaceId}/workflows$`),
    );
  });

  // @covers AC-UI-WORKSPACE-APPS-002.1 AC-UI-WORKSPACE-APPS-002.2
  test("the open Kanban settings page follows a switch saved in another tab", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const { workspaces } = await apiClient.listWorkspaces();
    const previous = await Promise.all(workspaces.map((item) => readWorkspace(testPage, item.id)));
    const id = seedData.workspaceId;
    const editor = await testPage.context().newPage();
    try {
      for (const workspace of workspaces)
        await setKanban(testPage, workspace.id, workspace.id === id);
      await testPage.goto(homePath(id));
      await testPage.goto(APP_PATH);
      await waitForWebSocketConnected(testPage);
      await expect(testPage.getByTestId("app-settings-workspace-row")).toHaveCount(1);
      await setupPage(editor, backend);
      await editor.goto(settingsPath(id));
      await waitForWebSocketConnected(editor);
      await editor.getByTestId(SWITCH).click();
      await save(editor, id, 200);
      await expect(
        testPage.getByText("Kanban is off in all your workspaces", { exact: true }),
      ).toBeVisible();
      await expect(
        testPage.getByRole("link", { name: "Manage apps", exact: true }),
      ).toHaveAttribute("href", `${settingsPath(id)}#workspace-apps`);
      await expect(testPage).toHaveURL(new RegExp(`${APP_PATH}$`));

      await editor.getByTestId(SWITCH).click();
      await save(editor, id, 200);
      await expect(testPage.getByTestId("app-settings-workspace-row")).toHaveCount(1);
      await expect(
        testPage.getByText("Kanban is off in all your workspaces", { exact: true }),
      ).toHaveCount(0);
    } finally {
      await editor.close();
      for (const [index, workspace] of workspaces.entries()) {
        await setKanban(
          testPage,
          workspace.id,
          previous[index].app_preferences?.enabled?.kanban !== false,
        );
      }
    }
  });

  // @covers AC-UI-WORKSPACE-APPS-002.2
  test("a failed Apps catalogue keeps the settings frame and retries the read", async ({
    testPage,
  }) => {
    let catalogueRequests = 0;
    await testPage.route(SETTINGS_CATALOGUE, (route) => {
      catalogueRequests += 1;
      return route.fulfill({ status: 503 });
    });
    await testPage.goto(APP_PATH);
    const alert = testPage.getByRole("alert");
    const tryAgain = testPage.getByRole("button", { name: "Try again", exact: true });
    await expect(alert).toHaveText("This page couldn't load");
    await expect(testPage.getByRole("heading", { name: "Kanban", exact: true })).toBeVisible();
    await expect(testPage.getByRole("heading", { name: "Workspaces", exact: true })).toHaveCount(0);
    await expect(testPage.getByRole("link", { name: "Manage apps", exact: true })).toHaveCount(0);
    await expect(tryAgain).toBeVisible();
    const firstRequests = catalogueRequests;
    expect(firstRequests).toBeGreaterThan(0);

    await tryAgain.click();
    await expect.poll(() => catalogueRequests).toBeGreaterThan(firstRequests);
    await expect(alert).toHaveText("This page couldn't load");
    await expect(tryAgain).toBeVisible();

    await testPage.reload();
    await expect(alert).toHaveText("This page couldn't load");
    await expect(tryAgain).toBeVisible();

    await testPage.unroute(SETTINGS_CATALOGUE);
    const retryRead = testPage.waitForRequest(
      (request) => request.method() === "GET" && SETTINGS_CATALOGUE(new URL(request.url())),
    );
    await tryAgain.click();
    await retryRead;
    await expect(testPage.getByRole("heading", { name: "Workspaces", exact: true })).toBeVisible();
    await expect(alert).toHaveCount(0);
  });
}

async function openAppInTheme(page: Page, theme: "light" | "dark") {
  await page.evaluate((value) => localStorage.setItem("theme", value), theme);
  await page.goto(APP_PATH);
  await expect(page.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
  await expect(page.getByRole("heading", { name: "Kanban", exact: true })).toBeVisible();
}

async function expectWorkspaceRowGeometry(row: Locator, mobile: boolean) {
  await expect(row.getByRole("link")).toHaveCount(2);
  const dimensions = await row.evaluate((element) => {
    const name = element.querySelector("[data-testid=app-settings-workspace-name]")!;
    const [workflows, manageApps] = Array.from(element.querySelectorAll("a")).map((link) =>
      link.getBoundingClientRect().toJSON(),
    );
    const { paddingTop, paddingBottom } = getComputedStyle(element);
    return {
      name: name.getBoundingClientRect().toJSON(),
      workflows,
      manageApps,
      paddingTop,
      paddingBottom,
    };
  });
  const { name, workflows, manageApps, paddingTop, paddingBottom } = dimensions;
  expect(paddingTop).toBe(paddingBottom);
  if (mobile) {
    expect(workflows.height).toBeGreaterThanOrEqual(44);
    expect(manageApps.height).toBeGreaterThanOrEqual(44);
    expect(workflows.top).toBeGreaterThanOrEqual(name.bottom);
    expect(Math.abs(workflows.left - name.left)).toBeLessThanOrEqual(1);
    expect(Math.abs(manageApps.left - workflows.right - 8)).toBeLessThanOrEqual(1);
    return;
  }
  const center = (rect: { top: number; height: number }) => rect.top + rect.height / 2;
  for (const action of [workflows, manageApps]) {
    expect(Math.abs(center(name) - center(action))).toBeLessThanOrEqual(1);
  }
  expect(name.right).toBeLessThanOrEqual(workflows.left);
}
