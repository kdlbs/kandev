import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  expectCompactionCount,
  expectComposerFits,
  expectSourceRightOfTokenCount,
} from "./context-window-source-helpers";
import {
  contextWindowTooltip,
  contextWindowTrigger,
  expectOrderedContextTrace,
  expectPersistedContextWindow,
  openContextWindowDetails,
  seedOrderedContextWindowTurn,
} from "./ordered-context-window-fixture";

async function expectCenterReachable(control: Locator) {
  await expect
    .poll(() =>
      control.evaluate((button) => {
        const box = button.getBoundingClientRect();
        return button.contains(
          document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2),
        );
      }),
    )
    .toBe(true);
}

test("pending context usage is reachable by touch without overflow", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const sample = { size: 258_400, used: 0 };
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Mobile pending context",
    samples: [sample],
    finalText: "Mobile pending final reply.",
  });
  try {
    await fixture.releaseSample(0);
    const contextTrigger = contextWindowTrigger(testPage, "Context window: usage not measured");
    await expect(contextTrigger).toBeVisible();
    await contextTrigger.tap();
    const contextTooltip = contextWindowTooltip(testPage);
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
    await expectCompactionCount(contextTooltip, 0);
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, sample);
    await expectOrderedContextTrace(fixture, [sample]);

    const hasHorizontalOverflow = await testPage.evaluate(() => {
      const root = document.scrollingElement ?? document.documentElement;
      return root.scrollWidth > root.clientWidth + 1;
    });
    expect(hasHorizontalOverflow).toBe(false);
  } finally {
    await fixture.dispose();
  }
});

test("context source help is reachable by touch without overflow", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const sample = { size: 258_400, used: 54_100 };
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Mobile context source help",
    samples: [sample],
    finalText: "Mobile source help final reply.",
  });
  try {
    await fixture.releaseSample(0);
    const contextTooltip = await openContextWindowDetails(
      testPage,
      "tap",
      "Context window: 21% used",
    );
    const contextUsage = contextTooltip.getByTestId("context-window-usage").first();
    await expect(contextUsage).toBeVisible();
    await expectSourceRightOfTokenCount(contextTooltip);
    await expectCompactionCount(contextTooltip, 0);
    await expectOrderedContextTrace(fixture, [sample]);

    const sourceHelpButton = contextUsage.locator(
      'button[aria-label="About context window source"]',
    );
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
  } finally {
    await fixture.dispose();
  }
});

// @covers AC-UI-PHONE-COMPOSER-001.4
test("context ring keeps touch layout while its arc crosses a color threshold", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const first = { size: 258_400, used: 54_100 };
  const second = { size: 258_400, used: 200_000 };
  const finalText = "Mobile threshold final reply.";
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Mobile context threshold",
    samples: [first, second],
    finalText,
  });
  try {
    await fixture.releaseSample(0);
    await expect(contextWindowTrigger(testPage, "Context window: 21% used")).toBeVisible();
    const usageCircle = testPage.locator('button[aria-label^="Context window:"] circle').nth(1);
    const initialOffset = await usageCircle.getAttribute("stroke-dashoffset");

    await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
    await expect(usageCircle).toHaveClass(/text-blue-300/);

    const shell = testPage.getByTestId("chat-input-editor-shell");
    await expect(shell.getByTestId("model-config-trigger")).toContainText("Mock Fast");
    await expect(testPage.getByTestId("conversation-refresh-status")).toBeHidden();

    await fixture.releaseSample(1);
    await expect(contextWindowTrigger(testPage, "Context window: 77% used")).toBeVisible();
    await expect.poll(() => usageCircle.getAttribute("stroke-dashoffset")).not.toBe(initialOffset);
    await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
    await expect(usageCircle).toHaveClass(/text-yellow-300/);
    await expectComposerFits(shell, "Context window: 77% used", 4);
    await expectOrderedContextTrace(fixture, [first, second]);
    await prCapture.screenshot("usage");

    await testPage.setViewportSize({ width: 320, height: 760 });
    const editor = shell.locator('.tiptap.ProseMirror[contenteditable="true"]');
    await editor.fill("Check the tests");
    await expectComposerFits(shell, "Context window: 77% used", 5, true);
    await expect(shell.getByTestId("model-provider-icon")).toBeVisible();
    await prCapture.screenshot("queue");
    await shell.getByTestId("phone-composer-more").tap();
    const tools = testPage.getByRole("dialog", { name: "More actions" });
    await tools.getByRole("button", { name: "Context window: 77% used" }).tap();
    await expect(tools.getByTestId("context-window-usage")).toContainText(
      "200.0K of 258.4K tokens",
    );
    await prCapture.screenshot("context-in-more");
    await tools.getByRole("button", { name: "Close", exact: true }).tap();
    await expect(tools).toBeHidden();
    await expect(editor).toHaveText("Check the tests");
    const queue = await apiClient.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
    await apiClient.setQueueAutoRun(queue, false);
    const queueButton = shell.getByTestId("submit-message-button");
    await expectCenterReachable(queueButton);
    await queueButton.tap({ position: { x: 3, y: 22 } });
    await expect.poll(async () => (await apiClient.getQueueStatus(queue)).count).toBe(1);
    await expect(shell.getByTestId("cancel-agent-button")).toBeEnabled();
    await expect(editor).toHaveText("");
    await apiClient.clearQueue(queue);
    const root = testPage.locator("html");
    const originalSize = await root.evaluate((el) => el.style.fontSize);
    await root.evaluate((el) => {
      el.style.fontSize = "20px";
    });
    // Enlarged controls reflow and leave room for a separate context button.
    await expectComposerFits(shell);
    await prCapture.screenshot("large-text");
    await root.evaluate((el, size) => {
      el.style.fontSize = size;
    }, originalSize);

    await testPage.setViewportSize({ width: 390, height: 530 });
    const compactHeight = (await shell.boundingBox())!.height;
    await editor.fill("A long draft that needs to scroll. ".repeat(80));
    await expect.poll(async () => (await shell.boundingBox())!.height).toBeCloseTo(530 * 0.6, 0);
    expect(await editor.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
    await expectComposerFits(shell, "Context window: 77% used", 5);
    await prCapture.screenshot("long-draft");

    await fixture.releaseFinal();
    await expect(testPage.getByText(finalText, { exact: true })).toBeVisible({
      timeout: 20_000,
    });
    await expect(fixture.session.agentStatus()).toBeHidden({ timeout: 20_000 });

    const draft = "Check the mobile layout.";
    await editor.press("ControlOrMeta+a");
    await testPage.keyboard.insertText(draft);
    await expect(editor).toHaveText(draft);
    await expect
      .poll(async () => (await shell.boundingBox())!.height)
      .toBeCloseTo(compactHeight, 0);
    await expectComposerFits(shell);
    const send = shell.getByTestId("submit-message-button");
    await expect(send).toBeEnabled();
    await expectCenterReachable(send);
    await prCapture.screenshot("shortened");
    await send.tap();
    await expect(
      testPage.getByTestId("user-message-bubble").getByText(draft, { exact: true }),
    ).toHaveCount(1);
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.filter((m) => m.author_type === "user" && m.content === draft).length;
      })
      .toBe(1);
  } finally {
    await fixture.dispose();
  }
});

