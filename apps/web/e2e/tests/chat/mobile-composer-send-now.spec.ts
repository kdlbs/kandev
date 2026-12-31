import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { registerSeparateQueueRows } from "../../helpers/message-queue-settings";
import {
  expectOnlyQueued,
  expectSentNow,
  holdFinger,
  openBusyComposer,
  sendAndAwait,
} from "./composer-send-now-helpers";

registerSeparateQueueRows(test);

// @covers AC-UI-COMPOSER-SEND-NOW-001.1
// @covers AC-UI-COMPOSER-SEND-NOW-001.2
// @covers AC-UI-COMPOSER-SEND-NOW-001.8
test("mobile: holding the send button offers Send now while a tap still queues", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(150_000);
  const composer = await openBusyComposer(testPage, apiClient, seedData, "Phone Send now");
  const { chat, editor, send, menu } = composer;

  await composer.writeDraft("run the slow tests afterwards");
  await sendAndAwait(composer.ws, "message.queue.add", () => send.tap());
  await expectOnlyQueued(chat, "run the slow tests afterwards");
  await expect(menu).toBeHidden();

  await composer.writeDraft("wrong branch, change course");
  const release = await holdFinger(testPage, send);
  await expect(menu).toBeVisible();
  await release();
  await expect(menu).toBeVisible();
  await expect(editor).toHaveText("wrong branch, change course");

  const viewport = testPage.viewportSize()!;
  for (const option of ["send-option-default", "send-option-now"]) {
    const box = (await testPage.getByTestId(option).boundingBox())!;
    expect(Math.round(box.height)).toBeGreaterThanOrEqual(44);
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
  }
  await assertNoDocumentHorizontalOverflow(testPage);
  await prCapture.screenshot("send-options-phone", {
    caption: "The same choices after holding the send button on a phone",
    fullPage: false,
  });

  await sendAndAwait(composer.ws, "message.queue.send_now", () =>
    testPage.getByTestId("send-option-now").tap(),
  );
  await expectSentNow(chat, "wrong branch, change course");
  await expect(editor).toHaveText("");
  await expect(composer.chip).toContainText("1 queued");
});
