import { type Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { assertLocatorWithinViewportX } from "../../helpers/layout-assertions";
import { closeQuickTerminalTab, expectQuickTerminalFits } from "./terminal-test-helpers";

const QUICK_CHAT_TITLE = "Quick Chat";

async function readQuickTerminalBuffer(page: Page): Promise<string> {
  return page.evaluate(() => {
    const container = document.querySelector('[data-testid="quick-terminal-terminal"]') as
      | (HTMLDivElement & { __xtermReadBuffer?: () => string })
      | null;
    return container?.__xtermReadBuffer?.() ?? "";
  });
}

async function waitForTerminalReady(page: Page) {
  await expect
    .poll(() => readQuickTerminalBuffer(page), {
      timeout: 15_000,
      message: "Waiting for Quick Chat terminal shell prompt",
    })
    .not.toBe("");
}

async function runCommandAndWaitForOutput(page: Page, command: string, expected: string) {
  await page.getByTestId("quick-terminal-terminal").click();
  await page.keyboard.type(command);
  await page.keyboard.press("Enter");
  await expect
    .poll(() => readQuickTerminalBuffer(page), {
      timeout: 10_000,
      message: `Waiting for terminal output ${expected}`,
    })
    .toContain(expected);
}

async function closeSurvivingQuickTerminals(page: Page, launcherTestId: string) {
  const dialog = page.getByRole("dialog", { name: QUICK_CHAT_TITLE });
  if (!(await dialog.isVisible().catch(() => false))) {
    const launcher = page.getByTestId(launcherTestId);
    if (await launcher.isVisible().catch(() => false)) await launcher.click();
  }
  if (!(await dialog.isVisible().catch(() => false))) return;

  const tabs = dialog.locator('[data-testid="quick-terminal-tab"]');
  for (let attempts = 0; attempts < 8; attempts += 1) {
    const count = await tabs.count();
    if (count === 0) return;
    await closeQuickTerminalTab(page, tabs.nth(count - 1));
    await expect(tabs).toHaveCount(count - 1, { timeout: 10_000 });
  }
}

test.describe("quick terminal tabs", () => {
  // @covers AC-UI-QUICK-TERMINAL-004.2, AC-UI-QUICK-TERMINAL-004.3
  test("toggles the same host shell from terminal focus and chat", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const { settings } = await apiClient.getUserSettings();
    const chord = process.platform === "darwin" ? "Meta+Shift+y" : "Control+Shift+y";
    const toggle = () => testPage.keyboard.press(chord);
    const dialog = testPage.getByRole("dialog", { name: QUICK_CHAT_TITLE });
    const terminal = dialog.getByTestId("quick-terminal-terminal");
    try {
      await apiClient.saveUserSettings({
        sidebar_fast_actions_enabled: true,
        sidebar_new_task_style: "compact",
        keyboard_shortcuts: {
          QUICK_TERMINAL: { key: "y", modifiers: { ctrlOrCmd: true, shift: true } },
        },
      });
      await testPage.goto("/");
      await expect(testPage.getByTestId("sidebar-quick-terminal-shortcut")).toBeVisible();
      await toggle();
      await waitForTerminalReady(testPage);
      await runCommandAndWaitForOutput(testPage, "qt_pid=$$; echo ready-$((3+4))", "ready-7");
      await prCapture.screenshot("desktop-terminal", {
        caption: "Host terminal opened by shortcut",
      });
      await toggle();
      await expect(dialog).toBeHidden();
      await prCapture.screenshot("desktop-dismissed", {
        caption: "Workspace after keyboard dismissal",
      });
      await toggle();
      await waitForTerminalReady(testPage);
      await runCommandAndWaitForOutput(
        testPage,
        '[ "$qt_pid" = "$$" ] && echo same-$((4+5))',
        "same-9",
      );
      await expect(dialog.getByTestId("quick-terminal-tab")).toHaveCount(1);
      await prCapture.screenshot("desktop-reopened", {
        caption: "Same host shell after reopening",
      });
      await toggle();
      await expect(dialog).toBeHidden();
      await testPage.getByTestId("sidebar-quick-chat-shortcut").click();
      await expect(dialog).toBeVisible();
      await toggle();
      await expect(terminal).toBeVisible();
      await waitForTerminalReady(testPage);
      await terminal.click();
      await testPage.keyboard.type("exit");
      await testPage.keyboard.press("Enter");
      const recovery = dialog.getByRole("button", { name: "Start new shell" });
      await expect(recovery).toBeVisible();
      await toggle();
      await expect(dialog).toBeHidden();
      await toggle();
      await expect(recovery).toBeVisible();
      await prCapture.screenshot("desktop-exited", {
        caption: "Exited terminal remains available for explicit recovery",
      });
    } finally {
      await closeSurvivingQuickTerminals(testPage, "sidebar-quick-terminal-shortcut");
      await apiClient.saveUserSettings({
        keyboard_shortcuts: (settings.keyboard_shortcuts ?? {}) as Record<string, unknown>,
        sidebar_fast_actions_enabled: settings.sidebar_fast_actions_enabled,
        sidebar_new_task_style: settings.sidebar_new_task_style,
      });
    }
  });

  test("creates, detaches, reuses, switches, and closes independent terminals", async ({
    testPage,
    apiClient,
  }) => {
    await apiClient.saveUserSettings({
      sidebar_fast_actions_enabled: true,
      sidebar_new_task_style: "compact",
    });
    await testPage.goto("/");
    try {
      const terminalButton = testPage.getByTestId("sidebar-quick-terminal-shortcut");
      const quickChatButton = testPage.getByTestId("sidebar-quick-chat-shortcut");
      await expect(terminalButton).toBeVisible();
      await expect(quickChatButton).toBeVisible();
      const utilities = testPage.getByTestId("sidebar-quick-actions");
      await expect(utilities.getByRole("button").first()).toHaveAttribute(
        "data-testid",
        "sidebar-quick-terminal-shortcut",
      );
      await expect(utilities.getByRole("button").last()).toHaveAttribute(
        "data-testid",
        "sidebar-quick-chat-shortcut",
      );

      await terminalButton.click();
      const dialog = testPage.getByRole("dialog", { name: QUICK_CHAT_TITLE });
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("quick-terminal-tab-panel")).toBeVisible();
      await expect(dialog.getByTestId("quick-terminal-terminal")).toBeVisible();
      await expect(dialog.getByTestId("host-shell-done")).toHaveCount(0);
      await waitForTerminalReady(testPage);
      await runCommandAndWaitForOutput(
        testPage,
        "export KANDEV_QT_ONE=QUICK_TERMINAL_ONE && echo $KANDEV_QT_ONE",
        "QUICK_TERMINAL_ONE",
      );
      await expect(dialog.locator('[data-testid="quick-terminal-tab"]')).toHaveCount(1);

      // Phone layout is width-driven even with a fine pointer. Resizing must
      // retain the same host shell while toggling the shortcut presentation.
      const desktopViewport = testPage.viewportSize()!;
      await expect(dialog.getByTestId("mobile-terminal-keybar")).toHaveCount(0);
      await expectQuickTerminalFits(dialog);
      await testPage.setViewportSize({ width: 1280, height: 900 });
      await runCommandAndWaitForOutput(
        testPage,
        "printf '\\033[999;1HLAST%s' _ROW && read marker",
        "LAST_ROW",
      );
      await expectQuickTerminalFits(dialog, "LAST_ROW");
      await testPage.keyboard.press("Enter");
      await testPage.setViewportSize({ width: 767, height: desktopViewport.height });
      const ctrl = dialog.getByTestId("keybar-key-ctrl");
      await expect(ctrl).toBeVisible();
      expect((await ctrl.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await expectQuickTerminalFits(dialog);
      await testPage.setViewportSize({ width: 768, height: desktopViewport.height });
      await expect(dialog.getByTestId("mobile-terminal-keybar")).toHaveCount(0);
      await expectQuickTerminalFits(dialog);
      await testPage.setViewportSize(desktopViewport);
      await expectQuickTerminalFits(dialog);
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_ONE", "QUICK_TERMINAL_ONE");

      // The descriptor and detached PTY survive a full page reload. The
      // launcher must reattach the existing shell instead of creating a
      // second terminal.
      await testPage.reload();
      await expect(terminalButton).toBeVisible();
      await terminalButton.click();
      await expect(dialog).toBeVisible();
      await expect(dialog.locator('[data-testid="quick-terminal-tab"]')).toHaveCount(1);
      await expect(dialog.getByTestId("quick-terminal-tab-panel")).toBeVisible();
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_ONE", "QUICK_TERMINAL_ONE");

      // Dismissing the shared surface detaches the terminal but does not stop it.
      await testPage.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(terminalButton).toBeFocused();
      await expect(testPage.getByRole("tooltip", { name: "Quick terminal" })).toBeVisible();

      await terminalButton.click();
      await expect(dialog).toBeVisible();
      await expect(dialog.locator('[data-testid="quick-terminal-tab"]')).toHaveCount(1);
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_ONE", "QUICK_TERMINAL_ONE");

      // The grouped menu's New Terminal action always creates a second PTY.
      // Radix marks the rest of the page aria-hidden while the menu is open, so
      // the `dialog` role locator stops resolving; measure the trigger before
      // opening and reference the menu content by its page-level test id.
      const addMenuTrigger = testPage.getByTestId("quick-chat-add-menu-trigger");
      await expect(addMenuTrigger).toBeVisible();
      const addMenuTriggerBox = await addMenuTrigger.boundingBox();
      await addMenuTrigger.click();
      const addMenu = testPage.getByTestId("quick-chat-add-menu-content");
      await expect(addMenu).toBeVisible();
      const addMenuBox = await addMenu.boundingBox();
      expect(addMenuTriggerBox).not.toBeNull();
      expect(addMenuBox).not.toBeNull();
      expect(addMenuBox!.x).toBeGreaterThanOrEqual(addMenuTriggerBox!.x - 2);
      await assertLocatorWithinViewportX(addMenu, "desktop quick chat add menu");
      await expect(testPage.getByText("Agents", { exact: true })).toBeVisible();
      await expect(testPage.getByText("Terminals", { exact: true })).toBeVisible();
      await testPage.getByTestId("quick-chat-new-terminal").click();
      await expect(dialog.locator('[data-testid="quick-terminal-tab"]')).toHaveCount(2);
      await waitForTerminalReady(testPage);
      await runCommandAndWaitForOutput(
        testPage,
        "export KANDEV_QT_TWO=QUICK_TERMINAL_TWO && echo $KANDEV_QT_TWO",
        "QUICK_TERMINAL_TWO",
      );

      const terminalTabs = dialog.locator('[data-testid="quick-terminal-tab"]');
      await expect(terminalTabs).toHaveCount(2);
      const firstTab = terminalTabs.first();
      const secondTab = terminalTabs.last();
      const firstSequence = await firstTab.getAttribute("data-terminal-sequence");
      const secondSequence = await secondTab.getAttribute("data-terminal-sequence");
      if (!firstSequence || !secondSequence) throw new Error("quick terminal sequence missing");
      expect(secondSequence).not.toBe(firstSequence);
      await firstTab
        .getByRole("button", { name: `Terminal ${firstSequence}`, exact: true })
        .click();
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_ONE", "QUICK_TERMINAL_ONE");
      await secondTab
        .getByRole("button", { name: `Terminal ${secondSequence}`, exact: true })
        .click();
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_TWO", "QUICK_TERMINAL_TWO");

      // Closing one tab stops/removes only that tab and falls back to its sibling.
      await closeQuickTerminalTab(testPage, secondTab);
      await expect(dialog.locator('[data-testid="quick-terminal-tab"]')).toHaveCount(1);
      await runCommandAndWaitForOutput(testPage, "echo $KANDEV_QT_ONE", "QUICK_TERMINAL_ONE");

      // The chat launcher switches content kind without discarding the terminal.
      await testPage.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await quickChatButton.click();
      await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible({ timeout: 10_000 });
      await expect(firstTab).toBeVisible();
      await firstTab
        .getByRole("button", { name: `Terminal ${firstSequence}`, exact: true })
        .click();
      await expect(dialog.getByTestId("quick-terminal-tab-panel")).toBeVisible();

      const dialogBox = await dialog.boundingBox();
      expect(dialogBox).not.toBeNull();
      expect(dialogBox!.width).toBeGreaterThan(820);
      expect(dialogBox!.height).toBeGreaterThan(420);
      await assertLocatorWithinViewportX(dialog, "desktop shared Quick Chat dialog");

      await testPage.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
    } finally {
      await closeSurvivingQuickTerminals(testPage, "sidebar-quick-terminal-shortcut");
    }
  });

  test("keeps tablet launcher order and 44px hit targets", async ({ tabletTestPage }) => {
    const testPage = tabletTestPage;
    await testPage.goto("/");
    try {
      const terminalButton = testPage.getByTestId("tablet-quick-terminal-button");
      const quickChatButton = testPage.getByTestId("tablet-quick-chat-button");
      await expect(terminalButton).toBeVisible();
      await expect(quickChatButton).toBeVisible();
      expect(
        await terminalButton.evaluate((element) =>
          element.nextElementSibling?.getAttribute("data-testid"),
        ),
      ).toBe("tablet-quick-chat-button");

      for (const button of [terminalButton, quickChatButton]) {
        const box = await button.boundingBox();
        expect(box).not.toBeNull();
        expect(box!.width).toBeGreaterThanOrEqual(44);
        expect(box!.height).toBeGreaterThanOrEqual(44);
      }

      await terminalButton.click();
      const dialog = testPage.getByRole("dialog", { name: QUICK_CHAT_TITLE });
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("quick-terminal-terminal")).toBeVisible();
      const dialogBox = await dialog.boundingBox();
      expect(dialogBox).not.toBeNull();
      expect(dialogBox!.width).toBeGreaterThan(500);
      expect(dialogBox!.height).toBeGreaterThan(420);
      await assertLocatorWithinViewportX(dialog, "tablet shared Quick Chat dialog");

      await testPage.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(terminalButton).toBeFocused();
    } finally {
      await closeSurvivingQuickTerminals(testPage, "tablet-quick-terminal-button");
    }
  });
});
