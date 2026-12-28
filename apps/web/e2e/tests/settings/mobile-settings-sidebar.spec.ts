import { test, expect } from "../../fixtures/test-base";

test.describe("Mobile settings navigation", () => {
  test("keeps the desktop settings sidebar hidden without leaking the old active text", async ({
    testPage,
  }) => {
    await testPage.goto("/settings");

    await expect(testPage.getByRole("link", { name: /Appearance/ })).toBeVisible();
    await expect(testPage.getByRole("link", { name: /Terminal/ })).toBeVisible();
    await expect(testPage.getByText("[active]")).toHaveCount(0);
    await expect(testPage.getByTestId("app-sidebar")).toBeHidden();

    const takeover = testPage.getByTestId("app-sidebar-settings-mode");

    await expect(takeover).toBeHidden();
    await expect(testPage.getByTestId("settings-mobile-menu-button")).toHaveCount(0);
    await expect(testPage.getByTestId("settings-mobile-menu")).toHaveCount(0);
  });

  test("shows the workspace breadcrumb and orders secrets after automations", async ({
    testPage,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/secrets`);

    await expect(testPage.getByRole("navigation", { name: "Breadcrumb" })).toContainText(
      "E2E Workspace",
    );

    // The tab strip is the only workspace-level navigation: the settings menu
    // holds no workspace rows, and Settings renders no nav sheet at all — on a
    // phone `/settings` is the menu, as its own route.
    const hrefs = await testPage
      .getByTestId("workspace-settings-tabs")
      .locator("a")
      .evaluateAll((links) =>
        links
          .map((link) => link.getAttribute("href"))
          .filter((href): href is string => Boolean(href)),
      );

    const automationsIndex = hrefs.indexOf(
      `/settings/workspaces/${seedData.workspaceId}/automations`,
    );
    const secretsIndex = hrefs.indexOf(`/settings/workspaces/${seedData.workspaceId}/secrets`);
    expect(automationsIndex).toBeGreaterThanOrEqual(0);
    expect(secretsIndex).toBeGreaterThan(automationsIndex);
  });

  test("keeps the settings title and actions visible beside a long workspace name", async ({
    testPage,
    apiClient,
  }) => {
    const workspace = await apiClient.createWorkspace(
      "Platform infrastructure and product engineering",
    );
    await testPage.setViewportSize({ width: 320, height: 660 });
    await testPage.goto(`/settings/workspaces/${workspace.id}/secrets`);

    const breadcrumb = testPage.getByRole("navigation", { name: "Breadcrumb" });
    const title = breadcrumb.locator('[data-slot="breadcrumb-page"] span').first();
    const chat = testPage.getByTestId("config-chat-header-action").getByRole("button");
    await expect(title).toHaveText("Secrets");
    await expect(chat).toBeVisible();
    await expect(testPage.getByTestId("settings-close-button")).toBeInViewport({ ratio: 1 });
    await expect
      .poll(() => title.evaluate((element) => element.scrollWidth - element.clientWidth))
      .toBeLessThanOrEqual(1);
    const [titleBox, chatBox] = await Promise.all([title.boundingBox(), chat.boundingBox()]);
    expect(titleBox!.x + titleBox!.width).toBeLessThan(chatBox!.x);

    await breadcrumb.getByRole("button", { name: "Show more breadcrumbs" }).tap();
    await expect(testPage.getByRole("menuitem", { name: workspace.name })).toBeVisible();
  });
});
