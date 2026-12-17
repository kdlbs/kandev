import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import {
  expectCompactionCount,
  expectSourceRightOfTokenCount,
  seedContextWindowTask,
  setContextWindowFixture,
} from "./context-window-source-helpers";

test("pending context usage is reachable by touch without overflow", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await seedContextWindowTask(testPage, apiClient, seedData, {
    used: 0,
    remaining: 258_400,
    efficiency: 0,
  });

  const contextTrigger = testPage.getByRole("button", {
    name: "Context window: usage not measured",
  });
  await contextTrigger.tap();
  const contextTooltip = testPage
    .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
    .filter({ has: testPage.getByTestId("context-window-usage") });
  // Radix renders a visually-hidden accessibility copy of the content with the
  // same testid; scope to the visible instance like the sibling positive test.
  const contextUsage = contextTooltip.getByTestId("context-window-usage").first();
  await expect(contextUsage).toBeVisible();
  await expect(contextUsage.getByText("N/A%", { exact: true })).toBeVisible();
  await expect(contextUsage.getByText("N/A of 258.4K tokens", { exact: true })).toBeVisible();
  await expect(
    contextUsage.getByText(/Usage data appears after the first completed turn/),
  ).toBeVisible();
  await expect(contextUsage.getByText("0%", { exact: true })).toHaveCount(0);
  await expect(contextUsage.getByText(/0 of/)).toHaveCount(0);
  await expectSourceRightOfTokenCount(contextTooltip);
  await expectCompactionCount(contextTooltip);

  const hasHorizontalOverflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(hasHorizontalOverflow).toBe(false);
});

test("context source help is reachable by touch without overflow", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await seedContextWindowTask(testPage, apiClient, seedData, { compactionCount: 0 });

  const contextTrigger = testPage.getByRole("button", { name: "Context window: 21% used" });
  await contextTrigger.tap();
  const contextTooltip = testPage
    .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
    .filter({ has: testPage.getByTestId("context-window-usage") });
  const contextUsage = contextTooltip.getByTestId("context-window-usage").first();
  await expect(contextUsage).toBeVisible();
  await expectSourceRightOfTokenCount(contextTooltip);
  await expectCompactionCount(contextTooltip, 0);

  const sourceHelpButton = contextUsage.locator('button[aria-label="About context window source"]');
  const sourceHelpId = await sourceHelpButton.getAttribute("aria-describedby");
  if (!sourceHelpId) throw new Error("Expected source help to be described");
  await sourceHelpButton.tap();

  await expect(contextUsage).toBeVisible();
  await expect(testPage.locator(`[id="${sourceHelpId}"]`)).toHaveCSS("opacity", "1");

  const compactionHelpButton = contextUsage.locator(
    'button[aria-label="About inferred compaction count"]',
  );
  const compactionHelpId = await compactionHelpButton.getAttribute("aria-describedby");
  if (!compactionHelpId) throw new Error("Expected compaction help to be described");
  await compactionHelpButton.tap();

  await expect(contextUsage).toBeVisible();
  const compactionHelp = testPage.locator(`[id="${compactionHelpId}"]`);
  await expect(compactionHelp).toHaveCSS("opacity", "1");
  await expect(compactionHelp).toContainText("Kandev infers this count from context usage drops");
  await expect(compactionHelp).toContainText(
    "Missing samples or provider resets can affect accuracy",
  );
  await expect(compactionHelp).not.toContainText("Copilot");
  await compactionHelpButton.tap();
  await expect(compactionHelp).toHaveCSS("opacity", "0");
  const hasHorizontalOverflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(hasHorizontalOverflow).toBe(false);
});

