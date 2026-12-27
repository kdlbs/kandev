import { expect } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { getDockviewGroupWidth, resizeColumnViaSplitview } from "../../helpers/dockview-resize";

type Box = { x: number; y: number; width: number; height: number };

function boxesOverlap(first: Box, second: Box) {
  return (
    first.x < second.x + second.width &&
    first.x + first.width > second.x &&
    first.y < second.y + second.height &&
    first.y + first.height > second.y
  );
}

async function expectCommitMetadataClear(row: Locator, metadata: Locator | null, actions: Locator) {
  const toggle = row.getByTestId("commit-toggle");
  const [shaBox, subjectBox, metadataBox, actionsBox] = await Promise.all([
    toggle.locator("code").boundingBox(),
    toggle.locator("span.truncate").boundingBox(),
    metadata?.boundingBox(),
    actions.boundingBox(),
  ]);
  if (!shaBox || !subjectBox || !actionsBox) {
    throw new Error("Expected commit identity and metadata bounds");
  }
  expect(subjectBox.width).toBeGreaterThan(32);
  expect(subjectBox.x + subjectBox.width).toBeLessThanOrEqual(actionsBox.x);
  expect(
    Math.abs(subjectBox.y + subjectBox.height / 2 - actionsBox.y - actionsBox.height / 2),
  ).toBeLessThan(1);
  if (!metadata) return;
  if (!metadataBox) throw new Error("Expected visible commit metadata");
  expect(
    Math.abs(subjectBox.y + subjectBox.height / 2 - metadataBox.y - metadataBox.height / 2),
  ).toBeLessThan(1);
  expect(boxesOverlap(shaBox, metadataBox)).toBe(false);
  expect(boxesOverlap(subjectBox, metadataBox)).toBe(false);
  expect(boxesOverlap(metadataBox, actionsBox)).toBe(false);
}

async function expectControlOwnsHitPoint(control: Locator) {
  const ownsHitPoint = await control.evaluate((element) => {
    const bounds = element.getBoundingClientRect();
    const target = document.elementFromPoint(
      bounds.x + bounds.width / 2,
      bounds.y + bounds.height / 2,
    );
    return target === element || element.contains(target);
  });
  expect(ownsHitPoint).toBe(true);
}

export async function resizeChangesDockToWidth(page: Page, panel: Locator, targetWidth: number) {
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  const scrollWidth = await scrollOwner.evaluate((element) => element.clientWidth);
  if (scrollWidth === targetWidth) return;
  const groupWidth = await getDockviewGroupWidth(page, "changes");
  await resizeColumnViaSplitview(page, "right", targetWidth + groupWidth - scrollWidth);
  await expect.poll(() => scrollOwner.evaluate((element) => element.clientWidth)).toBe(targetWidth);
}

async function readNarrowGeometry(row: Locator, nextRow: Locator, scrollOwner: Locator) {
  const [bounds, nextTop, scrollTop] = await Promise.all([
    row.evaluate((element) => {
      const { height, top } = element.getBoundingClientRect();
      return { height, top };
    }),
    nextRow.evaluate((element) => element.getBoundingClientRect().top),
    scrollOwner.evaluate((element) => element.scrollTop),
  ]);
  // Other sections above the commit list can finish loading during a capture.
  return { rowHeight: bounds.height, nextRowTop: nextTop - bounds.top, scrollTop };
}

