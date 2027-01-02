import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { SessionPage } from "../../pages/session-page";

const FIRST_QUESTION = "Which database should the migration use?";
const SECOND_QUESTION = "What should happen to the existing data?";
const WAITING_QUESTION = "Who should own the follow-up?";
const SECOND_ANSWER = "Keep the current migration plan.";

type RetainedFixture = { taskId: string; sessionId: string; firstTurnId: string };

export async function seedRetainedClarification(
  api: ApiClient,
  seed: SeedData,
  title: string,
): Promise<RetainedFixture> {
  const task = await api.createTask(seed.workspaceId, title, {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
  });
  const { session_id: sessionId } = await api.seedTaskSession(task.id, { state: "RUNNING" });
  const turnStartedAt = new Date(Date.now() - 30_000).toISOString();
  const first = await api.seedSessionMessage(sessionId, {
    type: "clarification_request",
    newTurn: true,
    turnStartedAt,
    metadata: {
      pending_id: "pending-retained-answer",
      session_id: sessionId,
      question_id: "retained-database",
      question_index: 0,
      question_total: 2,
      status: "pending",
      agent_disconnected: true,
      question: {
        id: "retained-database",
        title: "Database choice",
        prompt: FIRST_QUESTION,
        options: [
          { option_id: "retained-postgres", label: "PostgreSQL", description: "" },
          { option_id: "retained-sqlite", label: "SQLite", description: "" },
        ],
      },
    },
  });
  if (!first.turnId) throw new Error("retained question must belong to a turn");
  await api.seedSessionMessage(sessionId, {
    type: "clarification_request",
    metadata: {
      pending_id: "pending-retained-answer",
      session_id: sessionId,
      question_id: "retained-data-policy",
      question_index: 1,
      question_total: 2,
      status: "pending",
      agent_disconnected: true,
      question: {
        id: "retained-data-policy",
        title: "Data policy",
        prompt: SECOND_QUESTION,
        options: [],
      },
    },
  });
  return { taskId: task.id, sessionId, firstTurnId: first.turnId };
}

export async function addNewQuestionTurn(api: ApiClient, sessionId: string): Promise<void> {
  const turnStartedAt = new Date().toISOString();
  await api.seedSessionMessage(sessionId, {
    type: "clarification_request",
    newTurn: true,
    turnStartedAt,
    metadata: {
      pending_id: "pending-follow-up-question",
      session_id: sessionId,
      question_id: "follow-up-owner",
      question_index: 0,
      question_total: 1,
      status: "pending",
      agent_disconnected: true,
      question: {
        id: "follow-up-owner",
        title: "Follow-up owner",
        prompt: WAITING_QUESTION,
        options: [
          { option_id: "follow-up-platform", label: "Platform team", description: "" },
          { option_id: "follow-up-application", label: "Application team", description: "" },
        ],
      },
    },
  });
}

