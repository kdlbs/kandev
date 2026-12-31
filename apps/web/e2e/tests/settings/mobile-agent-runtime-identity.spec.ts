import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeDetails } from "../../helpers/agents-settings-menus";
import {
  installIdentityFixture,
  expectCompactCard,
  expectRuntimeDetails,
} from "./agent-runtime-identity-helpers";

// @covers AC-AGENTS-RUNTIME-IDENTITY-001.1, AC-AGENTS-RUNTIME-IDENTITY-001.2, AC-AGENTS-RUNTIME-IDENTITY-001.3, AC-AGENTS-RUNTIME-IDENTITY-001.5, AC-AGENTS-RUNTIME-IDENTITY-001.6, AC-AGENTS-RUNTIME-IDENTITY-001.7
for (const native of [false, true]) {
  test(`shows ${native ? "native" : "managed"} runtime with touch-accessible diagnostics`, async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installIdentityFixture(testPage, native);
    await testPage.goto("/settings/agents");
    const trigger = await expectCompactCard(testPage);
    const bounds = await trigger.boundingBox();
    expect(bounds?.width).toBeGreaterThanOrEqual(44);
    expect(bounds?.height).toBeGreaterThanOrEqual(44);
    await prCapture.screenshot(`mobile-runtime-${native ? "native" : "managed"}`, {
      caption: "Compact phone card with its runtime details closed",
    });
    await openAgentRuntimeDetails(testPage, "copilot-acp", { touch: true });
    const surface = await expectRuntimeDetails(testPage, native);
    await expect(surface).toHaveAttribute("data-slot", "drawer-content");
    await prCapture.screenshot(`mobile-diagnostics-${native ? "native" : "managed"}`, {
      caption: "Phone runtime details drawer with a long local CLI path",
    });
    await surface.getByRole("button", { name: "Close", exact: true }).tap();
    await expect(surface).toBeHidden();
    await expect(trigger).toBeFocused();
    expect(runtime.postCount()).toBe(0);
    expect(runtime.previewCount()).toBe(0);
  });
}
