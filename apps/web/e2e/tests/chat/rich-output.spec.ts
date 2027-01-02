import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import type { Locator } from "@playwright/test";
import { watchWs } from "../../helpers/causal-waits";
import {
  seedSizedImage,
  expectTouchTarget,
  expectImageDialogContained,
} from "./rich-output-image-helpers";
import {
  checkRichDiffPreview,
  RICH_OUTPUT_FILE,
  RICH_OUTPUT_FILE_CONTENT,
  RICH_OUTPUT_FILE_UPDATED_CONTENT,
  RICH_OUTPUT_IMAGE,
  reopenRichOutputPreviewWithCurrentContents,
  seedRichOutputImage,
  seedRichOutputTask,
} from "./rich-output-helpers";

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-001.11
test("reopens the rich-output preview with current workspace contents", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const watcher = watchWs(testPage);
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Rich output preview refresh",
  });
  const report = session.activeChat().getByTestId("rich-output");
  const card = report.getByTestId("rich-output-file").filter({ hasText: RICH_OUTPUT_FILE });
  await expect(card).toHaveCount(1);
  await reopenRichOutputPreviewWithCurrentContents({
    card,
    repositoryPath: seedData.repositoryPath,
    watcher,
    touch: false,
    onMissingFile: async () => {
      if (!prCapture.capturing) return;
      await card.scrollIntoViewIfNeeded();
      await expect(card).toBeInViewport();
      await prCapture.screenshot("desktop-missing-file", {
        caption: "Desktop rich-output card when the referenced file is missing",
      });
    },
  });
  await expect(card).toContainText(RICH_OUTPUT_FILE_UPDATED_CONTENT.trim());
  if (prCapture.capturing) {
    await card.scrollIntoViewIfNeeded();
    await expect(card).toBeInViewport();
    await prCapture.screenshot("desktop-preview-refresh", {
      caption: "Desktop rich-output text preview after reopening",
    });
  }
});

// @covers AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.1, AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.2,
// AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.3, AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.4
test("image file previews expand automatically while text remains lazy", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Automatic image preview",
    payload: seedRichOutputImage(seedData.repositoryPath),
  });
  const report = session.activeChat().getByTestId("rich-output");
  const imageCard = report.getByTestId("rich-output-file").filter({ hasText: RICH_OUTPUT_IMAGE });
  const textCard = report.getByTestId("rich-output-file").filter({ hasText: RICH_OUTPUT_FILE });
  const toggle = imageCard.getByTestId("rich-output-file-preview-toggle");
  const image = imageCard.locator("img");
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(640);
  await expect(textCard.getByTestId("rich-output-file-preview-toggle")).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  await expect(textCard).not.toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
  // @covers AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.1, AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.2
  const trigger = imageCard.getByRole("button", { name: `Open ${RICH_OUTPUT_IMAGE}`, exact: true });
  const dialog = testPage.getByRole("dialog", { name: "Image preview" });
  await trigger.click();
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("img")).toHaveAttribute("src", (await image.getAttribute("src"))!);
  expect((await dialog.getByRole("img").boundingBox())!.width).toBeGreaterThan(
    (await image.boundingBox())!.width,
  );
  await testPage.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await testPage.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Close", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await testPage.keyboard.press("Space");
  await expect(dialog).toBeVisible();
  await testPage.locator('[data-slot="dialog-overlay"]').click({ position: { x: 2, y: 2 } });
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(testPage.locator(`.dv-default-tab:has-text('${RICH_OUTPUT_IMAGE}')`)).toHaveCount(0);
  await toggle.click();
  await expect(image).toHaveCount(0);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await testPage.setViewportSize({ width: 1280, height: 900 });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await toggle.press("Space");
  await expect(image).toBeVisible();
  await imageCard.getByTestId("rich-output-file-open").click();
  await expect(testPage.locator(`.dv-default-tab:has-text('${RICH_OUTPUT_IMAGE}')`)).toBeVisible();
});