export async function checkNarrowDockCommitGeometry(
  page: Page,
  prCapture: PrAssetCapture,
  panel: Locator,
  primary: Locator,
) {
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  await resizeChangesDockToWidth(page, panel, 194);
  const commits = primary.getByTestId("commits-section-collapse-toggle");
  if ((await commits.getAttribute("aria-expanded")) === "false") await commits.click();
  await expect(commits).toHaveAttribute("aria-expanded", "true");
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });

  const rows = primary.locator('[data-testid^="commit-row-"]');
  const row = rows.first();
  const nextRow = rows.nth(1);
  const toggle = row.getByTestId("commit-toggle");
  const stats = row.getByTestId("commit-stats");
  const time = row.locator('span[class~="group-hover:flex"][class~="text-muted-foreground"]');
  const actionArea = row.getByTestId("commit-actions");
  const actions = row.getByRole("button", { name: /reset to this commit/i }).locator("xpath=..");
  const controls = [
    row.getByRole("button", { name: "Open commit", exact: true }),
    row.getByRole("button", { name: "Amend commit message", exact: true }),
    row.getByRole("button", { name: "Revert commit", exact: true }),
    row.getByRole("button", { name: "Reset to this commit", exact: true }),
  ];
  await expect.poll(() => scrollOwner.evaluate((element) => element.clientWidth)).toBe(194);
  await expect(row).toBeVisible();
  await expect(stats).toBeVisible();
  await expect(time).toBeHidden();
  const rest = await readNarrowGeometry(row, nextRow, scrollOwner);
  await prCapture.screenshot("narrow-commit-rest", {
    caption: "Narrow Changes dock keeps commit identity and stats separated before focus.",
  });
  await expectCommitMetadataClear(row, stats, actionArea);

  await page.mouse.move(0, 0);
  await toggle.press("Tab");
  await expect(controls[0]).toBeFocused();
  for (const control of controls.slice(1)) {
    await page.keyboard.press("Tab");
    await expect(control).toBeFocused();
  }
  await expect(actions).toHaveCSS("opacity", "1");
  await expect(actions).toHaveCSS("pointer-events", "auto");
  await expect(stats).toBeHidden();
  await expectCommitMetadataClear(row, null, actionArea);
  for (const control of controls) {
    await expect(control).toBeVisible();
    await expectControlOwnsHitPoint(control);
  }
  const focused = await readNarrowGeometry(row, nextRow, scrollOwner);
  expect(Math.abs(focused.rowHeight - rest.rowHeight)).toBeLessThanOrEqual(1);
  expect(Math.abs(focused.nextRowTop - rest.nextRowTop)).toBeLessThanOrEqual(1);
  expect(Math.abs(focused.scrollTop - rest.scrollTop)).toBeLessThanOrEqual(0.5);
  await prCapture.screenshot("narrow-commit-focus", {
    caption: "Narrow Changes dock keeps all commit actions reachable by keyboard.",
  });

  await page.keyboard.press("Tab");
  await page.mouse.move(0, 0);
  await expect(actions).toHaveCSS("opacity", "0");
  await row.hover();
  await expect(actions).toHaveCSS("opacity", "1");
  await expect(actions).toHaveCSS("pointer-events", "auto");
  await expect(stats).toBeHidden();
  await expect(time).toBeHidden();
  await expectCommitMetadataClear(row, null, actionArea);
  for (const control of controls) {
    await expect(control).toBeVisible();
    await expectControlOwnsHitPoint(control);
  }
  const hovered = await readNarrowGeometry(row, nextRow, scrollOwner);
  expect(Math.abs(hovered.rowHeight - rest.rowHeight)).toBeLessThanOrEqual(1);
  expect(Math.abs(hovered.nextRowTop - rest.nextRowTop)).toBeLessThanOrEqual(1);
  expect(Math.abs(hovered.scrollTop - rest.scrollTop)).toBeLessThanOrEqual(0.5);
  await prCapture.screenshot("narrow-commit-hover", {
    caption: "Narrow Changes dock replaces metadata with actions on hover.",
  });

  await page.mouse.move(0, 0);
  await expect(actions).toHaveCSS("opacity", "0");
  await expect(stats).toBeVisible();
  await expect(time).toBeHidden();
  await expectCommitMetadataClear(row, stats, actionArea);
  const left = await readNarrowGeometry(row, nextRow, scrollOwner);
  expect(Math.abs(left.rowHeight - rest.rowHeight)).toBeLessThanOrEqual(1);
  expect(Math.abs(left.nextRowTop - rest.nextRowTop)).toBeLessThanOrEqual(1);
  expect(Math.abs(left.scrollTop - rest.scrollTop)).toBeLessThanOrEqual(0.5);
  await prCapture.screenshot("narrow-commit-leave", {
    caption: "Narrow Changes dock restores stats after the pointer leaves.",
  });
}

