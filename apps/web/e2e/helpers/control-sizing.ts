import { expect, type Locator } from "@playwright/test";

const PIXEL_TOLERANCE = 1;
const TOUCH_TARGET_PIXEL_TOLERANCE = 0.01;

export async function controlHeight(locator: Locator): Promise<number> {
  const box = await locator.boundingBox();
  expect(box, "control should have a rendered bounding box").not.toBeNull();
  return box!.height;
}

export async function expectControlHeight(
  locator: Locator,
  expectedHeight: number,
  tolerance = PIXEL_TOLERANCE,
): Promise<void> {
  const height = await controlHeight(locator);
  expect(Math.abs(height - expectedHeight)).toBeLessThanOrEqual(tolerance);
}

export async function expectControlWidth(
  locator: Locator,
  expectedWidth: number,
  tolerance = PIXEL_TOLERANCE,
): Promise<void> {
  const box = await locator.boundingBox();
  expect(box, "control should have a rendered bounding box").not.toBeNull();
  expect(Math.abs(box!.width - expectedWidth)).toBeLessThanOrEqual(tolerance);
}

export async function expectTouchSquareControl(locator: Locator): Promise<void> {
  await expect
    .poll(async () => {
      const box = await locator.boundingBox();
      return box ? Math.min(box.height, box.width) : 0;
    })
    .toBeGreaterThanOrEqual(44 - TOUCH_TARGET_PIXEL_TOLERANCE);
  const box = await locator.boundingBox();
  expect(box, "touch control should have a rendered bounding box").not.toBeNull();
  expect(box!.height + TOUCH_TARGET_PIXEL_TOLERANCE).toBeGreaterThanOrEqual(44);
  expect(box!.width + TOUCH_TARGET_PIXEL_TOLERANCE).toBeGreaterThanOrEqual(44);
}

export async function expectTouchControl(locator: Locator, label = "touch control"): Promise<void> {
  await expect
    .poll(async () => (await locator.boundingBox())?.height ?? 0, {
      message: `${label} should settle at its minimum touch height`,
    })
    .toBeGreaterThanOrEqual(44 - TOUCH_TARGET_PIXEL_TOLERANCE);
  const box = await locator.boundingBox();
  expect(box, `${label} should have a rendered bounding box`).not.toBeNull();
  expect(
    box!.height + TOUCH_TARGET_PIXEL_TOLERANCE,
    `${label} must be at least 44px tall`,
  ).toBeGreaterThanOrEqual(44);
}

/** Shared controls paint a 32px face inside their 44px touch target. */
export async function expectTouchFace(control: Locator, expectedHeight = 32) {
  await expectTouchControl(control);
  const faceHeight = await control.evaluate((el) => {
    const style = getComputedStyle(el);
    return (
      el.getBoundingClientRect().height -
      parseFloat(style.borderTopWidth) -
      parseFloat(style.borderBottomWidth)
    );
  });
  expect(Math.abs(faceHeight - expectedHeight)).toBeLessThanOrEqual(PIXEL_TOLERANCE);
}

/** Check the inset face separately from the interactive border box. */
export async function expectPhoneAction(button: Locator) {
  await expectTouchSquareControl(button);
  const face = await button.evaluate((el) => {
    const style = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    const top = parseFloat(style.borderTopWidth);
    return { top: box.y + top, height: box.height - top - parseFloat(style.borderBottomWidth) };
  });
  expect(face.height).toBeCloseTo(36, 0);
  return face;
}
