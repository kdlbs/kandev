import { expect, type Locator } from "@playwright/test";

type GlyphSize = 14 | 16;

type BadgeGeometry = {
  halo: number;
  ring: number;
  symbol: number;
  top: number;
  centerX: (glyphRight: number) => number;
};

function badgeGeometry(testId: string, combined: boolean): BadgeGeometry {
  if (
    combined ||
    testId === "pr-ci-bubble-in-progress" ||
    testId === "pr-ci-bubble-failed-in-progress"
  ) {
    return {
      halo: 10,
      ring: 8,
      symbol: 8,
      top: -4,
      centerX: (glyphRight) => glyphRight + 2,
    };
  }
  return {
    halo: 8,
    ring: 0,
    symbol: 6,
    top: -3,
    centerX: (glyphRight) => glyphRight,
  };
}

async function computedSize(element: Locator) {
  return element.evaluate((node) => {
    const { width, height } = getComputedStyle(node);
    return { width: Number.parseFloat(width), height: Number.parseFloat(height) };
  });
}

export async function expectPRCornerGeometry(icon: Locator, testId: string, size: GlyphSize) {
  const badge = icon.getByTestId(testId);
  await expect(badge).toBeVisible();
  const combined = (await badge.getAttribute("data-combined")) === "true";
  const geometry = badgeGeometry(testId, combined);
  const base = icon.locator("svg.tabler-icon-git-pull-request");
  const ring = geometry.ring ? badge.getByTestId("pr-ci-progress-ring") : null;
  const symbol = combined
    ? badge.getByTestId("pr-ci-badge-symbol")
    : (ring ?? badge.locator(":scope > :first-child"));
  const [halo, markBox, glyph, allocated] = await Promise.all([
    badge.boundingBox(),
    symbol.boundingBox(),
    base.boundingBox(),
    base.locator("xpath=../..").boundingBox(),
  ]);
  if (!halo || !markBox || !glyph || !allocated)
    throw new Error("Expected a PR glyph and corner badge");
  // A rotating square's bounding box grows even though its rendered circle
  // does not, so measure the standalone spinner by computed size.
  const mark = !combined && ring ? await computedSize(ring) : markBox;

  expect(glyph.width).toBeCloseTo(size, 1);
  expect(glyph.height).toBeCloseTo(size, 1);
  expect(allocated.width).toBeCloseTo(glyph.width + 7, 1);
  expect(mark.width).toBeCloseTo(geometry.symbol, 1);
  expect(mark.height).toBeCloseTo(geometry.symbol, 1);
  expect(halo.width).toBeCloseTo(geometry.halo, 1);
  expect(halo.height).toBeCloseTo(geometry.halo, 1);
  expect(halo.x + halo.width / 2).toBeCloseTo(geometry.centerX(glyph.x + glyph.width), 1);
  expect(halo.y).toBeCloseTo(glyph.y + geometry.top, 1);
  if (combined) {
    expect(markBox.x + markBox.width / 2).toBeCloseTo(halo.x + halo.width / 2, 1);
    expect(markBox.y).toBeGreaterThan(halo.y + halo.height);
  }
  if (ring) {
    // The top of Tabler's right stem is at (18, 8) in its 24px viewBox.
    const scale = glyph.width / 24;
    const distance = Math.hypot(
      halo.x + halo.width / 2 - (glyph.x + 18 * scale),
      halo.y + halo.height / 2 - (glyph.y + 8 * scale),
    );
    expect(distance).toBeGreaterThanOrEqual(halo.width / 2 + scale + 0.4);
    const ringSize = await computedSize(ring);
    expect(ringSize.width).toBeCloseTo(geometry.ring, 1);
    expect(ringSize.height).toBeCloseTo(geometry.ring, 1);
  }
  return halo;
}

export async function expectTopbarPRCornerGeometry(button: Locator, testId: string, label: string) {
  const corner = await expectPRCornerGeometry(button, testId, 16);
  const buttonBounds = await button.boundingBox();
  const labelBounds = await button.getByText(label, { exact: true }).boundingBox();
  if (!buttonBounds || !labelBounds) throw new Error("Expected topbar button and PR number bounds");
  expect(corner.y).toBeGreaterThanOrEqual(buttonBounds.y + 2);
  expect(corner.x + corner.width).toBeLessThanOrEqual(labelBounds.x - 2);
}

export async function expectConflictCornerGeometry(icon: Locator, size: GlyphSize) {
  await expectPRCornerGeometry(icon, "pr-merge-conflict-warning", size);
}

export async function expectPRProgressRing(icon: Locator, motion: "static" | "animated") {
  const ring = icon.getByTestId("pr-ci-progress-ring");
  await expect(ring).toBeVisible();
  const color = await ring.evaluate((element) => getComputedStyle(element).color);
  for (const side of ["right", "bottom", "left"]) {
    await expect(ring).toHaveCSS(`border-${side}-color`, color);
  }
  await expect(ring).toHaveCSS("border-top-color", "rgba(0, 0, 0, 0)");
  if (motion === "static") {
    await expect(ring).toHaveCSS("animation-name", "none");
  } else {
    await expect(ring).toHaveCSS("animation-name", "spin");
    await expect(ring).toHaveCSS("animation-duration", "1.39s");
  }
}

export async function expectFailingPRRing(mark: Locator) {
  await expect(mark.locator("svg")).toHaveCount(0);
  const ring = mark.getByTestId("pr-ci-progress-ring");
  await expect(ring).toHaveClass(/text-red-500/);
  await expect(ring).toBeVisible();
}

export async function expectPRAutomationDotGeometry(icon: Locator) {
  const [glyph, autoFix, autoMerge] = await Promise.all([
    icon.locator("svg.tabler-icon-git-pull-request").boundingBox(),
    icon.getByTestId("pr-task-automation-auto-fix").boundingBox(),
    icon.getByTestId("pr-task-automation-auto-merge").boundingBox(),
  ]);
  if (!glyph || !autoFix || !autoMerge) throw new Error("Expected a PR glyph and automation dots");
  for (const dot of [autoFix, autoMerge]) {
    expect(dot.width).toBeCloseTo(4, 1);
    expect(dot.height).toBeCloseTo(4, 1);
  }
  expect(autoFix.x + autoFix.width / 2).toBeCloseTo(glyph.x, 1);
  expect(autoFix.y + autoFix.height / 2).toBeCloseTo(glyph.y, 1);
  expect(autoMerge.x + autoMerge.width / 2).toBeCloseTo(glyph.x + glyph.width / 2, 1);
  expect(autoMerge.y + autoMerge.height / 2).toBeCloseTo(glyph.y + glyph.height + 1, 1);
}
