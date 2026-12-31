import { test, expect } from "../../fixtures/test-base";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import {
  LATEST_MESSAGE_ENV,
  expectLatestMessage,
  latestMessageStrip,
  seedFinishedTurn,
  seedOpenQuestion,
  stopAgentTask,
} from "../../helpers/card-latest-message";

test.describe.serial("Phone task card: latest agent message", () => {
  test.describe.configure({ retries: 0 });

  test.beforeAll(async ({ backend }) => {
    await backend.restart(LATEST_MESSAGE_ENV);
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.8
  test("shows the strip inside the card and still opens the task with a tap", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const longWord = `https://example.com/${"path-without-a-break-".repeat(4)}`;
    const finished = await seedFinishedTurn(
      apiClient,
      seedData,
      "Update the guide",
      `The guide is ready: ${longWord}`,
    );
    const question = await seedOpenQuestion(
      apiClient,
      seedData,
      "Fix the payment outage",
      "The fix needs a short restart. Should I do it now or tonight?",
    );
    const mobile = new MobileKanbanPage(testPage);

    try {
      await mobile.goto();
      const card = mobile.taskCard(question.taskId);
      await expectLatestMessage(card, {
        status: "Question for you",
        text: "The fix needs a short restart. Should I do it now or tonight?",
      });
      const finishedCard = mobile.taskCard(finished.taskId);
      await expect(latestMessageStrip(finishedCard).status).toHaveText("Waiting for you");
      const { strip, text } = latestMessageStrip(finishedCard);
      const [cardBox, stripBox, textBox] = await Promise.all([
        finishedCard.boundingBox(),
        strip.boundingBox(),
        text.boundingBox(),
      ]);
      expect(stripBox!.x + stripBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width);
      expect(textBox!.x + textBox!.width).toBeLessThanOrEqual(stripBox!.x + stripBox!.width);
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
      await prCapture.screenshot("card-latest-message-phone", {
        caption: "The same strip on the phone board",
      });

      await latestMessageStrip(card).text.tap();
      await expect(testPage).toHaveURL(new RegExp(`/t/${question.taskId}`));
    } finally {
      await stopAgentTask(apiClient, question);
    }
  });
});
