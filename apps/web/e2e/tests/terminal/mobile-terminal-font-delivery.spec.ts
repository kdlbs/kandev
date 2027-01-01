import { expect, test } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  focusTerminalForTyping,
  readTerminalBuffer,
  switchToTerminalPanel,
  waitForShellReady,
} from "./mobile-terminal-helpers";
import {
  JETBRAINS_STACK,
  PRINT_ICONS,
  readShellColumns,
  watchTerminalFonts,
} from "./terminal-font-helpers";

// @covers AC-UI-TERMINAL-FONT-DELIVERY-001.1 AC-UI-TERMINAL-FONT-DELIVERY-001.2
// @covers AC-UI-TERMINAL-FONT-DELIVERY-001.4 AC-UI-TERMINAL-FONT-DELIVERY-001.6
test("a phone gets the chosen terminal font", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const fonts = await watchTerminalFonts(testPage);
  try {
    await apiClient.saveUserSettings({
      terminal_font_family:
        '"JetBrainsMono Nerd Font", "JetBrains Mono", Menlo, Consolas, monospace',
    });
    await testPage.goto("/settings/preferences/terminal-editors");
    const card = testPage.getByTestId("terminal-font-card");
    await expect(card.getByTestId("terminal-font-select")).toHaveText("JetBrains Mono Nerd Font");
    await expect(card).toContainText("Fira Code and JetBrains Mono work on every device");
    await card.scrollIntoViewIfNeeded();
    await prCapture.screenshot("terminal-font-setting-phone", {
      caption: "The font setting says which fonts work on every device",
    });

    await apiClient.saveUserSettings({ terminal_font_family: JETBRAINS_STACK });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Terminal font",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await openTaskSession(testPage, task.id);
    await switchToTerminalPanel(testPage);
    await waitForShellReady(testPage);
    await expect(testPage.locator('[data-terminal-font-delivery="true"]')).toHaveCount(1);
    const type = async (command: string) => {
      await focusTerminalForTyping(testPage);
      await testPage.keyboard.type(command, { delay: 5 });
      await testPage.keyboard.press("Enter");
    };
    const read = () => readTerminalBuffer(testPage);

    const columnsBefore = await readShellColumns("BEFORE", type, read);
    const resizeFrameStart = fonts.resizeFrameCount();
    await fonts.deliver();
    await fonts.waitForResizeAfter(resizeFrameStart, columnsBefore);
    const columnsAfter = await readShellColumns("AFTER", type, read);
    expect(columnsAfter, "the terminal uses the width of the new letters").toBeGreaterThan(
      columnsBefore,
    );

    await type(PRINT_ICONS);
    await expect.poll(() => fonts.requested).toEqual(["jetbrains-mono", "nerd-symbols"]);
    const folder = testPage.locator(".xterm-rows span").filter({ hasText: /^\ue5ff$/ });
    await expect(folder, "the next cell must not cut off the icon").toHaveCSS(
      "position",
      "relative",
    );
    await prCapture.screenshot("terminal-font-phone", {
      caption: "Phone terminal with JetBrains Mono and icons",
    });
  } finally {
    await apiClient.saveUserSettings({ terminal_font_family: "" });
  }
});
