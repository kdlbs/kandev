import path from "node:path";
import fs from "node:fs";
import { test, expect } from "../../fixtures/test-base";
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
}, testInfo) => {
  test.skip(testInfo.project.name !== "mobile-chrome", "mobile-only preview refresh");
  const watcher = watchWs(testPage);
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Mobile rich output preview refresh",
  });
  const report = session.activeChat().getByTestId("rich-output");
  const card = report.getByTestId("rich-output-file").filter({ hasText: RICH_OUTPUT_FILE });
  await expect(card).toHaveCount(1);
  await reopenRichOutputPreviewWithCurrentContents({
    card,
    repositoryPath: seedData.repositoryPath,
    watcher,
    touch: true,
    onMissingFile: async () => {
      if (!prCapture.capturing) return;
      await card.scrollIntoViewIfNeeded();
      await expect(card).toBeInViewport();
      await prCapture.screenshot("phone-missing-file", {
        caption: "Phone rich-output card when the referenced file is missing",
      });
    },
  });
  await expect(card).toContainText(RICH_OUTPUT_FILE_UPDATED_CONTENT.trim());
  if (prCapture.capturing) {
    await card.scrollIntoViewIfNeeded();
    await expect(card).toBeInViewport();
    await prCapture.screenshot("phone-preview-refresh", {
      caption: "Phone rich-output text preview after reopening",
    });
  }
});

// @covers AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.1, AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.2,
// AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.3, AC-AGENTS-IMAGE-PREVIEW-DEFAULTS-001.6
test("mobile image previews expand automatically with reachable hide and open actions", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Mobile automatic image preview",
    payload: seedRichOutputImage(seedData.repositoryPath),
  });
  const report = session.activeChat().getByTestId("rich-output");
  const card = report.getByTestId("rich-output-file").filter({ hasText: RICH_OUTPUT_IMAGE });
  const toggle = card.getByTestId("rich-output-file-preview-toggle");
  const image = card.locator("img");
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(image).toBeVisible();
  await card.scrollIntoViewIfNeeded();
  await expect(toggle).toBeInViewport();
  await expect(card.getByTestId("rich-output-file-open")).toBeInViewport();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(640);
  await expect(
    report
      .getByTestId("rich-output-file")
      .filter({ hasText: RICH_OUTPUT_FILE })
      .getByTestId("rich-output-file-preview-toggle"),
  ).toHaveAttribute("aria-expanded", "false");
  const imageBox = await image.boundingBox();
  const cardBox = await card.boundingBox();
  expect(imageBox).not.toBeNull();
  expect(cardBox).not.toBeNull();
  expect(imageBox!.x).toBeGreaterThanOrEqual(cardBox!.x);
  expect(imageBox!.x + imageBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  for (const button of await card.getByRole("button").all()) {
    expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  // @covers AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.1, AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.5
  const trigger = card.getByRole("button", { name: `Open ${RICH_OUTPUT_IMAGE}`, exact: true });
  await trigger.tap();
  const dialog = testPage.getByRole("dialog", { name: "Image preview" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("img")).toHaveAttribute("src", (await image.getAttribute("src"))!);
  await expect
    .poll(() => dialog.getByRole("img").evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBe(640);
  const close = await expectImageDialogContained(testPage);
  expect((await dialog.getByRole("img").boundingBox())!.width).toBeGreaterThan(imageBox!.width);
  await testPage.screenshot({ path: testInfo.outputPath("expanded-image-phone.png") });
  await close.tap();
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await testPage.screenshot({ path: testInfo.outputPath("automatic-image-phone.png") });
  await toggle.tap();
  await expect(image).toHaveCount(0);
  await toggle.tap();
  await expect(image).toBeVisible();
  await card.getByTestId("rich-output-file-open").tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible();
  await expect(viewer.getByRole("img", { name: RICH_OUTPUT_IMAGE, exact: true })).toBeVisible();
});

// @covers AC-AGENTS-SHARED-IMAGE-INSPECTION-001.7
test("mobile image inspection steps between the previews of one output", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const names = ["gallery-first.png", "gallery-second.png"];
  seedRichOutputImage(seedData.repositoryPath);
  for (const name of names) {
    fs.copyFileSync(
      path.join(seedData.repositoryPath, RICH_OUTPUT_IMAGE),
      path.join(seedData.repositoryPath, name),
    );
  }
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Phone image gallery",
    payload: {
      version: 2,
      catalog_version: 1,
      title: "Screenshots",
      spec: {
        root: "row",
        elements: {
          row: { type: "Stack", props: { direction: "horizontal" }, children: ["a", "b"] },
          a: { type: "FilePreview", props: { path: names[0], title: names[0] }, children: [] },
          b: { type: "FilePreview", props: { path: names[1], title: names[1] }, children: [] },
        },
      },
    },
  });
  const images = session.activeChat().getByTestId("rich-output-file").locator("img");
  await expect(images).toHaveCount(2);

  await session
    .activeChat()
    .getByRole("button", { name: `Open ${names[0]}` })
    .tap();
  const dialog = testPage.getByRole("dialog", { name: "Image preview" });
  const shown = (name: string) => dialog.getByRole("img", { name: new RegExp(name) });
  await expect(shown(names[0])).toBeVisible();
  await dialog.getByTestId("question-image-next").tap();
  await expect(shown(names[1])).toBeVisible();
  await dialog.getByTestId("question-image-previous").tap();
  await expect(shown(names[0])).toBeVisible();
});

