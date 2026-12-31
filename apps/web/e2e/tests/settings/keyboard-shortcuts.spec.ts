import {
  INTEGRATION_CHORD,
  navigateHomeWithinApp,
  recordIntegrationShortcut,
  saveIntegrationShortcuts,
} from "./integration-shortcuts-helpers";
import {
  openInstallDialog,
  uploadPackage,
  uninstallPluginFixture,
  PACKAGE_PATH,
  PLUGIN_ID,
} from "../plugins/plugin-test-helpers";
import { dwell } from "../../helpers/causal-waits";
import { closeQuickTerminalTab } from "../terminal/terminal-test-helpers";
import { test, expect } from "../../fixtures/test-base";

const KEYBOARD_SETTINGS_PATH = "/settings/preferences/keyboard-shortcuts";

test.describe("Keyboard Shortcuts Settings", () => {
  test.describe.configure({ retries: 1 });

  test("settings page shows all configurable shortcuts", async ({ testPage }) => {
    await testPage.goto(KEYBOARD_SETTINGS_PATH);

    await expect(testPage.locator("#chat-submit-key")).toBeVisible({ timeout: 10_000 });

    // Original 3 shortcuts
    await expect(testPage.getByTestId("shortcut-recorder-SEARCH")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-PALETTE_TASK_ACTIONS")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-FILE_SEARCH")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-QUICK_CHAT")).toBeVisible();

    // Newly exposed shortcuts
    await expect(testPage.getByTestId("shortcut-recorder-BOTTOM_TERMINAL")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-TOGGLE_SIDEBAR")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-COMMAND_PANEL")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-NEW_TASK")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-FOCUS_INPUT")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-FOCUS_PASSTHROUGH_INPUT")).toBeVisible();
    await expect(testPage.getByText("Focus CLI Chat Input")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-TOGGLE_PLAN_MODE")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-TASK_SWITCHER")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-TASK_SWITCHER_REVERSE")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-REVERSE_SEARCH")).toBeVisible();
    await expect(testPage.getByTestId("shortcut-recorder-WORKSPACE_PICKER")).toBeVisible();
    await expect(testPage.getByText("Open Workspace Picker")).toBeVisible();
    // @covers AC-UI-COMPOSER-SEND-NOW-001.4
    await expect(testPage.getByTestId("shortcut-recorder-SEND_NOW")).toContainText("Shift+Enter");
  });

  // @covers AC-UI-QUICK-TERMINAL-004.1
  test("saves, replaces and clears the Quick Terminal shortcut", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const { settings } = await apiClient.getUserSettings();
    const previous = (settings.keyboard_shortcuts ?? {}) as Record<string, unknown>;
    const recorder = testPage.getByTestId("shortcut-recorder-QUICK_TERMINAL");
    const save = async () => {
      await saveIntegrationShortcuts(testPage);
      await testPage.reload();
    };
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    const press = (key: string) => testPage.keyboard.press(`${modifier}+Shift+${key}`);
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    const tab = dialog.getByTestId("quick-terminal-tab");
    const expectInactive = async (key: string) => {
      const requests: string[] = [];
      const track = (request: import("@playwright/test").Request) => {
        if (
          /^\/api\/v1\/(quick-terminal-tabs|host-shell\/start)$/.test(
            new URL(request.url()).pathname,
          )
        )
          requests.push(request.method());
      };
      testPage.on("request", track);
      try {
        await press(key);
        await dwell(
          testPage,
          300,
          "negative-assertion",
          "A stale shortcut must not start asynchronous terminal lookup or creation",
        );
        expect(requests).toEqual([]);
        await expect(dialog).toBeHidden();
      } finally {
        testPage.off("request", track);
      }
    };
    try {
      await apiClient.saveUserSettings({ keyboard_shortcuts: {} });
      await testPage.goto(KEYBOARD_SETTINGS_PATH);
      await testPage.getByRole("textbox", { name: "Search shortcuts" }).fill("Quick Terminal");
      await expect(recorder).toHaveText("Unbound");
      await prCapture.screenshot("desktop-unbound", {
        caption: "Optional Quick Terminal shortcut",
      });
      for (const key of ["y", "u"]) {
        await recorder.click();
        await expect(recorder).toHaveAttribute("data-shortcut-recording", "true");
        if (key === "y")
          await prCapture.screenshot("desktop-recording", { caption: "Recording the shortcut" });
        await press(key);
        await save();
        await expect(recorder).toContainText(key.toUpperCase());
        await recorder.scrollIntoViewIfNeeded();
      }
      await prCapture.screenshot("desktop-bound", { caption: "Saved Quick Terminal binding" });
      await recorder.click();
      await expect(recorder).toHaveAttribute("data-shortcut-recording", "true");
      await expectInactive("u");
      await expect(recorder).toHaveAttribute("data-shortcut-recording", "false");
      await expect(recorder).toContainText("U");
      await navigateHomeWithinApp(testPage);
      await expectInactive("y");
      await press("u");
      await expect(tab).toHaveCount(1);
      await expect(dialog.getByTestId("quick-terminal-terminal")).toBeVisible();
      await press("u");
      await expect(dialog).toBeHidden();
      await press("u");
      await expect(tab).toBeVisible();
      await closeQuickTerminalTab(testPage, tab);
      await expect(tab).toHaveCount(0);
      await testPage.goto(KEYBOARD_SETTINGS_PATH);
      await recorder.locator("..").getByTitle(/Reset/).click();
      await save();
      await expect(recorder).toHaveText("Unbound");
      await recorder.scrollIntoViewIfNeeded();
      await prCapture.screenshot("desktop-reset", { caption: "Quick Terminal reset to unbound" });
      await navigateHomeWithinApp(testPage);
      await expectInactive("u");
    } finally {
      try {
        if (await tab.isVisible()) await closeQuickTerminalTab(testPage, tab);
      } finally {
        await apiClient.saveUserSettings({ keyboard_shortcuts: previous });
      }
    }
  });

  test("can record a new shortcut and persist it", async ({ testPage, apiClient, seedData }) => {
    // Reset settings to defaults
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      keyboard_shortcuts: {},
    });

    await testPage.goto(KEYBOARD_SETTINGS_PATH);

    // Find the BOTTOM_TERMINAL recorder and verify it shows the default (Cmd+J or Ctrl+J)
    const recorder = testPage.getByTestId("shortcut-recorder-BOTTOM_TERMINAL");
    await expect(recorder).toBeVisible({ timeout: 10_000 });

    // Click to start recording
    await recorder.click();
    await expect(recorder.getByText("Press a key combo...")).toBeVisible({ timeout: 3_000 });

    // Press a new key combo: Ctrl+Shift+T
    await testPage.keyboard.press("Control+Shift+t");

    // Verify the recorder displays the new combo (recording should have stopped)
    await expect(recorder.getByText("Press a key combo...")).not.toBeVisible({ timeout: 3_000 });
    // The Kbd element should now show the new shortcut
    await expect(recorder).toContainText("T", { timeout: 3_000 });

    const floatingSave = testPage.getByTestId("settings-floating-save");
    await floatingSave.getByRole("button", { name: "Save changes" }).click();
    await expect(floatingSave).not.toBeVisible({ timeout: 10_000 });

    // Reload the page and verify the shortcut persisted
    await testPage.goto(KEYBOARD_SETTINGS_PATH);
    const recorderAfterReload = testPage.getByTestId("shortcut-recorder-BOTTOM_TERMINAL");
    await expect(recorderAfterReload).toBeVisible({ timeout: 10_000 });
    await expect(recorderAfterReload).toContainText("T");
  });

  test("can reset a customized shortcut back to unbound", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Set a custom shortcut via API
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      keyboard_shortcuts: {
        TOGGLE_SIDEBAR: { key: "x", modifiers: { ctrlOrCmd: true } },
      },
    });

    await testPage.goto(KEYBOARD_SETTINGS_PATH);

    const recorder = testPage.getByTestId("shortcut-recorder-TOGGLE_SIDEBAR");
    await expect(recorder).toBeVisible({ timeout: 10_000 });

    // Should show the custom shortcut (X)
    await expect(recorder).toContainText("X", { timeout: 3_000 });

    // Click reset (TOGGLE_SIDEBAR has no default binding, so reset clears it)
    const row = recorder.locator("..");
    const resetButton = row.getByTitle(/Reset/);
    await expect(resetButton).toBeVisible();
    await resetButton.click();

    // Should now show "Unbound"
    await expect(recorder).toContainText("Unbound", { timeout: 3_000 });
  });

  test("customized command panel shortcut opens the panel", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Override SEARCH (command panel) shortcut to Ctrl+Shift+O
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      keyboard_shortcuts: {
        SEARCH: { key: "o", modifiers: { ctrlOrCmd: true, shift: true } },
      },
    });

    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");

    // Press the NEW shortcut — command panel should open
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${modifier}+Shift+o`);

    const dialog = testPage.getByRole("dialog");
    await expect(dialog).toBeVisible({ timeout: 5_000 });

    // Close the dialog
    await testPage.keyboard.press("Escape");
    await expect(dialog).not.toBeVisible({ timeout: 3_000 });
  });

  test("customized task switcher shortcut opens the recent task switcher", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      keyboard_shortcuts: {
        TASK_SWITCHER: { key: "y", modifiers: { ctrlOrCmd: true, shift: true } },
      },
    });

    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");

    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.down(modifier);
    await testPage.keyboard.down("Shift");
    await testPage.keyboard.press("y");

    await expect(testPage.getByTestId("recent-task-switcher")).toBeVisible({ timeout: 5_000 });
    await testPage.keyboard.up(modifier);
    await testPage.keyboard.up("Shift");
    await expect(testPage.getByTestId("recent-task-switcher")).not.toBeVisible({ timeout: 5_000 });
  });
});

// @covers AC-UI-INTEGRATION-PAGE-SHORTCUTS-001.1-.6, .8
// Unit tests provide behavioral RED; these scenarios prove real routing and persistence.
test.describe("Integration navigation hotkeys", () => {
  let baseline: Record<string, unknown>;
  test.beforeEach(async ({ testPage, apiClient }) => {
    void testPage;
    baseline =
      ((await apiClient.getUserSettings()).settings.keyboard_shortcuts as Record<
        string,
        unknown
      >) ?? {};
    await apiClient.saveUserSettings({ keyboard_shortcuts: {} });
  });
  test.afterEach(async ({ apiClient }) => {
    await apiClient.saveUserSettings({ keyboard_shortcuts: baseline });
  });

  test("keeps a draft through phone and desktop boundaries with usable controls", async ({
    testPage,
    prCapture,
  }, testInfo) => {
    await testPage.goto(KEYBOARD_SETTINGS_PATH);
    const recorder = await recordIntegrationShortcut(testPage, "github");
    const row = recorder.locator("..").locator("..");
    const label = row.getByText("Open GitHub", { exact: true });
    for (const width of [767, 768, 1280]) {
      await testPage.setViewportSize({ width, height: 900 });
      await expect(recorder).toContainText("G");
      await expect(recorder).toHaveAttribute("data-settings-dirty", "true");
      await expect(row).toHaveCSS("flex-direction", width < 768 ? "column" : "row");
      await recorder.scrollIntoViewIfNeeded();
      const [box, labelBox] = await Promise.all([recorder.boundingBox(), label.boundingBox()]);
      if (width < 768) {
        expect(box!.height).toBeGreaterThanOrEqual(44);
        expect(box!.y).toBeGreaterThanOrEqual(labelBox!.y + labelBox!.height);
      } else {
        expect(box!.height).toBeGreaterThanOrEqual(28);
        expect(box!.height).toBeLessThan(44);
      }
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
        ),
      ).toBe(false);
    }
    await testPage.screenshot({ path: testInfo.outputPath("integration-shortcuts-desktop.png") });
    await expect(recorder).toHaveAccessibleDescription("Ctrl+Alt+G");
    await prCapture.screenshot("integration-keybindings", {
      caption: "Integration hotkeys in Keyboard Shortcuts settings",
    });
    await saveIntegrationShortcuts(testPage);
    await testPage.reload();
    await expect(recorder).toContainText("G");
  });

  test("preserves the command panel and keyboard focus for conflicting saved bindings", async ({
    testPage,
    apiClient,
  }) => {
    await apiClient.saveUserSettings({
      keyboard_shortcuts: {
        "integration:github": { key: "p", modifiers: { ctrlOrCmd: true, shift: true } },
      },
    });
    await testPage.goto(KEYBOARD_SETTINGS_PATH);
    const recorder = testPage.getByTestId("shortcut-recorder-integration:github");
    await expect(recorder).toBeVisible();
    await testPage.keyboard.press("Control+Shift+p");
    await expect(testPage.getByRole("dialog")).toBeVisible();
    await expect(testPage).toHaveURL(new RegExp(`${KEYBOARD_SETTINGS_PATH}$`));
    await testPage.keyboard.press("Escape");
    await apiClient.saveUserSettings({
      keyboard_shortcuts: { "integration:github": { key: "Tab" } },
    });
    await testPage.reload();
    await expect(recorder).toContainText("Tab");
    await recorder.focus();
    await testPage.keyboard.press("Tab");
    await expect(recorder).not.toBeFocused();
    await expect(testPage).toHaveURL(new RegExp(`${KEYBOARD_SETTINGS_PATH}$`));
    await recorder.click();
    await expect(recorder).toHaveAccessibleDescription("Press a key combo...");
    await testPage.keyboard.press("Tab");
    await expect(recorder).toHaveAttribute("data-shortcut-recording", "false");
    await expect(recorder).not.toBeFocused();
    await expect(recorder).toHaveAccessibleDescription("Tab");
  });

  const destinations = [
    ["github", "/github"],
    ["gitlab", "/gitlab"],
    ["jira", "/jira"],
    ["linear", "/linear"],
    ["sentry", "/settings/integrations/sentry"],
  ] as const;

  test.describe("integration-page lifecycle", () => {
    test.describe.configure({ retries: 0 });

    for (const [slug, destination] of destinations) {
      test(`records, saves, reloads, opens and resets ${slug}`, async ({
        testPage,
        apiClient,
        seedData,
      }) => {
        await testPage.goto(KEYBOARD_SETTINGS_PATH);
        for (const [candidateSlug] of destinations) {
          await expect(
            testPage.getByTestId(`shortcut-recorder-integration:${candidateSlug}`),
          ).toContainText("Unbound");
        }
        await recordIntegrationShortcut(testPage, slug);
        await saveIntegrationShortcuts(testPage);
        await testPage.reload();
        const recorder = testPage.getByTestId(`shortcut-recorder-integration:${slug}`);
        await expect(recorder).toContainText("G");
        // Re-recording the already saved chord must stay in settings.
        await recordIntegrationShortcut(testPage, slug);
        await expect(testPage).toHaveURL(new RegExp(`${KEYBOARD_SETTINGS_PATH}$`));
        await navigateHomeWithinApp(testPage);
        await testPage.keyboard.press(INTEGRATION_CHORD);
        const expectedDestination =
          slug === "sentry"
            ? `/settings/workspaces/${seedData.workspaceId}/integrations/sentry`
            : destination;
        await expect(testPage).toHaveURL(new RegExp(`${expectedDestination}$`));
        await testPage.goto(KEYBOARD_SETTINGS_PATH);
        await recorder
          .locator("..")
          .getByRole("button", { name: "Reset (clear shortcut)" })
          .click();
        await saveIntegrationShortcuts(testPage);
        await testPage.reload();
        await expect(recorder).toContainText("Unbound");
        expect(
          (await apiClient.getUserSettings()).settings.keyboard_shortcuts ?? {},
        ).not.toHaveProperty(`integration:${slug}`);
        await navigateHomeWithinApp(testPage);
        await testPage.keyboard.press("Control+k");
        await expect(testPage.getByRole("dialog")).toBeVisible();
      });
    }
  });

  test("warns about conflicting navigation chords and navigates once", async ({ testPage }) => {
    await testPage.goto(KEYBOARD_SETTINGS_PATH);
    await recordIntegrationShortcut(testPage, "github");
    await recordIntegrationShortcut(testPage, "jira");
    await expect(testPage.getByTitle("Same shortcut as: Open Jira")).toBeVisible();
    await expect(testPage.getByTitle("Same shortcut as: Open GitHub")).toBeVisible();
    await saveIntegrationShortcuts(testPage);
    await navigateHomeWithinApp(testPage);
    await testPage.keyboard.press(INTEGRATION_CHORD);
    await expect(testPage).toHaveURL(/\/github$/);
  });

  test("keeps failed saves retryable without activating the draft", async ({ testPage }) => {
    await testPage.goto(KEYBOARD_SETTINGS_PATH);
    const recorder = await recordIntegrationShortcut(testPage, "github");
    await testPage.route("**/api/v1/user/settings", async (route) => {
      if (route.request().method() === "PATCH")
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "Save failed" }),
        });
      else await route.continue();
    });
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    await expect(testPage.getByRole("button", { name: "Retry save" })).toBeVisible();
    await expect(recorder).toHaveAttribute("data-settings-dirty", "true");
    await testPage.unroute("**/api/v1/user/settings");
    await saveIntegrationShortcuts(testPage);
    await testPage.reload();
    await expect(recorder).toContainText("G");
  });

  test("opens a packaged plugin integration and retains its binding across disable", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    try {
      await openInstallDialog(testPage);
      await uploadPackage(testPage, PACKAGE_PATH);
      await expect(testPage.getByTestId(`plugin-row-${PLUGIN_ID}`)).toContainText("Active", {
        timeout: 30_000,
      });
      await testPage.goto(KEYBOARD_SETTINGS_PATH);
      const slug = `plugin:${PLUGIN_ID}:e2e-integration`;
      const recorder = await recordIntegrationShortcut(testPage, slug);
      await saveIntegrationShortcuts(testPage);
      await testPage.goto("/");
      await expect(testPage.getByTestId("plugin-nav-item-e2e-hello")).toBeVisible();
      await testPage.keyboard.press(INTEGRATION_CHORD);
      await expect(testPage.locator("#hello-plugin-page")).toBeVisible();
      await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);
      await testPage.getByRole("button", { name: "Disable", exact: true }).click();
      await expect(testPage.getByRole("button", { name: "Enable", exact: true })).toBeVisible();
      await testPage.goto(KEYBOARD_SETTINGS_PATH);
      await expect(recorder).toHaveCount(0);
      expect((await apiClient.getUserSettings()).settings.keyboard_shortcuts).toHaveProperty(
        `integration:${slug}`,
      );
      await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);
      await testPage.getByRole("button", { name: "Enable", exact: true }).click();
      await expect(testPage.getByRole("button", { name: "Disable", exact: true })).toBeVisible();
      await testPage.goto("/");
      await expect(testPage.getByTestId("plugin-nav-item-e2e-hello")).toBeVisible();
      await testPage.keyboard.press(INTEGRATION_CHORD);
      await expect(testPage.locator("#hello-plugin-page")).toBeVisible();
    } finally {
      await uninstallPluginFixture(apiClient);
    }
  });
});

// @covers AC-TASKS-PALETTE-ACTIONS-002.2
test("task action shortcut can be changed, cleared and reset independently", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const id = "PALETTE_TASK_ACTIONS";
  const capture = (name: string) =>
    page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
  await apiClient.saveUserSettings({ workspace_id: seedData.workspaceId, keyboard_shortcuts: {} });
  await apiClient.seedTask(seedData.workspaceId, "Rebound target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await page.goto(KEYBOARD_SETTINGS_PATH);
  const recorder = page.getByTestId("shortcut-recorder-" + id);
  const save = async () => {
    await saveIntegrationShortcuts(page);
    await page.reload();
  };
  await expect(recorder).toContainText("K");
  await capture("settings");
  for (const key of ["a", "Tab"]) {
    await recorder.click();
    await page.keyboard.press(key);
    await expect(page.getByText("Use Ctrl, Command or Alt with a regular key.")).toBeVisible();
    await expect(recorder).toContainText("K");
  }
  await capture("invalid");
  await recorder.click();
  await page.keyboard.press("Control+j");
  await expect(page.getByTitle(/Same shortcut as: .*erminal/).first()).toBeVisible();
  await capture("warning");
  await recorder.click();
  await page.keyboard.press("Alt+j");
  await save();
  await expect(recorder).toContainText("J");
  await expect(page.getByTestId("shortcut-recorder-SEARCH")).toContainText("K");
  const searchForTask = async () => {
    await navigateHomeWithinApp(page);
    await page.keyboard.press("Control+k");
    const palette = page.getByRole("dialog").filter({ has: page.getByRole("combobox") });
    await expect(palette.getByRole("combobox")).toBeFocused();
    await palette.getByRole("combobox").fill("Rebound target");
    await expect(palette.getByRole("option").filter({ hasText: "Rebound target" })).toBeVisible();
    await page.keyboard.press("Tab");
  };
  await searchForTask();
  await expect(page.getByTestId("palette-task-actions-trigger")).toContainText("J");
  await capture("rebound");
  await page.keyboard.press("Alt+j");
  await expect(page.getByTestId("palette-task-actions").getByRole("combobox")).toBeFocused();
  await page.goto(KEYBOARD_SETTINGS_PATH);
  const row = recorder.locator("..");
  await row.getByRole("button", { name: "Clear shortcut" }).click();
  await save();
  await expect(row.getByRole("button", { name: "Reset to default" })).toBeVisible();
  expect((await apiClient.getUserSettings()).settings.keyboard_shortcuts?.[id]?.key).toBe("");
  await searchForTask();
  const trigger = page.getByTestId("palette-task-actions-trigger");
  await expect(trigger).toHaveText("Actions");
  await capture("cleared");
  await trigger.click();
  await expect(page.getByTestId("palette-task-actions").getByRole("combobox")).toBeFocused();
  await page.goto(KEYBOARD_SETTINGS_PATH);
  await row.getByRole("button", { name: "Reset to default" }).click();
  await save();
  await expect(recorder).toContainText("K");
});
