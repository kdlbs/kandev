import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeDetails } from "../../helpers/agents-settings-menus";
import {
  installIdentityFixture,
  expectCompactCard,
  expectRuntimeDetails,
} from "./agent-runtime-identity-helpers";

// @covers AC-AGENTS-RUNTIME-IDENTITY-001.1, AC-AGENTS-RUNTIME-IDENTITY-001.2, AC-AGENTS-RUNTIME-IDENTITY-001.3, AC-AGENTS-RUNTIME-IDENTITY-001.5, AC-AGENTS-RUNTIME-IDENTITY-001.6, AC-AGENTS-RUNTIME-IDENTITY-001.7
for (const native of [false, true]) {
  test(`opens ${native ? "native" : "managed"} runtime details by keyboard`, async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installIdentityFixture(testPage, native);
    await testPage.goto("/settings/agents");
    const trigger = await expectCompactCard(testPage);
    const bounds = await trigger.boundingBox();
    expect(bounds?.width).toBeCloseTo(28, 0);
    expect(bounds?.height).toBeCloseTo(28, 0);
    await prCapture.screenshot(`desktop-runtime-${native ? "native" : "managed"}`, {
      caption: "Compact agent card with its runtime details closed",
    });
    await openAgentRuntimeDetails(testPage, "copilot-acp", { keyboard: true });
    const surface = await expectRuntimeDetails(testPage, native);
    await expect(surface).toHaveAttribute("data-slot", "popover-content");
    await prCapture.screenshot(`desktop-diagnostics-${native ? "native" : "managed"}`, {
      caption: "Desktop runtime and local CLI details in the info popover",
    });
    await testPage.keyboard.press("Escape");
    await expect(surface).toBeHidden();
    await expect(trigger).toBeFocused();
    expect(runtime.postCount()).toBe(0);
    expect(runtime.previewCount()).toBe(0);
  });
}

// @covers AC-AGENTS-RUNTIME-IDENTITY-001.5
test("uses a touch-sized runtime drawer at a narrow fine-pointer width", async ({ testPage }) => {
  await testPage.setViewportSize({ width: 650, height: 720 });
  expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
  await installIdentityFixture(testPage);
  await testPage.goto("/settings/agents");
  const trigger = await expectCompactCard(testPage);
  const bounds = await trigger.boundingBox();
  expect(bounds?.width).toBeGreaterThanOrEqual(44);
  expect(bounds?.height).toBeGreaterThanOrEqual(44);
  await openAgentRuntimeDetails(testPage, "copilot-acp");
  const surface = await expectRuntimeDetails(testPage, false);
  await expect(surface).toHaveAttribute("data-slot", "drawer-content");
  await surface.getByRole("button", { name: "Close", exact: true }).click();
  await expect(surface).toBeHidden();
  await expect(trigger).toBeFocused();
});