test("ordered context sources stay current during the phone turn and after reload", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const samples = [
    { size: 1_000_000, used: 120_000 },
    { size: 1_000_000, used: 150_000 },
    { size: 1_000_000, used: 180_000 },
  ];
  const finalText = "Phone ordered final reply held until recovery.";
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Mobile ordered context ring",
    samples,
    finalText,
  });
  try {
    await expect(testPage.locator('button[aria-label^="Context window:"]')).toHaveCount(0);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await prCapture.screenshot("phone-empty", {
      caption: "Running phone turn before the first context sample",
    });

    await fixture.releaseSample(0);
    await expect(contextWindowTrigger(testPage, "Context window: 12% used")).toBeVisible();
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, samples[0]);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await prCapture.screenshot("phone-running", {
      caption: "First context sample visible in the phone composer during the turn",
    });

    const tooltip = await openContextWindowDetails(testPage, "tap", "Context window: 12% used");
    const usage = tooltip.getByTestId("context-window-usage").first();
    await expect(usage.getByText("12%", { exact: true })).toBeVisible();
    await expect(usage.getByText("120.0K of 1.0M tokens", { exact: true })).toBeVisible();
    await expect(usage.getByText("ACP", { exact: true })).toBeVisible();
    await expectCompactionCount(tooltip, 0);
    await expectSourceRightOfTokenCount(tooltip);
    await prCapture.screenshot("phone-details", {
      caption: "Phone context details anchored inside the viewport",
    });

    await dwell(
      testPage,
      750,
      "negative-assertion",
      "ring must hold its last accepted reading until the next eligible update",
    );
    await expect(contextWindowTrigger(testPage, "Context window: 12% used")).toBeVisible();

    await fixture.releaseSample(1);
    await expect(contextWindowTrigger(testPage, "Context window: 15% used")).toBeVisible();
    await expectOrderedContextTrace(fixture, samples.slice(0, 2));
    await fixture.releaseSample(2);
    await expect(contextWindowTrigger(testPage, "Context window: 18% used")).toBeVisible();
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, samples[2]);
    await expectOrderedContextTrace(fixture, samples);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);

    await testPage.reload();
    await fixture.session.waitForLoad();
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await expect(contextWindowTrigger(testPage, "Context window: 18% used")).toBeVisible();
    const recovered = await openContextWindowDetails(testPage, "tap", "Context window: 18% used");
    const recoveredUsage = recovered.getByTestId("context-window-usage").first();
    await expect(recoveredUsage.getByText("18%", { exact: true })).toBeVisible();
    await expect(recoveredUsage.getByText("180.0K of 1.0M tokens", { exact: true })).toBeVisible();
    await expectCompactionCount(recovered, 0);
    await prCapture.screenshot("phone-recovered", {
      caption: "Phone context ring and details recovered after reload",
    });

    await fixture.releaseFinal();
    await expect(testPage.getByText(finalText, { exact: true })).toBeVisible({
      timeout: 20_000,
    });
    const shell = testPage.getByTestId("chat-input-editor-shell");
    await expectComposerFits(shell, "Context window: 18% used");
  } finally {
    await fixture.dispose();
  }
});
