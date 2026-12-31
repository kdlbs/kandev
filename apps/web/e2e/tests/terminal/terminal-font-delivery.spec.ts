import { expect, test } from "../../fixtures/test-base";
import { seedIdleSession } from "../../helpers/session";
import {
  JETBRAINS_STACK,
  PRINT_ICONS,
  readShellColumns,
  watchTerminalFonts,
} from "./terminal-font-helpers";

// @covers AC-UI-TERMINAL-FONT-DELIVERY-001.1 AC-UI-TERMINAL-FONT-DELIVERY-001.2
// @covers AC-UI-TERMINAL-FONT-DELIVERY-001.3 AC-UI-TERMINAL-FONT-DELIVERY-001.4
test("a chosen font that is not installed is delivered and measured", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const fonts = await watchTerminalFonts(testPage);
  const session = await seedIdleSession(testPage, apiClient, seedData, "Terminal font");
  await session.expectTerminalShellReady();
  expect(fonts.requested, "the default font needs no download").toEqual([]);

  try {
    await apiClient.saveUserSettings({ terminal_font_family: JETBRAINS_STACK });
    await testPage.reload();
    await session.waitForLoad();
    await session.expectTerminalShellReady();
    await expect(session.terminal.locator('[data-terminal-font-delivery="true"]')).toHaveCount(1);
    const type = (command: string) => session.typeInTerminal(command);
    const read = () => session.readTerminalBuffer();

    const columnsBefore = await readShellColumns("BEFORE", type, read);
    const resizeFrameStart = fonts.resizeFrameCount();
    await fonts.deliver();
    await fonts.waitForResizeAfter(resizeFrameStart, columnsBefore);
    const columnsAfter = await readShellColumns("AFTER", type, read);
    expect(columnsAfter, "the terminal uses the width of the new letters").toBeGreaterThan(
      columnsBefore,
    );
    expect(fonts.requested).toEqual(["jetbrains-mono"]);

    await session.typeInTerminal(PRINT_ICONS);
    await expect.poll(() => fonts.requested).toEqual(["jetbrains-mono", "nerd-symbols"]);
    await prCapture.screenshot("terminal-font-desktop", {
      caption: "Desktop terminal with JetBrains Mono and icons, neither installed",
      locator: session.terminal,
    });
  } finally {
    await apiClient.saveUserSettings({ terminal_font_family: "" });
  }
});
