import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { touchDragBetween } from "../../helpers/touch-drag";
import {
  expectCompleteInSingleScroller,
  openQueueWithLongMessage,
  SHORT_MESSAGE,
} from "./queued-message-full-read.helpers";

// @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11
// @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12
test("mobile reads a long queued message to its end by touch", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { panel, rows, row, scrollRegion, text, toggle, lastLine } = await openQueueWithLongMessage(
    testPage,
    apiClient,
    seedData,
  );
  await toggle.tap();
  await expectCompleteInSingleScroller(panel, text);
  const [rowBox, textBox] = await Promise.all([row.boundingBox(), text.boundingBox()]);
  expect(textBox!.width).toBeCloseTo(rowBox!.width, 0);
  await expect(lastLine).not.toBeInViewport();

  // On a narrow phone the position and five actions still share the first line.
  const viewport = testPage.viewportSize()!;
  await testPage.setViewportSize({ width: 360, height: viewport.height });
  const [position, sendNow] = await Promise.all([
    row.getByLabel("Position #2").boundingBox(),
    row.getByTestId("queue-entry-send-now").boundingBox(),
  ]);
  expect(position!.x + position!.width).toBeLessThanOrEqual(sendNow!.x);
  expect(position!.y).toBeGreaterThanOrEqual(sendNow!.y);
  expect(position!.y + position!.height).toBeLessThanOrEqual(sendNow!.y + sendNow!.height);
  await testPage.setViewportSize(viewport);

  const region = (await scrollRegion.boundingBox())!;
  const x = region.x + region.width / 2;
  await expect(async () => {
    await touchDragBetween(
      testPage,
      { x, y: region.y + region.height - 8 },
      { x, y: region.y + 48 },
    );
    await expect(lastLine).toBeInViewport({ timeout: 200 });
  }).toPass();
  for (const testId of ["queue-entry-send-now", "queue-entry-expand", "queue-entry-remove"]) {
    const action = row.getByTestId(testId);
    await expect(action).toBeInViewport({ ratio: 0.95 });
    const box = (await action.boundingBox())!;
    expect(Math.round(Math.min(box.width, box.height))).toBeGreaterThanOrEqual(44);
  }
  await prCapture.screenshot("queued-message-end-phone", {
    caption: "Phone: the end of an opened queued message at full row width, with its actions",
  });

  // A tap during the glide only stops the scroll.
  await expect
    .poll(() =>
      scrollRegion.evaluate(async (element) => {
        const before = element.scrollTop;
        for (let frame = 0; frame < 6; frame += 1) {
          await new Promise((resolve) => requestAnimationFrame(resolve));
        }
        return element.scrollTop === before;
      }),
    )
    .toBe(true);

  // A shorter window measures the row again, which must not lose the reading position.
  const readingPosition = await scrollRegion.evaluate((element) => element.scrollTop);
  await testPage.setViewportSize({ width: viewport.width, height: viewport.height - 60 });
  await expect
    .poll(async () => (await scrollRegion.boundingBox())!.height)
    .toBeLessThan(region.height);
  const positionAfterResize = await scrollRegion.evaluate(async (element) => {
    for (let frame = 0; frame < 2; frame += 1) {
      await new Promise((resolve) => requestAnimationFrame(resolve));
    }
    return element.scrollTop;
  });
  expect(Math.abs(positionAfterResize - readingPosition)).toBeLessThanOrEqual(1);

  await toggle.tap();
  await expect(text).toHaveAttribute("data-expanded", "false");
  await expect(toggle).toBeInViewport({ ratio: 0.95 });

  // The collapsed row leaves this message a few pixels, the opened one shows it on one line.
  const shortRow = rows.filter({ hasText: SHORT_MESSAGE });
  const shortText = shortRow.getByTestId("queue-entry-text");
  await shortRow.getByTestId("queue-entry-expand").tap();
  await expectCompleteInSingleScroller(panel, shortText);
  expect((await shortText.boundingBox())!.height).toBeLessThan(30);
  await assertNoDocumentHorizontalOverflow(testPage);
});