export async function exerciseRetainedAnswer(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  capture: PrAssetCapture,
  phone: boolean,
): Promise<void> {
  const title = `Retained clarification ${phone ? "phone" : "desktop"} ${Date.now()}`;
  const fixture = await seedRetainedClarification(api, seed, title);
  const userMessagesBefore = (await api.listSessionMessages(fixture.sessionId)).messages.filter(
    (message) => message.author_type === "user",
  );

  await page.goto(`/t/${fixture.taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const overlay = session.clarificationOverlay();
  await expect(overlay).toBeVisible();
  await expect(overlay).toContainText(FIRST_QUESTION);
  await overlay.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" }).click();
  await expect(overlay).toContainText(SECOND_QUESTION);
  await overlay.getByTestId("clarification-input").fill(SECOND_ANSWER);

  const answerInput = overlay.getByTestId("clarification-input");
  await expect(answerInput).toBeFocused();
  await api.seedSessionMessage(fixture.sessionId, {
    type: "message",
    newTurn: true,
    turnStartedAt: new Date(Date.now() - 1_000).toISOString(),
    content: "Thanks. I will check the header handling first.",
  });
  await expect(overlay.getByTestId("clarification-deferred-notice")).toBeVisible();
  await expect(overlay.getByTestId("clarification-waiting-notice")).toBeHidden();
  await expect(answerInput).toBeFocused();
  await expect(answerInput).toHaveValue(SECOND_ANSWER);
  await capture.screenshot(`retained-answer-moved-on-${phone ? "phone" : "desktop"}`, {
    caption: phone
      ? "Phone task chat keeps a started answer after the agent moves on"
      : "Task chat keeps a started answer after the agent moves on",
  });

  await addNewQuestionTurn(api, fixture.sessionId);
  const retainedOverlay = session.clarificationOverlay().filter({ hasText: SECOND_QUESTION });
  await expect(retainedOverlay).toContainText("Another question is waiting.");
  await expect(retainedOverlay).toContainText(SECOND_QUESTION);
  await expect(retainedOverlay.getByTestId("clarification-deferred-notice")).toBeVisible();
  const retainedInput = retainedOverlay.getByTestId("clarification-input");
  await expect(retainedInput).toHaveValue(SECOND_ANSWER);
  await expect(retainedInput).toBeFocused();
  await retainedInput.fill("");
  await expect(retainedOverlay).toBeVisible();
  await retainedInput.fill(SECOND_ANSWER);
  if (phone) await assertNoDocumentHorizontalOverflow(page);
  await capture.screenshot(`retained-answer-${phone ? "phone" : "desktop"}`, {
    caption: phone
      ? "Phone task chat keeps a started clarification answer while another waits"
      : "Task chat keeps a started clarification answer while another waits",
  });

  await retainedOverlay.getByTestId("clarification-late-close").click();
  await expect(retainedOverlay).toBeHidden();
  await expect(session.clarificationOverlay().filter({ hasText: WAITING_QUESTION })).toBeVisible();
  const userMessagesAfterClose = (await api.listSessionMessages(fixture.sessionId)).messages.filter(
    (message) => message.author_type === "user",
  );
  expect(userMessagesAfterClose).toHaveLength(userMessagesBefore.length);

  const historicalQuestion = page
    .getByTestId("clarification-request-message")
    .filter({ hasText: FIRST_QUESTION })
    .first();
  await historicalQuestion.getByTestId("clarification-answer-as-new-message").click();
  const restored = historicalQuestion.getByTestId("clarification-overlay");
  await expect(restored).toBeVisible();
  await expect(restored.getByTestId("clarification-input")).toHaveValue(SECOND_ANSWER);
  await restored.getByTestId("clarification-prev").click();
  await expect(
    restored.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" }),
  ).toHaveAttribute("data-selected", "true");
  await restored.getByTestId("clarification-next").click();
  await restored.scrollIntoViewIfNeeded();
  await capture.screenshot(`retained-answer-transcript-restored-${phone ? "phone" : "desktop"}`, {
    caption: phone
      ? "Phone transcript restores the started clarification answer"
      : "Transcript restores the started clarification answer",
  });

  await restored.getByTestId("clarification-late-submit").click();
  await expect(restored.getByTestId("clarification-late-success")).toBeVisible({ timeout: 30_000 });
  await expect
    .poll(async () => {
      const identity = await api.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
      return (await api.getQueueStatus(identity)).count;
    })
    .toBe(1);
  const queueIdentity = await api.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
  const queued = await api.getQueueStatus(queueIdentity);
  expect(queued.entries).toHaveLength(1);
  expect(queued.entries[0].content).toContain("PostgreSQL");
  expect(queued.entries[0].content).toContain(SECOND_ANSWER);
  await expect(session.clarificationOverlay().filter({ hasText: WAITING_QUESTION })).toBeVisible();
  await expect(
    session
      .clarificationOverlay()
      .getByTestId("clarification-option")
      .filter({ hasText: "Platform team" }),
  ).not.toHaveAttribute("data-selected", "true");
}