// @covers AC-AGENTS-SHARED-IMAGE-INSPECTION-001.7, AC-AGENTS-SHARED-IMAGE-INSPECTION-001.8
test("side-by-side image cards keep their actions clear and share one gallery", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const names = ["gallery-first.png", "gallery-second.png", "gallery-third.png"];
  seedRichOutputImage(seedData.repositoryPath);
  for (const name of names) {
    fs.copyFileSync(
      path.join(seedData.repositoryPath, RICH_OUTPUT_IMAGE),
      path.join(seedData.repositoryPath, name),
    );
  }
  await testPage.setViewportSize({ width: 1280, height: 900 });
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Side-by-side image previews",
    payload: {
      version: 2,
      catalog_version: 1,
      title: "Screenshots",
      spec: {
        root: "row",
        elements: {
          row: { type: "Stack", props: { direction: "horizontal" }, children: ["a", "b", "c"] },
          a: { type: "FilePreview", props: { path: names[0], title: names[0] }, children: [] },
          b: { type: "FilePreview", props: { path: names[1], title: names[1] }, children: [] },
          c: { type: "FilePreview", props: { path: names[2], title: names[2] }, children: [] },
        },
      },
    },
  });
  const cards = session.activeChat().getByTestId("rich-output-file");
  await expect(cards.locator("img")).toHaveCount(3);

  for (const card of await cards.all()) {
    const title = (await card.locator("p").first().boundingBox())!;
    const toggle = (await card.getByTestId("rich-output-file-preview-toggle").boundingBox())!;
    const bounds = (await card.boundingBox())!;
    expect(title.width).toBeGreaterThan(80);
    const overlaps =
      title.x < toggle.x + toggle.width &&
      toggle.x < title.x + title.width &&
      title.y < toggle.y + toggle.height &&
      toggle.y < title.y + title.height;
    expect(overlaps).toBe(false);
    const open = (await card.getByTestId("rich-output-file-open").boundingBox())!;
    expect(open.y).toBe(toggle.y);
    expect(toggle.x).toBeGreaterThanOrEqual(bounds.x);
    expect(open.x + open.width).toBeLessThanOrEqual(bounds.x + bounds.width);
  }

  await cards
    .first()
    .getByRole("button", { name: `Open ${names[0]}` })
    .click();
  const dialog = testPage.getByRole("dialog", { name: "Image preview" });
  const shown = (name: string) => dialog.getByRole("img", { name: new RegExp(name) });
  await expect(shown(names[0])).toBeVisible();
  await dialog.getByRole("region").hover();
  await dialog.getByTestId("question-image-next").click();
  await expect(shown(names[1])).toBeVisible();
  await testPage.keyboard.press("ArrowRight");
  await expect(shown(names[2])).toBeVisible();
  await dialog.getByTestId("question-image-previous").click();
  await expect(shown(names[1])).toBeVisible();
});

async function revealChartPlot(chart: Locator): Promise<void> {
  await chart.getByTestId("rich-output-chart-plot").scrollIntoViewIfNeeded();
}

