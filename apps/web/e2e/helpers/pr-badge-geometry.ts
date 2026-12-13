import { expect, type Locator } from "@playwright/test";

type GlyphSize = 14 | 16;

export async function expectPRCornerGeometry(icon: Locator, testId: string, size: GlyphSize) {
  const badge = icon.getByTestId(testId);
  await expect(badge).toBeVisible();
  const mixed = testId === "pr-ci-bubble-failed-in-progress";
  const base = icon.locator("svg.tabler-icon-git-pull-request");
  const symbol = mixed ? badge : badge.locator(":scope > :first-child");
  const [halo, mark, glyph, allocated] = await Promise.all([
    (mixed ? badge.locator("..") : badge).boundingBox(),
    symbol.evaluate((element) => {
      const { width, height } = getComputedStyle(element);
      return { width: Number.parseFloat(width), height: Number.parseFloat(height) };
    }),
    base.boundingBox(),
    base.locator("xpath=../..").boundingBox(),
  ]);
  if (!halo || !glyph || !allocated) throw new Error("Expected a PR glyph and corner badge");

  expect(glyph.width).toBeCloseTo(size, 1);
  expect(glyph.height).toBeCloseTo(size, 1);
  expect(allocated.width).toBeCloseTo(glyph.width, 1);
  expect(mark.width).toBeCloseTo(6, 1);
  expect(mark.height).toBeCloseTo(6, 1);
  expect(halo.width).toBeCloseTo(8, 1);
  expect(halo.height).toBeCloseTo(8, 1);
  expect(halo.x + halo.width / 2).toBeCloseTo(glyph.x + glyph.width, 1);
  expect(halo.y).toBeCloseTo(glyph.y - 3, 1);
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
  if (motion === "static") {
    await expect(ring).toHaveCSS("animation-name", "none");
    await expect(ring).toHaveCSS("border-top-color", color);
  } else {
    await expect(ring).toHaveCSS("animation-name", "spin");
    await expect(ring).not.toHaveCSS("border-top-color", "rgba(0, 0, 0, 0)");
    await expect(ring).not.toHaveCSS("border-top-color", color);
  }
}

export async function expectCenteredPRCross(mark: Locator) {
  await expect(mark).toBeVisible();
  const { offsetX, offsetY, clearance } = await mark.evaluate((element) => {
    const ring = element.querySelector('[data-testid="pr-ci-progress-ring"]');
    const cross = element.querySelector("svg");
    const transform = cross?.getScreenCTM();
    if (!ring || !cross || !transform) throw new Error("Expected a progress ring and cross");

    const circle = ring.getBoundingClientRect();
    const ringStyle = getComputedStyle(ring);
    const innerRadius =
      Number.parseFloat(ringStyle.width) / 2 - Number.parseFloat(ringStyle.borderLeftWidth);
    const crossBounds = cross.getBBox();
    const center = new DOMPoint(
      crossBounds.x + crossBounds.width / 2,
      crossBounds.y + crossBounds.height / 2,
    ).matrixTransform(transform);
    const offsetX = center.x - (circle.x + circle.width / 2);
    const offsetY = center.y - (circle.y + circle.height / 2);
    const scale = Math.hypot(transform.a, transform.b);
    const strokeRadius = (Number.parseFloat(getComputedStyle(cross).strokeWidth) * scale) / 2;
    const armRadius = Math.hypot(
      (crossBounds.width * scale) / 2 + Math.abs(offsetX),
      (crossBounds.height * scale) / 2 + Math.abs(offsetY),
    );
    return { offsetX, offsetY, clearance: innerRadius - armRadius - strokeRadius };
  });
  expect(offsetX).toBeCloseTo(0, 1);
  expect(offsetY).toBeCloseTo(0, 1);
  expect(clearance).toBeGreaterThanOrEqual(0.2);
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
  expect(autoMerge.x + autoMerge.width / 2).toBeCloseTo(glyph.x + glyph.width, 1);
  expect(autoMerge.y + autoMerge.height / 2).toBeCloseTo(glyph.y + glyph.height, 1);
}
