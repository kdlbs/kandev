import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import {
  expectCompleteInSingleScroller,
  openQueueWithLongMessage,
} from "./queued-message-full-read.helpers";

// @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11
// @covers AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12
test("reads a long queued message to its end with the wheel and the keyboard", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { panel, row, text, toggle, lastLine } = await openQueueWithLongMessage(
    testPage,
    apiClient,
    seedData,
  );
  const collapsedHeight = (await row.boundingBox())!.height;
  await row.hover();
  await toggle.click();
  await expectCompleteInSingleScroller(panel, text);
  await expect(lastLine).not.toBeInViewport();

  await text.hover();
  await expect(async () => {
    await testPage.mouse.wheel(0, 200);
    await expect(lastLine).toBeInViewport({ timeout: 200 });
  }).toPass();
  await expect(toggle).toBeInViewport({ ratio: 1 });
  await prCapture.screenshot("queued-message-end-desktop", {
    caption: "Desktop: the end of an opened queued message, with its actions still in view",
  });

  // The arrow keeps the focus, so the reading keys scroll the list.
  await testPage.keyboard.press("Home");
  await expect(lastLine).not.toBeInViewport();
  await expect(async () => {
    await testPage.keyboard.press("PageDown");
    await expect(lastLine).toBeInViewport({ timeout: 200 });
  }).toPass();

  await testPage.keyboard.press("Enter");
  await expect(text).toHaveAttribute("data-expanded", "false");
  await expect(row).toBeInViewport({ ratio: 1 });
  expect((await row.boundingBox())!.height).toBeCloseTo(collapsedHeight, 0);
});