test("renders and persists native rich output with an explicit file preview", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Desktop rich output",
  });
  const richOutput = session.activeChat().getByTestId("rich-output");

  await expect(richOutput).toBeVisible({ timeout: 30_000 });
  await expect(richOutput.getByRole("heading", { name: "Release health" })).toBeVisible();
  await expect(richOutput.getByTestId("rich-output-metrics")).toContainText("38");
  const checks = richOutput
    .getByTestId("rich-output-group")
    .filter({ has: testPage.getByRole("heading", { name: "Checks", exact: true }) });
  const interpretation = richOutput
    .getByTestId("rich-output-group")
    .filter({ has: testPage.getByRole("heading", { name: "Interpretation", exact: true }) });
  await expect(checks).toBeVisible();
  await expect(interpretation).toContainText("Charts retain accepted CSV data");
  const [checksBox, interpretationBox] = await Promise.all([
    checks.boundingBox(),
    interpretation.boundingBox(),
  ]);
  expect(checksBox).not.toBeNull();
  expect(interpretationBox).not.toBeNull();
  expect(interpretationBox!.x).toBeGreaterThan(checksBox!.x);
  await checks.scrollIntoViewIfNeeded();
  await testPage.screenshot({ path: testInfo.outputPath("composed-desktop.png") });
  const lineChart = richOutput.getByTestId("rich-output-chart-line");
  const barChart = richOutput.getByTestId("rich-output-chart-bar");
  const barPlot = barChart.getByTestId("rich-output-chart-plot");
  await expect(lineChart).toBeVisible();
  await expect(barChart).toBeVisible();
  await revealChartPlot(lineChart);
  await expect(lineChart.locator(".recharts-xAxis text").first()).toBeVisible();
  await expect(lineChart.locator(".recharts-line-curve")).toHaveAttribute("d", /^M[\d.,-]+[CL]/);
  await expect(lineChart.locator(".recharts-yAxis text").first()).toBeVisible();
  await expect(lineChart.locator(".recharts-xAxis")).toContainText("Aug 12");
  // Scroll the observed plot once. Repeating scroll actions while the lazy
  // chart mounts can keep the virtualized transcript in motion indefinitely.
  await barPlot.scrollIntoViewIfNeeded();
  await expect(barPlot).toBeInViewport();
  await expect(barPlot.locator("svg")).toBeVisible({ timeout: 30_000 });
  await expect(barChart.locator(".recharts-xAxis text").first()).toBeVisible({ timeout: 30_000 });
  await expect(barChart.locator(".recharts-yAxis text").first()).toBeVisible();
  await expect(barChart.locator(".recharts-xAxis")).toContainText("/api");

  const singleSeriesLegend = lineChart.getByTestId("rich-output-chart-legend-series_0");
  await expect(singleSeriesLegend).toContainText("p95");
  await expect(singleSeriesLegend).not.toHaveAttribute("role", "button");

  const errorsLegend = barChart.getByRole("button", { name: "Errors" });
  const visibleBars = barChart.locator(".recharts-bar-rectangle");
  await expect(barChart.getByRole("button", { name: "Requests" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "true");
  await expect(visibleBars).toHaveCount(6);

  await barChart.locator(".recharts-bar-rectangle").first().hover();
  const tooltip = barChart.locator(".recharts-tooltip-wrapper");
  await expect(tooltip).toBeVisible();
  await expect(tooltip).toContainText("/api");
  await expect(tooltip).toContainText("2,400");

  await errorsLegend.click();
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "false");
  await expect(visibleBars).toHaveCount(3);
  await errorsLegend.click();
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "true");
  await expect(visibleBars).toHaveCount(6);
  await expect(richOutput.getByText("Raw verification report")).toBeVisible();
  await expect(richOutput).not.toContainText("RICH_OUTPUT_FILE_PREVIEW");

  fs.rmSync(path.join(seedData.repositoryPath, "rich-output-chart-data.csv"), { force: true });
  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByTestId("rich-output")).toContainText("Release health", {
    timeout: 30_000,
  });

  const persisted = session.activeChat().getByTestId("rich-output");
  await expect(persisted.getByTestId("rich-output-chart-line")).toBeVisible();
  await expect(persisted.getByTestId("rich-output-chart-bar")).toBeVisible();
  await revealChartPlot(persisted.getByTestId("rich-output-chart-line"));
  await expect(
    persisted.getByTestId("rich-output-chart-line").locator(".recharts-xAxis text").first(),
  ).toBeVisible();
  await expect(
    persisted
      .getByTestId("rich-output-chart-line")
      .getByTestId("rich-output-chart-legend-series_0"),
  ).toContainText("p95");
  await revealChartPlot(persisted.getByTestId("rich-output-chart-bar"));
  await expect(persisted.getByRole("button", { name: "Errors" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await persisted.getByTestId("rich-output-file-preview-toggle").click();
  await expect(persisted).toContainText(RICH_OUTPUT_FILE_CONTENT.trim(), { timeout: 10_000 });

  await persisted.getByTestId("rich-output-file-open").click();
  await expect(testPage.locator(`.dv-default-tab:has-text('${RICH_OUTPUT_FILE}')`)).toBeVisible({
    timeout: 10_000,
  });
});

test("renders complete chart geometry when device animation is disabled", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await testPage.addInitScript(() => {
    window.localStorage.setItem("kandev.settings.richOutputAnimations", "false");
    // This case checks static Recharts geometry. The lazy plot mount has its
    // own coverage above; make visibility callbacks immediate here so the
    // animation assertion cannot race with an inner transcript scroll.
    class ImmediateIntersectionObserver {
      private readonly callback: IntersectionObserverCallback;

      constructor(callback: IntersectionObserverCallback) {
        this.callback = callback;
      }

      observe(target: Element) {
        this.callback(
          [
            {
              isIntersecting: true,
              intersectionRatio: 1,
              target,
              boundingClientRect: target.getBoundingClientRect(),
              intersectionRect: target.getBoundingClientRect(),
              rootBounds: null,
              time: performance.now(),
            } as IntersectionObserverEntry,
          ],
          this as unknown as IntersectionObserver,
        );
      }

      unobserve() {}
      disconnect() {}
      takeRecords(): IntersectionObserverEntry[] {
        return [];
      }
    }
    Object.defineProperty(window, "IntersectionObserver", {
      configurable: true,
      value: ImmediateIntersectionObserver,
    });
  });
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Static desktop rich output",
  });
  const richOutput = session.activeChat().getByTestId("rich-output");
  const lineChart = richOutput.getByTestId("rich-output-chart-line");
  const barChart = richOutput.getByTestId("rich-output-chart-bar");
  const barPlot = barChart.getByTestId("rich-output-chart-plot");

  await expect(richOutput).toBeVisible({ timeout: 30_000 });
  await expect(barChart).toBeVisible({ timeout: 30_000 });
  await lineChart.scrollIntoViewIfNeeded();
  const line = lineChart.locator(".recharts-line-curve");
  await expect(line).toBeVisible({ timeout: 30_000 });
  await expect(line).toHaveAttribute("d", /^M[\d.,-]+[CL]/);
  await expect(line).not.toHaveAttribute("stroke-dasharray", /\d/);

  await barPlot.evaluate((element) =>
    element.scrollIntoView({ block: "center", inline: "nearest", behavior: "instant" }),
  );
  await expect(barPlot.locator("svg")).toBeVisible({ timeout: 30_000 });
  await expect(barPlot.locator(".recharts-bar-rectangle")).toHaveCount(6, {
    timeout: 30_000,
  });
});

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-002.4, AC-AGENTS-AGENT-RICH-OUTPUT-002.6
test("replays a historical CSV report without its source file", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Historical rich output",
    historical: true,
  });
  const report = session.activeChat().getByTestId("rich-output");
  await expect(report).toHaveCount(1);
  await expect(report).toContainText("Historical health", { timeout: 30_000 });
  await expect(report.getByTestId("rich-output-chart-bar")).toContainText("Stored CSV sample");
  await expect(report.getByTestId("rich-output-metrics")).toContainText("38");
  await report.getByTestId("rich-output-file-preview-toggle").click();
  await expect(report).toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByTestId("rich-output")).toContainText("Historical health");
});

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-001.18, AC-AGENTS-AGENT-RICH-OUTPUT-002.8
test("narrow mouse-input layouts use phone composition and touch-sized controls", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Narrow rich output",
  });
  expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
  const report = session.activeChat().getByTestId("rich-output");
  await expect(report).toHaveCount(1);
  const groups = report.getByTestId("rich-output-group");
  await expect(groups).toHaveCount(2);
  const [first, second] = await Promise.all([
    groups.nth(0).boundingBox(),
    groups.nth(1).boundingBox(),
  ]);
  expect(first).not.toBeNull();
  expect(second).not.toBeNull();
  expect(second!.y).toBeGreaterThan(first!.y + first!.height);
  const toggle = report.getByTestId("rich-output-file-preview-toggle");
  await toggle.scrollIntoViewIfNeeded();
  const box = await toggle.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  await toggle.click();
  await expect(report).toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
  await testPage.screenshot({ path: testInfo.outputPath("narrow-fine-pointer.png") });
});

