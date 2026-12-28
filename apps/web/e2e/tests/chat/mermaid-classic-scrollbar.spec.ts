import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import {
  expectFullDiagramHeight,
  MINIMUM_SCALE_MERMAID_MESSAGE,
  seedTaskWithWideMermaidMessage,
} from "./mermaid-fit-helpers";

// Headless Chromium hides scrollbars by default, which would hide the layout space
// a classic horizontal scrollbar takes. This file keeps them so the frame must reserve it.
test.use({ launchOptions: { ignoreDefaultArgs: ["--hide-scrollbars"] } });

test.describe("Mermaid frame with classic scrollbars", () => {
  // @covers AC-UI-MERMAID-RENDERING-004.4
  test("keeps a minimum-scale diagram at full height above its horizontal scrollbar", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const { session } = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Classic Scrollbar",
      MINIMUM_SCALE_MERMAID_MESSAGE,
    );
    const region = session.activeChat().locator(".mermaid-scroll-region");
    await expect(region).toHaveCount(1);
    await expectFullDiagramHeight(region);
    expect(await region.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
  });
});
