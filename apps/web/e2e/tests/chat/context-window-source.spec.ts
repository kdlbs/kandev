import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  expectCompactionCount,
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

test("context window announces unmeasured usage before the first sample", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const sample = { size: 258_400, used: 0 };
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Context window pending",
    samples: [sample],
    finalText: "Pending context final reply.",
  });
  try {
    await expect(testPage.locator('button[aria-label^="Context window:"]')).toHaveCount(0);
    await fixture.releaseSample(0);
    await expect(
      contextWindowTrigger(testPage, "Context window: usage not measured"),
    ).toBeVisible();
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, sample);
    await expectOrderedContextTrace(fixture, [sample]);

    const contextTrigger = contextWindowTrigger(testPage, "Context window: usage not measured");
    await contextTrigger.hover();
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
    await prCapture.screenshot("context-window-unmeasured", {
      caption: "Context window pending state with em-dash usage values",
    });
  } finally {
    await fixture.dispose();
  }
});

test("context source help stays open when hovered", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const sample = { size: 258_400, used: 54_100 };
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Context source help",
    samples: [sample],
    finalText: "Source help final reply.",
  });
  try {
    await fixture.releaseSample(0);
    const contextTooltip = await openContextWindowDetails(
      testPage,
      "hover",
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
    await sourceHelpButton.hover();

    await expect(contextUsage).toBeVisible();
    await expect(testPage.locator(`[id="${sourceHelpId}"]`)).toHaveCSS("opacity", "1");

    const compactionHelpButton = contextUsage.locator(
      'button[aria-label="About inferred compaction count"]',
    );
    const compactionHelpId = await compactionHelpButton.getAttribute("aria-describedby");
    if (!compactionHelpId) throw new Error("Expected compaction help to be described");
    await compactionHelpButton.hover();

    await expect(contextUsage).toBeVisible();
    const compactionHelp = testPage.locator(`[id="${compactionHelpId}"]`);
    await expect(compactionHelp).toHaveCSS("opacity", "1");
    await expect(compactionHelp).toContainText("Kandev infers this count from context usage drops");
    await expect(compactionHelp).toContainText(
      "Missing samples or provider resets can affect accuracy",
    );
    await expect(compactionHelp).not.toContainText("Copilot");
    await prCapture.screenshot("context-source-help", {
      caption: "Context source and inferred compaction count shown with their help visible",
    });
  } finally {
    await fixture.dispose();
  }
});

test("context ring transitions only its arc when usage crosses a color threshold", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const first = { size: 258_400, used: 54_100 };
  const second = { size: 258_400, used: 200_000 };
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Context ring threshold",
    samples: [first, second],
    finalText: "Ring threshold final reply.",
  });
  try {
    await fixture.releaseSample(0);
    await expect(contextWindowTrigger(testPage, "Context window: 21% used")).toBeVisible();
    const usageCircle = testPage.locator('button[aria-label^="Context window:"] circle').nth(1);
    const initialOffset = await usageCircle.getAttribute("stroke-dashoffset");

    await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
    await expect(usageCircle).toHaveClass(/text-blue-300/);

    await fixture.releaseSample(1);
    await expect(contextWindowTrigger(testPage, "Context window: 77% used")).toBeVisible();
    await expect.poll(() => usageCircle.getAttribute("stroke-dashoffset")).not.toBe(initialOffset);
    await expect(usageCircle).toHaveCSS("transition-property", "stroke-dashoffset");
    await expect(usageCircle).toHaveClass(/text-yellow-300/);
    await expectOrderedContextTrace(fixture, [first, second]);
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, second);
  } finally {
    await fixture.dispose();
  }
});

test("ordered context sources appear during the turn and survive reload", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const samples = [
    { size: 1_000_000, used: 120_000 },
    { size: 1_000_000, used: 150_000 },
    { size: 1_000_000, used: 180_000 },
  ];
  const finalText = "Ordered final reply held until after recovery.";
  const fixture = await seedOrderedContextWindowTurn(testPage, apiClient, seedData, backend, {
    title: "Ordered context running ring",
    samples,
    finalText,
  });
  try {
    await expect(testPage.locator('button[aria-label^="Context window:"]')).toHaveCount(0);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await prCapture.screenshot("desktop-empty", {
      caption: "Running desktop turn before the first context sample",
    });

    await fixture.releaseSample(0);
    await expect(contextWindowTrigger(testPage, "Context window: 12% used")).toBeVisible();
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, samples[0]);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await prCapture.screenshot("desktop-running", {
      caption: "First context sample visible while the turn is still running",
    });

    const tooltip = await openContextWindowDetails(testPage, "hover", "Context window: 12% used");
    const usage = tooltip.getByTestId("context-window-usage").first();
    await expect(usage.getByText("12%", { exact: true })).toBeVisible();
    await expect(usage.getByText("120.0K of 1.0M tokens", { exact: true })).toBeVisible();
    await expect(usage.getByText("ACP", { exact: true })).toBeVisible();
    await expectCompactionCount(tooltip, 0);
    await prCapture.screenshot("desktop-details", {
      caption: "Desktop context details anchored to the composer ring",
    });

    // Bursty steps coalesce server-side; the ring holds the last accepted
    // reading until the next eligible update arrives.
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
    const refreshAt = fixture.readContextTrace()[1]?.at;
    const firstAt = fixture.readContextTrace()[0]?.at;
    expect(firstAt && refreshAt && Date.parse(refreshAt) > Date.parse(firstAt)).toBe(true);

    await fixture.releaseSample(2);
    await expect(contextWindowTrigger(testPage, "Context window: 18% used")).toBeVisible();
    await expectPersistedContextWindow(apiClient, fixture.taskId, fixture.sessionId, samples[2]);
    await expectOrderedContextTrace(fixture, samples);
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);

    await testPage.reload();
    await fixture.session.waitForLoad();
    await expect(testPage.getByText(finalText, { exact: true })).toHaveCount(0);
    await expect(contextWindowTrigger(testPage, "Context window: 18% used")).toBeVisible();
    const recovered = await openContextWindowDetails(testPage, "hover", "Context window: 18% used");
    const recoveredUsage = recovered.getByTestId("context-window-usage").first();
    await expect(recoveredUsage.getByText("18%", { exact: true })).toBeVisible();
    await expect(recoveredUsage.getByText("180.0K of 1.0M tokens", { exact: true })).toBeVisible();
    await expectCompactionCount(recovered, 0);
    await prCapture.screenshot("desktop-recovered", {
      caption: "Desktop context ring and details recovered after reload",
    });

    await testPage.mouse.move(0, 0);
    await fixture.releaseFinal();
    await expect(testPage.getByText(finalText, { exact: true })).toBeVisible({
      timeout: 20_000,
    });
  } finally {
    await fixture.dispose();
  }
});