// @covers AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.5
test("narrow fine-pointer image inspection retains touch-sized controls", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.emulateMedia({ reducedMotion: "reduce" });
  const payload = await seedSizedImage(testPage, seedData.repositoryPath, { width: 1, height: 1 });
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Narrow image inspection",
    payload,
  });
  expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
  const trigger = session
    .activeChat()
    .getByRole("button", { name: `Open ${RICH_OUTPUT_IMAGE}`, exact: true });
  await expect(trigger).toBeVisible();
  await expectTouchTarget(trigger);
  await trigger.click();
  const close = await expectImageDialogContained(testPage);
  await close.click();
  await expect(testPage.getByRole("dialog")).toBeHidden();
  await expect(trigger).toBeFocused();
});

test("switches diff preview layouts on the current page", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await checkRichDiffPreview(testPage, apiClient, seedData);
  if (prCapture.capturing) {
    await testPage.getByTestId("rich-output-file").scrollIntoViewIfNeeded();
    await prCapture.screenshot("expanded-diff", {
      caption: "Automatically expanded side-by-side diff preview",
    });
  }
});

// @covers AC-AGENTS-RICH-OUTPUT-FILES-002.4, AC-AGENTS-RICH-OUTPUT-FILES-003.1, AC-AGENTS-RICH-OUTPUT-FILES-003.2
test("rejects a missing preview then persists a task artifact preview", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Task artifact rich output",
    taskArtifacts: true,
  });
  const chat = session.activeChat();
  const report = chat.getByTestId("rich-output");
  const errorTrigger = chat.getByTestId("rich-output-error-trigger");
  const card = report.getByTestId("rich-output-file").filter({ hasText: "Task artifact" });
  await expect(report).toHaveCount(1);
  await expect(errorTrigger).toHaveCount(1);
  await expect(card).toHaveCount(1);
  await errorTrigger.click();
  const errorDialog = testPage.getByRole("dialog", { name: "Visual output error" });
  await expect(errorDialog).toContainText("File not found");
  await expect(errorDialog).toContainText("Nothing was published");
  if (prCapture.capturing) {
    await prCapture.screenshot("desktop-missing-file-error", {
      caption: "Desktop rich-output error from a missing task artifact",
    });
  }
  await errorDialog.getByRole("button", { name: "Close", exact: true }).click();
  await expect(errorDialog).toBeHidden();
  await expect(card).toBeVisible({ timeout: 30_000 });
  await expect(card.locator("img")).toBeVisible();
  await expect
    .poll(() => card.locator("img").evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBe(160);
  await testPage.reload();
  await session.waitForLoad();
  const restoredChat = session.activeChat();
  const restored = restoredChat.getByTestId("rich-output");
  await expect(restoredChat.getByTestId("rich-output-error-trigger")).toHaveCount(1);
  await expect(restored).toHaveCount(1);
  const restoredCard = restored
    .getByTestId("rich-output-file")
    .filter({ hasText: "Task artifact" });
  await expect(restoredCard).toHaveCount(1);
  await expect(restoredCard.locator("img")).toBeVisible();
  if (prCapture.capturing) {
    await restoredCard.scrollIntoViewIfNeeded();
    await prCapture.screenshot("desktop-task-artifact-preview", {
      caption: "Desktop rich-output preview loaded from task artifacts",
    });
  }
  await restoredCard.getByTestId("rich-output-file-open").click();
  await expect(
    testPage.locator('.dv-default-tab:has-text("task-artifact-preview.png")'),
  ).toBeVisible();
  await expect(testPage.locator('img[alt*="task-artifact-preview.png"]').last()).toBeVisible();
  await expect(testPage.getByTestId("symlink-indicator")).toHaveCount(0);
  if (prCapture.capturing) {
    await prCapture.screenshot("desktop-task-artifact-open", {
      caption: "Desktop viewer with a task artifact",
    });
  }
});
