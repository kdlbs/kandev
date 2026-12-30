import { expect, test } from "../../fixtures/test-base";
import { readWorkspace, setKanban } from "./workspace-apps-kanban-helpers";

const APP_PATH = "/settings/apps/kanban";

export function workspaceAppsSettingsJourneys(mobile: boolean) {
  const menuHost = mobile ? "settings-index" : "app-sidebar";
  test("first visual capture of Apps navigation and the Kanban settings page", async ({
    testPage,
    seedData,
  }, info) => {
    test.setTimeout(75_000);
    const size = mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 };
    await testPage.setViewportSize(size);
    await setKanban(testPage, seedData.workspaceId, true);
    await testPage.goto("/settings");
    for (const theme of ["light", "dark"] as const) {
      await testPage.evaluate((value) => localStorage.setItem("theme", value), theme);
      await testPage.goto("/settings");
      await expect(testPage.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
      const group = testPage.getByTestId(menuHost).getByTestId("settings-section-apps");
      await group.evaluate((element) => element.scrollIntoView({ block: "center" }));
      const row = group.getByRole("link", { name: "Kanban", exact: true });
      await expect(row).toBeInViewport();
      const suffix = `${size.width}x${size.height}-${theme}`;
      await testPage.screenshot({
        path: info.outputPath(`settings-apps-menu-${suffix}.png`),
        animations: "disabled",
        scale: "css",
      });
      await row.click();
      await expect(testPage).toHaveURL(new RegExp(`${APP_PATH}$`));
      await expect(testPage.getByRole("heading", { name: "Kanban", exact: true })).toBeVisible();
      await expect(testPage.getByText("Used in", { exact: true })).toBeVisible();
      await expect(testPage.getByRole("link", { name: /^Workflows in / }).first()).toBeVisible();
      await testPage.screenshot({
        path: info.outputPath(`settings-kanban-page-${suffix}.png`),
        animations: "disabled",
        scale: "css",
      });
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
        testPage.getByRole("heading", { name: "Kanban is off in all your workspaces" }),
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
  test("a failed Apps catalogue keeps settings recovery and retries the read", async ({
    testPage,
  }) => {
    const catalogue = (url: URL) => url.pathname === "/api/v1/workspaces";
    await testPage.route(catalogue, (route) => route.fulfill({ status: 503 }));
    await testPage.goto(APP_PATH);
    await expect(testPage.getByRole("heading", { name: "This page couldn't load" })).toBeVisible();
    await expect(
      testPage.getByRole("link", { name: "Manage apps in workspace settings" }),
    ).toBeVisible();
    await testPage.unroute(catalogue);
    await testPage.getByRole("button", { name: "Try again", exact: true }).click();
    await expect(testPage.getByText("Used in", { exact: true })).toBeVisible();
  });
}
