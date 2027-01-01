import { existsSync } from "node:fs";
import { webkit } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { expectComposerFits, seedContextWindowTask } from "./context-window-source-helpers";

// The CI Playwright image includes WebKit. Local host installs can be Chromium-only.
test.skip(!process.env.CI && !existsSync(webkit.executablePath()), "Run playwright install webkit");
test.use({ browserName: "webkit" });

// @covers AC-UI-PHONE-COMPOSER-001.4
test("WebKit keeps the full phone toolbar visible with context usage in the same row", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  await seedContextWindowTask(testPage, apiClient, seedData, {
    used: 200_000,
    remaining: 58_400,
    efficiency: 77,
  });
  const shell = testPage.getByTestId("chat-input-editor-shell");
  await expect(shell.getByTestId("model-config-trigger")).toContainText("Mock Fast");
  // Measure before a tap can scroll the clipped controls into view.
  await expectComposerFits(shell);
  await prCapture.screenshot("usage");
});