async function expectComposerFits(shell: Locator) {
  const toolbar = shell.getByTestId("mobile-chat-input-toolbar");
  await expect(toolbar.getByRole("button", { name: "Context window: 77% used" })).toBeVisible();
  await expect(
    toolbar.getByTestId("mobile-chat-toolbar-left-actions").getByRole("button"),
  ).toHaveCount(4);
  const bounds = await shell.evaluate((el) => {
    const frame = el.getBoundingClientRect();
    const bar = el.querySelector('[data-testid="mobile-chat-input-toolbar"]')!;
    const row = bar.getBoundingClientRect();
    return {
      overflow: row.bottom - frame.bottom,
      pageOverflow: document.documentElement.scrollWidth - innerWidth,
      typingSpace:
        (row.top - frame.top) / parseFloat(getComputedStyle(document.documentElement).fontSize),
      targetsFit: Array.from(bar.querySelectorAll("button")).every((button) => {
        const box = button.getBoundingClientRect();
        return (
          box.width >= 44 &&
          box.height >= 44 &&
          box.left >= frame.left - 1 &&
          box.right <= frame.right + 1 &&
          box.top >= row.top - 1 &&
          box.bottom <= row.bottom + 1
        );
      }),
      onScreen:
        frame.top >= 0 &&
        frame.bottom <= innerHeight + 1 &&
        frame.left >= 0 &&
        frame.right <= innerWidth + 1,
    };
  });
  expect(bounds.overflow, "toolbar extends below the composer").toBeLessThanOrEqual(1);
  expect(bounds.pageOverflow).toBeLessThanOrEqual(1);
  expect(bounds.typingSpace).toBeGreaterThanOrEqual(3);
  expect(bounds.targetsFit).toBe(true);
  expect(bounds.onScreen).toBe(true);
}

// @covers AC-UI-PHONE-COMPOSER-001.4
test("context ring keeps touch layout while its arc crosses a color threshold", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const { sessionId } = await seedContextWindowTask(testPage, apiClient, seedData);
  const usageCircle = testPage.locator('button[aria-label^="Context window:"] circle').nth(1);
  const initialOffset = await usageCircle.getAttribute("stroke-dashoffset");

  await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
  await expect(usageCircle).toHaveClass(/text-blue-300/);

  const shell = testPage.getByTestId("chat-input-editor-shell");
  await expect(shell.getByTestId("model-config-trigger")).toContainText("Mock Fast");
  await expect(testPage.getByTestId("conversation-refresh-status")).toBeHidden();
  await setContextWindowFixture(testPage, sessionId, {
    size: 258_400,
    used: 200_000,
    remaining: 58_400,
    efficiency: 77,
    compactionCount: 2,
    source: "acp",
  });

  await expect(testPage.getByRole("button", { name: "Context window: 77% used" })).toBeVisible();
  await expect.poll(() => usageCircle.getAttribute("stroke-dashoffset")).not.toBe(initialOffset);
  await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
  await expect(usageCircle).toHaveClass(/text-yellow-300/);
  await expectComposerFits(shell);
  await prCapture.screenshot("usage");

  await testPage.setViewportSize({ width: 320, height: 760 });
  const root = testPage.locator("html");
  const originalSize = await root.evaluate((el) => el.style.fontSize);
  await root.evaluate((el) => {
    el.style.fontSize = "20px";
  });
  await expectComposerFits(shell);
  await prCapture.screenshot("large-text");
  await root.evaluate((el, size) => {
    el.style.fontSize = size;
  }, originalSize);

  await testPage.setViewportSize({ width: 390, height: 530 });
  const editor = shell.locator('.tiptap.ProseMirror[contenteditable="true"]');
  const compactHeight = (await shell.boundingBox())!.height;
  await editor.fill("A long draft that needs to scroll. ".repeat(80));
  await expect.poll(async () => (await shell.boundingBox())!.height).toBeCloseTo(530 * 0.6, 0);
  expect(await editor.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
  await expectComposerFits(shell);
  await prCapture.screenshot("long-draft");

  const draft = "Check the mobile layout.";
  await editor.fill(draft);
  await expect.poll(async () => (await shell.boundingBox())!.height).toBeCloseTo(compactHeight, 0);
  await expectComposerFits(shell);
  const send = shell.getByTestId("submit-message-button");
  await expect(send).toBeEnabled();
  expect(
    await send.evaluate((button) => {
      const box = button.getBoundingClientRect();
      return button.contains(
        document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2),
      );
    }),
  ).toBe(true);
  await prCapture.screenshot("shortened");
  await send.tap();
  await expect(
    testPage.getByTestId("user-message-bubble").getByText(draft, { exact: true }),
  ).toHaveCount(1);
  await expect
    .poll(async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter((m) => m.author_type === "user" && m.content === draft).length;
    })
    .toBe(1);
});
