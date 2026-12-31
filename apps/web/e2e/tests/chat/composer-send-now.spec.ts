import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { registerSeparateQueueRows } from "../../helpers/message-queue-settings";
import {
  expectDeliveredAttachment,
  expectOnlyQueued,
  expectQueuedAfter,
  expectSentNow,
  openBusyComposer,
  refuseSendNow,
  SEND_NOW_KEYS,
  sendAndAwait,
} from "./composer-send-now-helpers";

registerSeparateQueueRows(test);

test.describe("Send now from the composer", () => {
  test.describe.configure({ retries: 0, timeout: 150_000 });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.1
  // @covers AC-UI-COMPOSER-SEND-NOW-001.2
  // @covers AC-UI-COMPOSER-SEND-NOW-001.3
  test("hovering offers both choices while a click still queues", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const composer = await openBusyComposer(testPage, apiClient, seedData, "Composer Send now");
    const { chat, editor, send, menu } = composer;
    await expect(send).toBeHidden();

    await composer.writeDraft("run the slow tests afterwards");
    await send.hover();
    await expect(menu).toBeVisible();
    await expect(menu).toContainText("Add to queue");
    await expect(menu).toContainText("Stops the agent and starts again with this message.");
    await expect(menu).toContainText("Ctrl");
    await expect(testPage.getByRole("tooltip")).toHaveCount(0);
    await expect(editor).toBeFocused();
    await prCapture.screenshot("send-options-desktop", {
      caption: "The send button's menu while the agent works",
      locator: chat,
    });
    await sendAndAwait(composer.ws, "message.queue.add", () => send.click());
    await expectOnlyQueued(chat, "run the slow tests afterwards");
    await expect(menu).toBeHidden();
    await expect(editor).toHaveText("");
    // The composer is locked while it sends. It takes keys again once it has the focus back.
    await expect(editor).toBeFocused();

    // The pointer still rests where the click was. Typing brings the button back under it.
    await testPage.keyboard.type("wrong branch, change course");
    await expect(send).toBeVisible();
    await dwell(
      testPage,
      400,
      "negative-assertion",
      "the menu must not open over the draft while typing",
    );
    await expect(menu).toBeHidden();

    await composer.attachImage();
    await send.hover();
    await sendAndAwait(composer.ws, "message.queue.send_now", () =>
      testPage.getByTestId("send-option-now").click(),
    );

    await expectSentNow(chat, "wrong branch, change course");
    await expect(editor).toHaveText("");
    await expect(editor).toBeFocused();
    await expectDeliveredAttachment(apiClient, composer.sessionId, "wrong branch, change course");
    await expectQueuedAfter(
      composer.session,
      "wrong branch, change course",
      "run the slow tests afterwards",
    );
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.2
  test("in a narrow window the menu stays clear of the send button", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 600, height: 800 });
    const composer = await openBusyComposer(testPage, apiClient, seedData, "Send now narrow");
    const { chat, send, menu } = composer;

    await composer.writeDraft("click where the menu opened");
    await send.hover();
    await expect(menu).toBeVisible();
    await expect
      .poll(async () => {
        const menuBox = (await menu.boundingBox())!;
        const buttonBox = (await send.boundingBox())!;
        return menuBox.y + menuBox.height <= buttonBox.y;
      })
      .toBe(true);
    await sendAndAwait(composer.ws, "message.queue.add", () => send.click());
    await expectOnlyQueued(chat, "click where the menu opened");
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.4
  // @covers AC-UI-COMPOSER-SEND-NOW-001.6
  for (const submitKey of ["cmd_enter", "enter"] as const) {
    test(`the shortcut works with the ${submitKey} submit key, busy and idle`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      await apiClient.rawRequest("PATCH", "/api/v1/user/settings", { chat_submit_key: submitKey });
      const composer = await openBusyComposer(testPage, apiClient, seedData, "Send now shortcut");
      const { chat, editor } = composer;

      await composer.writeDraft("stop and read this first");
      await sendAndAwait(composer.ws, "message.queue.send_now", () =>
        editor.press(SEND_NOW_KEYS),
      );
      await expectSentNow(chat, "stop and read this first");
      await expect(composer.chip).toBeHidden();
      await expect(editor).toBeFocused();

      await composer.session.waitForChatIdle({ timeout: 45_000, requireEditable: true });
      await testPage.keyboard.type("an ordinary follow-up");
      await sendAndAwait(composer.ws, "message.add", () => editor.press(SEND_NOW_KEYS));
      await expectSentNow(chat, "an ordinary follow-up");
      await expect(editor).toHaveText("");
    });
  }

  // @covers AC-UI-COMPOSER-SEND-NOW-001.1
  test("the menu works with the keyboard alone", async ({ testPage, apiClient, seedData }) => {
    const composer = await openBusyComposer(testPage, apiClient, seedData, "Send now keyboard");
    const { chat, send, menu } = composer;
    await composer.writeDraft("sent with the arrow keys");

    await send.focus();
    await testPage.keyboard.press("ArrowUp");
    await expect(menu).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    await expect(send).toBeFocused();

    await testPage.keyboard.press("ArrowUp");
    await testPage.keyboard.press("ArrowDown");
    await testPage.keyboard.press("ArrowDown");
    await expect(testPage.getByTestId("send-option-now")).toBeFocused();
    await sendAndAwait(composer.ws, "message.queue.send_now", () =>
      testPage.keyboard.press("Enter"),
    );
    await expectSentNow(chat, "sent with the arrow keys");
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.5
  test("a refused replacement leaves the message in the queue and says so", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await refuseSendNow(testPage);
    const composer = await openBusyComposer(testPage, apiClient, seedData, "Send now refused");
    const { chat, editor } = composer;

    await composer.writeDraft("keep this message");
    await sendAndAwait(composer.ws, "message.queue.add", () => editor.press(SEND_NOW_KEYS));

    await expect(
      testPage.getByText("Not sent now. The message is still in the queue."),
    ).toBeVisible();
    await expectOnlyQueued(chat, "keep this message");
    await expect(editor).toHaveText("");
    await expect(composer.session.agentStatus()).toBeVisible();
    await composer.chip.click();
    await expect(chat.getByTestId("queue-entry")).toContainText("keep this message");
  });
});
