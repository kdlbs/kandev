import { test, expect } from "../../fixtures/test-base";
import { runAxeScan, summarizeAxeViolations } from "../../helpers/axe";
import { KanbanPage } from "../../pages/kanban-page";
import {
  LATEST_MESSAGE_ENV,
  expectLatestMessage,
  latestMessageStrip,
  seedFinishedTurn,
  seedOpenQuestion,
  seedWorkingTurn,
  stopAgentTask,
} from "../../helpers/card-latest-message";

const DESCRIPTION = "Nobody has started this one yet";

test.describe.serial("Task card: latest agent message", () => {
  test.describe.configure({ retries: 0 });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1 AC-TASKS-CARD-LATEST-MESSAGE-001.5
  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.6
  test("appears on existing tasks when the toggle is turned on", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(150_000);
    const task = await seedFinishedTurn(
      apiClient,
      seedData,
      "Update the guide",
      "The guide is **ready**. See `docs/guide.md`.",
    );
    const kanban = new KanbanPage(testPage);
    const card = kanban.taskCard(task.taskId);

    await kanban.goto();
    await expect(card).toBeVisible({ timeout: 20_000 });
    await expect(latestMessageStrip(card).strip).toHaveCount(0);
    const before = await apiClient.getTask(task.taskId);
    expect(JSON.stringify(before)).not.toContain("latest_message");

    await backend.restart(LATEST_MESSAGE_ENV);
    await kanban.goto();
    await expectLatestMessage(card, {
      status: "Waiting for you",
      text: "The guide is ready. See docs/guide.md.",
    });
  });

  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.2 AC-TASKS-CARD-LATEST-MESSAGE-001.3
  // @covers AC-TASKS-CARD-LATEST-MESSAGE-001.4 AC-TASKS-CARD-LATEST-MESSAGE-001.7
  test("says who has to act and follows the conversation without a reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await backend.restart(LATEST_MESSAGE_ENV);
    const [finished, question, working, untouched] = await Promise.all([
      seedFinishedTurn(
        apiClient,
        seedData,
        "Update the guide",
        "The guide is ready. I also fixed two broken links in the setup chapter and added a short example for the new option.",
      ),
      seedOpenQuestion(
        apiClient,
        seedData,
        "Fix the payment outage",
        "The fix needs a short restart. Should I do it now or tonight?",
      ),
      seedWorkingTurn(
        apiClient,
        seedData,
        "Speed up the search",
        "The slow part is the sort. I am moving it into the index now.",
      ),
      apiClient.createTask(seedData.workspaceId, "Rename a label", {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        description: DESCRIPTION,
      }),
    ]);
    const kanban = new KanbanPage(testPage);

    try {
      await kanban.goto();
      const finishedCard = kanban.taskCard(finished.taskId);
      await expectLatestMessage(finishedCard, {
        status: "Waiting for you",
        text: "The guide is ready. I also fixed two broken links in the setup chapter and added a short example for the new option.",
      });
      await expectLatestMessage(kanban.taskCard(question.taskId), {
        status: "Question for you",
        text: "The fix needs a short restart. Should I do it now or tonight?",
      });
      await expectLatestMessage(kanban.taskCard(working.taskId), {
        status: "Working",
        text: "The slow part is the sort. I am moving it into the index now.",
      });
      const untouchedCard = kanban.taskCard(untouched.id);
      await expect(latestMessageStrip(untouchedCard).strip).toHaveCount(0);
      await expect(untouchedCard).toContainText(DESCRIPTION);

      // The strip fills the card's width and ends with the card.
      const [cardBox, stripBox] = await Promise.all([
        finishedCard.boundingBox(),
        latestMessageStrip(finishedCard).strip.boundingBox(),
      ]);
      expect(cardBox!.y + cardBox!.height - (stripBox!.y + stripBox!.height)).toBeLessThan(2);
      expect(cardBox!.width - stripBox!.width).toBeLessThan(4);
      for (const colorScheme of ["light", "dark"] as const) {
        await testPage.emulateMedia({ colorScheme });
        await expect(testPage.locator("html")).toHaveCSS("color-scheme", colorScheme);
        const scan = await runAxeScan(testPage, {
          include: '[data-testid="task-card-latest-message"]',
        });
        expect(scan.violations, summarizeAxeViolations(scan)).toEqual([]);
        await prCapture.screenshot(`card-latest-message-board-${colorScheme}`, {
          caption: `Board with the toggle on, ${colorScheme} theme. The task without an agent keeps today's card`,
        });
      }

      const { messageId } = await apiClient.seedSessionMessage(finished.sessionId, {
        type: "message",
        content: "One more thing: the old page redirects now.",
      });
      await expectLatestMessage(finishedCard, {
        status: "Waiting for you",
        text: "One more thing: the old page redirects now.",
      });
      await apiClient.updateSessionMessage(messageId, "The old page redirects to the new one.");
      await expectLatestMessage(finishedCard, {
        status: "Waiting for you",
        text: "The old page redirects to the new one.",
      });
      await apiClient.seedSessionMessage(finished.sessionId, {
        type: "tool_call",
        content: "not something the agent said to the user",
      });
      await apiClient.deleteSessionMessage(messageId);
      await expect(latestMessageStrip(finishedCard).text).toContainText("The guide is ready.");
    } finally {
      await Promise.all([question, working].map((task) => stopAgentTask(apiClient, task)));
    }
  });
});
