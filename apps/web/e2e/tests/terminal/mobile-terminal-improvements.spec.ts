import { expect, test } from "../../fixtures/test-base";
import { seedIdleSession } from "../../helpers/session";
import { MobileTerminalKeybarPage } from "../../pages/mobile-terminal-keybar-page";
import { switchToTerminalPanel, waitForShellReady } from "./mobile-terminal-helpers";

// @covers AC-CLI-MOBILE-PASSTHROUGH-NAV-001.12
test("the phone key bar focuses the visible terminal after a hidden terminal was active", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const session = await seedIdleSession(
    testPage,
    apiClient,
    seedData,
    "Mobile visible terminal focus",
  );
  await switchToTerminalPanel(testPage);
  await waitForShellReady(testPage);

  const picker = testPage.getByTestId("mobile-terminals-pill").last();
  await picker.tap();
  await testPage.getByTestId("mobile-add-terminal").tap();
  const slots = testPage.locator('[data-testid^="mobile-terminal-slot-"]');
  await expect(slots).toHaveCount(2);

  const firstSlotId = await slots.nth(0).getAttribute("data-testid");
  const secondSlotId = await slots.nth(1).getAttribute("data-testid");
  expect(firstSlotId).toBeTruthy();
  expect(secondSlotId).toBeTruthy();
  const firstSlot = testPage.getByTestId(firstSlotId!);
  const secondSlot = testPage.getByTestId(secondSlotId!);
  const rows = testPage.locator('[data-testid^="mobile-terminal-row-"]');

  await expect(rows).toHaveCount(2);
  await rows.nth(0).getByRole("button").first().tap();
  await expect(firstSlot).toHaveAttribute("data-state", "active");
  await picker.tap();
  await rows.nth(1).getByRole("button").first().tap();
  await expect(secondSlot).toHaveAttribute("data-state", "active");
  await expect(firstSlot).toHaveAttribute("data-state", "inactive");

  const keybar = new MobileTerminalKeybarPage(testPage);
  await expect(keybar.root).toBeVisible();
  const firstInput = firstSlot.locator(".xterm-helper-textarea");
  const secondInput = secondSlot.locator(".xterm-helper-textarea");
  await expect(secondInput).toBeVisible();
  await keybar.tap("enter");
  await expect(secondInput).toBeFocused();
  await expect(firstInput).not.toBeFocused();
  await prCapture.screenshot("mobile-terminal-active-focus", {
    caption: "Phone terminal key bar targets the visible terminal tab",
    locator: testPage.getByTestId("terminal-panel").filter({ visible: true }).last(),
  });
  expect(await session.readTerminalBuffer()).toBeTruthy();
});
