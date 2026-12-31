import { expect, type Locator } from "@playwright/test";

/** Measure the transparent hit area and the painted control face separately. */
export async function expectCompactPhoneAction(locator: Locator, maxFaceHeight = 36) {
  const geometry = await locator.evaluate((element) => {
    const style = getComputedStyle(element);
    const box = element.getBoundingClientRect();
    const borderTop = Number.parseFloat(style.borderTopWidth) || 0;
    const borderBottom = Number.parseFloat(style.borderBottomWidth) || 0;
    return {
      targetWidth: box.width,
      targetHeight: box.height,
      faceHeight: box.height - borderTop - borderBottom,
      borderTop,
      borderBottom,
    };
  });
  expect(geometry.targetWidth).toBeGreaterThanOrEqual(44);
  expect(geometry.targetHeight).toBeGreaterThanOrEqual(44);
  expect(geometry.faceHeight).toBeLessThanOrEqual(maxFaceHeight);
  expect(geometry.faceHeight).toBeGreaterThan(0);
  return geometry;
}

/** A small control with an invisible tap area: points across its span still hit it. */
export async function expectInvisibleHitArea(locator: Locator) {
  await locator.scrollIntoViewIfNeeded();
  const result = await locator.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const x = box.left + box.width / 2;
    const y = box.top + box.height / 2;
    // Near a screen edge the span shifts inward instead of leaving the viewport.
    const left = Math.max(5, x - 20);
    const hits = [
      document.elementFromPoint(x, y - 20),
      document.elementFromPoint(x, y + 20),
      document.elementFromPoint(left, y),
      document.elementFromPoint(left + 38, y),
    ];
    const misses = hits.flatMap((hit, index) =>
      hit && element.contains(hit)
        ? []
        : [`${["above", "below", "left", "right"][index]} hit ${hit?.outerHTML.slice(0, 80)}`],
    );
    return { height: box.height, misses };
  });
  expect(result.misses).toEqual([]);
  expect(result.height).toBeLessThan(36);
}
