import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import {
  capture,
  expectNoOverflow,
  homePath,
  readWorkspace,
  setKanban,
} from "./workspace-apps-kanban-helpers";

const APP_PATH = "/settings/apps/kanban";

export function workspaceAppsSettingsJourneys(mobile: boolean) {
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

      const catalogue = (url: URL) => url.pathname === "/api/v1/workspaces";
      await testPage.route(catalogue, (route) => route.fulfill({ status: 503 }));
      await testPage.reload();
      await expect(testPage.getByRole("alert")).toHaveText("This page couldn't load");
      await capture(testPage, info, `settings-kanban-error-${suffix}.png`);
      await testPage.unroute(catalogue);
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
        testPage.getByRole("link", { name: "Manage apps in workspace settings" }),
      ).toHaveAttribute("href", /#workspace-apps$/);
      await testPage.goto("/settings");
      await expect(testPage.getByTestId(menuHost).getByTestId("settings-section-apps")).toHaveCount(
        0,
      );

      await setKanban(testPage, workspaces[0].id, true);
      await testPage.goto("/settings");
      const search = testPage.getByRole("searchbox", { name: "Search settings" });
      await search.fill("Kanban");
      await testPage.getByRole("link", { name: "Kanban", exact: true }).click();
      await expect(testPage).toHaveURL(new RegExp(`${APP_PATH}$`));
      await expect(
        testPage.getByRole("link", { name: `Workflows in ${workspaces[0].name}`, exact: true }),
      ).toHaveAttribute("href", `/settings/workspaces/${workspaces[0].id}/workflows`);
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

  // @covers AC-UI-WORKSPACE-APPS-002.2
  test("a failed Apps catalogue keeps the settings frame and retries the read", async ({
    testPage,
  }) => {
    const catalogue = (url: URL) => url.pathname === "/api/v1/workspaces";
    await testPage.route(catalogue, (route) => route.fulfill({ status: 503 }));
    await testPage.goto(APP_PATH);
    await expect(testPage.getByRole("alert")).toHaveText("This page couldn't load");
    await expect(
      testPage.getByRole("link", { name: "Manage apps in workspace settings" }),
    ).toHaveCount(0);
    await testPage.unroute(catalogue);
    await testPage.getByRole("button", { name: "Try again", exact: true }).click();
    await expect(testPage.getByRole("heading", { name: "Workspaces", exact: true })).toBeVisible();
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