test("mobile rich output stays contained and opens the native file viewer", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.skip(testInfo.project.name !== "mobile-chrome", "mobile-only rich output layout");
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Mobile rich output",
  });
  const richOutput = session.activeChat().getByTestId("rich-output");
  const charts = richOutput.locator('figure[data-testid^="rich-output-chart-"]');

  await expect(richOutput).toBeVisible({ timeout: 30_000 });
  await expect(charts).toHaveCount(2);
  const checks = richOutput
    .getByTestId("rich-output-group")
    .filter({ has: testPage.getByRole("heading", { name: "Checks", exact: true }) });
  const interpretation = richOutput
    .getByTestId("rich-output-group")
    .filter({ has: testPage.getByRole("heading", { name: "Interpretation", exact: true }) });
  const [checksBox, interpretationBox] = await Promise.all([
    checks.boundingBox(),
    interpretation.boundingBox(),
  ]);
  expect(checksBox).not.toBeNull();
  expect(interpretationBox).not.toBeNull();
  expect(interpretationBox!.y).toBeGreaterThan(checksBox!.y + checksBox!.height);
  await checks.scrollIntoViewIfNeeded();
  await testPage.screenshot({ path: testInfo.outputPath("composed-phone.png") });
  const lineChart = richOutput.getByTestId("rich-output-chart-line");
  const barChart = richOutput.getByTestId("rich-output-chart-bar");
  await expect(lineChart).toBeVisible();
  await expect(barChart).toBeVisible();
  await lineChart.getByTestId("rich-output-chart-plot").scrollIntoViewIfNeeded();
  await expect(lineChart.locator(".recharts-xAxis text").first()).toBeVisible({ timeout: 15_000 });
  await expect(lineChart.locator(".recharts-yAxis text").first()).toBeVisible({ timeout: 15_000 });
  await barChart.getByTestId("rich-output-chart-plot").scrollIntoViewIfNeeded();
  await expect(barChart.locator(".recharts-xAxis text").first()).toBeVisible({ timeout: 15_000 });
  await expect(barChart.locator(".recharts-yAxis text").first()).toBeVisible({ timeout: 15_000 });
  await expect(lineChart.getByTestId("rich-output-chart-legend-series_0")).toContainText("p95");

  const errorsLegend = barChart.getByRole("button", { name: "Errors" });
  const visibleBars = barChart.locator(".recharts-bar-rectangle");
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "true");
  await expect(visibleBars).toHaveCount(6);
  await errorsLegend.tap();
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "false");
  await expect(visibleBars).toHaveCount(3);
  await errorsLegend.tap();
  await expect(errorsLegend).toHaveAttribute("aria-pressed", "true");
  await expect(visibleBars).toHaveCount(6);
  await expect
    .poll(() =>
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    )
    .toBe(true);

  const cardBox = await richOutput.boundingBox();
  expect(cardBox).not.toBeNull();
  for (const chart of await charts.all()) {
    const chartBox = await chart.boundingBox();
    expect(chartBox).not.toBeNull();
    expect(chartBox!.x).toBeGreaterThanOrEqual(cardBox!.x);
    expect(chartBox!.x + chartBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width + 1);
  }

  for (const button of await richOutput.getByRole("button").all()) {
    const buttonBox = await button.boundingBox();
    expect(buttonBox).not.toBeNull();
    expect(buttonBox!.height).toBeGreaterThanOrEqual(44);
  }

  await richOutput.getByTestId("rich-output-file-preview-toggle").tap();
  await expect(richOutput).toContainText(RICH_OUTPUT_FILE_CONTENT.trim(), { timeout: 10_000 });

  await richOutput.getByTestId("rich-output-file-open").tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible({ timeout: 10_000 });
  await expect(viewer.getByTestId("mobile-file-viewer-content")).toContainText("checks=38");
});

