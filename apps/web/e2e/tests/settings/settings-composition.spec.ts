import { expect, test } from "../../fixtures/test-base";

test.describe("Settings composition", () => {
  test("uses one group padding layer", async ({ testPage }) => {
    for (const route of ["task-behavior", "appearance", "terminal-editors"]) {
      await testPage.goto(`/settings/preferences/${route}`);
      const cards = testPage.locator('[data-settings-group-card="true"]');
      await expect(cards.first()).toBeVisible();
      for (const card of await cards.all()) {
        const padding = await card.evaluate((element) => {
          const style = getComputedStyle(element);
          return [style.paddingTop, style.paddingBottom];
        });
        expect(padding).toEqual(["0px", "0px"]);
        if (route === "task-behavior") {
          const insets = await card.evaluate((element) => {
            const rows = element.querySelectorAll<HTMLElement>('[data-settings-row="true"]');
            const first = rows[0];
            const last = rows[rows.length - 1];
            const bounds = element.getBoundingClientRect();
            const style = getComputedStyle(element);
            return [
              first.getBoundingClientRect().top +
                parseFloat(getComputedStyle(first).paddingTop) -
                bounds.top -
                parseFloat(style.borderTopWidth),
              bounds.bottom -
                parseFloat(style.borderBottomWidth) -
                last.getBoundingClientRect().bottom +
                parseFloat(getComputedStyle(last).paddingBottom),
            ];
          });
          for (const inset of insets) expect(Math.abs(inset - 16)).toBeLessThanOrEqual(1);
        }
      }
    }
  });

  test("task behavior groups are expanded within their tabs", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/task-behavior");
    await expect(testPage.getByTestId("task-behavior-group")).toHaveCount(2);
    await expect(testPage.getByTestId("task-behavior-creating-title")).toBeVisible();
    await expect(testPage.getByTestId("task-behavior-archiving-title")).toBeVisible();
    await testPage.getByRole("tab", { name: "Conversation", exact: true }).click();
    await expect(testPage.getByTestId("task-behavior-conversation-title")).toBeVisible();
    await testPage.getByRole("tab", { name: "Runtime", exact: true }).click();
    await expect(testPage.getByTestId("message-queue-settings")).toBeVisible();
    await expect(testPage.getByTestId("session-capacity-settings")).toBeVisible();
    await expect(testPage.getByTestId("task-behavior-settings").locator("details")).toHaveCount(0);
  });

  test("search focuses a previously visited runtime tab", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/task-behavior#setting-message-queue");
    const input = testPage.getByTestId("message-queue-max-per-session");
    await expect(input).toBeVisible();
    await testPage.getByRole("tab", { name: "Tasks", exact: true }).click();
    const search = testPage
      .getByTestId("app-sidebar-settings-mode")
      .getByTestId("settings-search")
      .getByRole("searchbox");
    await search.fill("queue");
    await testPage
      .getByTestId("settings-search-results")
      .locator('[data-settings-search-motion-key="item:task-behavior-message-queue"]')
      .click();
    await expect(input).toBeVisible();
    await expect(input).toBeFocused();
  });

  test("preferences keep notification surfaces inside shared groups", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/notifications");

    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  test("appearance, notifications, and editors keep one frame per group", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/appearance");
    const themeRow = testPage.getByTestId("theme-settings-card");
    await expect(themeRow).toHaveAttribute("data-settings-row", "true");
    await expect(themeRow.locator('[data-slot="card"]')).toHaveCount(0);
    await expect(
      themeRow.locator('xpath=ancestor::*[@data-settings-group-card="true"]'),
    ).toHaveCount(1);

    const changesRow = testPage.getByTestId("changes-panel-layout-card");
    const changesTrigger = changesRow.getByTestId("changes-panel-layout-select");
    const changesDescriptionId = await changesTrigger.getAttribute("aria-describedby");
    expect(changesDescriptionId).toBeTruthy();
    await expect(changesRow.locator(`[id="${changesDescriptionId}"]`)).toBeVisible();

    await testPage.goto("/settings/preferences/notifications");
    const notificationsContent = testPage.locator('[data-settings-page-content="true"]');
    await expect(notificationsContent).toBeVisible();
    await expect(notificationsContent.locator(':scope > [data-slot="card"]')).toHaveCount(0);
    // Permission and sound stay compact rows. Provider settings, event subscriptions,
    // and the opt-in content formatter each own one expanded shared frame.
    const notificationGroupTitles = [
      "Push Notifications",
      "External Providers",
      "Webhooks",
      "Notification Events",
      "Notification content",
    ];
    const notificationGroups = notificationsContent.locator('[data-settings-group="true"]');
    await expect(notificationGroups).toHaveCount(notificationGroupTitles.length);
    for (const title of notificationGroupTitles) {
      const group = notificationGroups.filter({
        has: testPage.getByRole("heading", { name: title, exact: true }),
      });
      await expect(group).toHaveCount(1);
      await expect(group.getByRole("heading", { name: title, exact: true })).toBeVisible();
      await expect(group.locator(':scope > [data-settings-group-card="true"]')).toHaveCount(1);
      await expect(group.locator('[data-settings-group="true"]')).toHaveCount(0);
      await expect(group.locator("details")).toHaveCount(0);
    }
    await expect(
      notificationsContent.getByRole("combobox", { name: "Notification content" }).first(),
    ).toBeEnabled();
    await expect(testPage.getByTestId("notification-permission-group")).toHaveAttribute(
      "data-notification-preference-row",
      "true",
    );
    await expect(testPage.getByTestId("notification-sound-group")).toHaveAttribute(
      "data-notification-preference-row",
      "true",
    );
    await expect(notificationsContent.getByTestId("web-push-status")).toBeVisible();

    await testPage.goto("/settings/preferences/terminal-editors");
    const editorContent = testPage.locator('[data-settings-page-content="true"]').last();
    await expect(editorContent).toBeVisible();
    await expect(editorContent.locator(':scope > [data-slot="card"]')).toHaveCount(0);
    await expect(editorContent.locator('[data-settings-group="true"]')).toHaveCount(2);
  });

  test("agent executor surfaces keep resource and create groups visible", async ({ testPage }) => {
    await testPage.goto("/settings/agents");
    await expect(testPage.getByTestId("installed-agents-actions")).toBeVisible();
    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();

    await testPage.goto("/settings/executors");
    await expect(testPage.locator('[data-settings-group="true"]').last()).toBeVisible();
  });

  test("workspace integration surfaces keep tabs and group chrome intact", async ({
    testPage,
    seedData,
  }) => {
    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await expect(testPage.getByTestId("workspace-settings-shell")).toBeVisible();
    const repositoriesGroup = testPage.locator('[data-settings-group="true"]').first();
    await expect(repositoriesGroup).toBeVisible();
    await expect(
      repositoriesGroup.locator(':scope > [data-settings-group-card="true"]'),
    ).toHaveCount(0);

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/integrations/github`);
    await expect(testPage.getByTestId("workspace-settings-shell")).toBeVisible();
    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();
  });

  test("system account surfaces keep table and token lists under one heading", async ({
    testPage,
  }) => {
    await testPage.goto("/settings/system/users");
    await expect(testPage.getByTestId("users-table-card")).toBeVisible();
    await expect(testPage.getByRole("heading", { name: "Users", exact: true })).toHaveCount(1);

    await testPage.goto("/settings/account/tokens");
    await expect(testPage.getByTestId("api-tokens-card")).toBeVisible();
    await expect(testPage.getByRole("heading", { name: "API tokens", exact: true })).toHaveCount(1);
  });
});