export async function checkProviderCommitDockGeometry(
  page: Page,
  prCapture: PrAssetCapture,
  panel: Locator,
  row: Locator,
  nextRow: Locator,
) {
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  const toggle = row.getByTestId("commit-toggle");
  const sha = toggle.locator("code");
  const subject = toggle.locator("span.truncate");
  const openButton = row.getByRole("button", { name: "Open commit", exact: true });
  const actionArea = openButton.locator("xpath=..");
  const metadata = row.getByTestId("commit-metadata");
  const time = row.locator('span[class~="group-hover:flex"][class~="text-muted-foreground"]');

  for (const width of [194, 268, 376]) {
    await resizeChangesDockToWidth(page, panel, width);
    await expect.poll(() => scrollOwner.evaluate((element) => element.clientWidth)).toBe(width);
    await page.mouse.move(0, 0);
    await expect(time).toBeHidden();
    await expect(metadata).toBeAttached();
    const rest = await readNarrowGeometry(row, nextRow, scrollOwner);
    await expect(subject).toBeVisible();
    const [shaBox, subjectBox, actionBox] = await Promise.all([
      sha.boundingBox(),
      subject.boundingBox(),
      actionArea.boundingBox(),
    ]);
    if (!shaBox || !subjectBox || !actionBox) {
      throw new Error("Expected provider commit identity and open action bounds");
    }
    const metadataBox = await metadata.boundingBox();
    if (!metadataBox) throw new Error("Expected provider metadata space bounds");
    expect(metadataBox.height).toBeGreaterThanOrEqual(17);
    expect(subjectBox.width).toBeGreaterThan(64);
    expect(boxesOverlap(shaBox, subjectBox)).toBe(false);
    expect(boxesOverlap(shaBox, actionBox)).toBe(false);
    expect(boxesOverlap(subjectBox, actionBox)).toBe(false);
    await expectControlOwnsHitPoint(openButton);
    await prCapture.screenshot(`provider-commit-${width}-rest`, {
      caption: `PR-only commit identity and open action at ${width}px before hover.`,
    });

    await row.hover();
    await expect(time).toBeVisible();
    const hovered = await readNarrowGeometry(row, nextRow, scrollOwner);
    expect(Math.abs(hovered.rowHeight - rest.rowHeight)).toBeLessThanOrEqual(1);
    expect(Math.abs(hovered.nextRowTop - rest.nextRowTop)).toBeLessThanOrEqual(1);
    expect(Math.abs(hovered.scrollTop - rest.scrollTop)).toBeLessThanOrEqual(0.5);
    await expectCommitMetadataClear(row, metadata, actionArea);
    await expectControlOwnsHitPoint(openButton);
    await prCapture.screenshot(`provider-commit-${width}-hover`, {
      caption: `PR-only commit time and open action at ${width}px on hover.`,
    });

    await page.mouse.move(0, 0);
    await expect(time).toBeHidden();
    const left = await readNarrowGeometry(row, nextRow, scrollOwner);
    expect(Math.abs(left.rowHeight - rest.rowHeight)).toBeLessThanOrEqual(1);
    expect(Math.abs(left.nextRowTop - rest.nextRowTop)).toBeLessThanOrEqual(1);
    expect(Math.abs(left.scrollTop - rest.scrollTop)).toBeLessThanOrEqual(0.5);
    await expectControlOwnsHitPoint(openButton);
    await prCapture.screenshot(`provider-commit-${width}-leave`, {
      caption: `PR-only commit identity and open action at ${width}px after pointer leave.`,
    });
  }
}