// @covers AC-AGENTS-IMAGE-PREVIEW-EXPANSION-001.5
for (const size of [
  { width: 1, height: 1 },
  { width: 80, height: 1600 },
  { width: 1600, height: 128 },
]) {
  test(`mobile image inspection contains a ${size.width}x${size.height} image`, async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const payload = await seedSizedImage(testPage, seedData.repositoryPath, size);
    const session = await seedRichOutputTask({
      page: testPage,
      apiClient,
      seedData,
      title: "Image inspection geometry",
      payload,
    });
    const trigger = session
      .activeChat()
      .getByRole("button", { name: `Open ${RICH_OUTPUT_IMAGE}`, exact: true });
    await expect(trigger).toBeVisible();
    await expectTouchTarget(trigger);
    await trigger.tap();
    const close = await expectImageDialogContained(testPage);
    await close.tap();
    await expect(testPage.getByRole("dialog")).toBeHidden();
    await expect(trigger).toBeFocused();
  });
}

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
test("mobile rejects a missing preview then persists a task artifact preview", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const session = await seedRichOutputTask({
    page: testPage,
    apiClient,
    seedData,
    title: "Mobile task artifact rich output",
    taskArtifacts: true,
  });
  const chat = session.activeChat();
  const report = chat.getByTestId("rich-output");
  const errorTrigger = chat.getByTestId("rich-output-error-trigger");
  const card = report.getByTestId("rich-output-file").filter({ hasText: "Task artifact" });
  await expect(report).toHaveCount(1);
  await expect(errorTrigger).toHaveCount(1);
  await expect(card).toHaveCount(1);
  await errorTrigger.tap();
  const drawer = testPage.getByTestId("rich-output-error-drawer");
  const errorDialog = testPage.getByRole("dialog", { name: "Visual output error" });
  await expect(drawer).toBeVisible();
  await expect(errorDialog).toContainText("File not found");
  await expect(errorDialog).toContainText("Nothing was published");
  if (prCapture.capturing) {
    await prCapture.screenshot("phone-missing-file-error", {
      caption: "Phone rich-output error from a missing task artifact",
    });
  }
  await drawer.getByRole("button", { name: "Close", exact: true }).tap();
  await expect(drawer).toBeHidden();
  await expect(card).toBeVisible({ timeout: 30_000 });
  const image = card.locator("img");
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(160);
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
    await prCapture.screenshot("phone-task-artifact-preview", {
      caption: "Phone rich-output preview loaded from task artifacts",
    });
  }
  await restoredCard.getByTestId("rich-output-file-open").tap();
  const viewer = testPage.getByTestId("mobile-file-viewer-panel");
  await expect(viewer).toBeVisible();
  await expect(viewer.locator("img")).toBeVisible();
  await expect(viewer.getByTestId("symlink-indicator")).toHaveCount(0);
  if (prCapture.capturing) {
    await prCapture.screenshot("phone-task-artifact-open", {
      caption: "Phone viewer with a task artifact",
    });
  }
});
