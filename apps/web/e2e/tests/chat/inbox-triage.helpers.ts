import { randomUUID } from "node:crypto";
import { expect, type Locator } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { waitForSessionState } from "../../helpers/session";
import { withDatabase } from "../../helpers/interrupted-prompt-recovery";
import { seedInboxPRAttention } from "../../helpers/inbox-pr-attention";

export async function seedFailedInboxTask(
  apiClient: {
    seedTask: (
      workspaceId: string,
      title: string,
      options: { workflow_id: string; workflow_step_id: string },
    ) => Promise<{ task_id: string }>;
    seedTaskSession: (
      taskId: string,
      options: { state: string; completedAt: string; errorMessage: string },
    ) => Promise<unknown>;
    updateTaskState: (taskId: string, state: string) => Promise<unknown>;
  },
  seedData: { workspaceId: string; workflowId: string; startStepId: string },
  title: string,
  reason: string,
): Promise<{ taskId: string }> {
  const { task_id: taskId } = await apiClient.seedTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.seedTaskSession(taskId, {
    state: "FAILED",
    completedAt: new Date().toISOString(),
    errorMessage: reason,
  });
  await apiClient.updateTaskState(taskId, "FAILED");
  return { taskId };
}

export async function seedFinishedInboxUpdate(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: { tmpDir: string },
  title: string,
  finishedAt = new Date().toISOString(),
): Promise<{ taskId: string; sessionId: string; messageId: string }> {
  const { task_id: taskId } = await apiClient.seedTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(taskId, {
    state: "IDLE",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
    completedAt: finishedAt,
  });
  const primarySession = withDatabase(
    backend.tmpDir,
    (db) =>
      db
        .prepare("UPDATE task_sessions SET is_primary = 1 WHERE id = ? AND task_id = ?")
        .run(sessionId, taskId) as { changes?: number },
  );
  if (Number(primarySession.changes) !== 1) {
    throw new Error(`expected to mark seeded update session ${sessionId} primary`);
  }
  const { messageId } = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: `Finished update for ${title}`,
    newTurn: true,
    turnStartedAt: finishedAt,
    turnCompletedAt: finishedAt,
    createdAt: finishedAt,
  });
  return { taskId, sessionId, messageId };
}

export async function seedInboxTriageAllKinds(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: { tmpDir: string },
) {
  const pullRequest = await seedInboxPRAttention(apiClient, seedData);

  const permissionTitle = "Inbox permission request";
  const permissionTask = await apiClient.seedTask(seedData.workspaceId, permissionTitle, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: permissionSessionId } = await apiClient.seedTaskSession(
    permissionTask.task_id,
    {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
      repositoryId: seedData.repositoryId,
    },
  );
  const permissionCreatedAt = new Date(Date.now() - 10 * 60_000).toISOString();
  await apiClient.seedSessionMessage(permissionSessionId, {
    type: "permission_request",
    content: "Run the requested command?",
    metadata: {
      request_id: `inbox-request-${permissionSessionId}`,
      pending_id: `inbox-pending-${permissionSessionId}`,
      tool_call_id: `inbox-tool-${permissionSessionId}`,
      action_type: "command",
      action_details: { command: "git status" },
      status: "pending",
      permission_presentation: "interactive",
      options: [{ option_id: "allow-once", name: "Allow once", kind: "allow_once" }],
    },
    createdAt: permissionCreatedAt,
    newTurn: true,
    turnStartedAt: permissionCreatedAt,
  });

  const recoveryTitle = "Inbox held recovery task";
  const recoveryTask = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    recoveryTitle,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!recoveryTask.session_id) throw new Error("recovery fixture has no active session");
  await waitForSessionState(apiClient, {
    taskId: recoveryTask.id,
    sessionId: recoveryTask.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "recovery fixture turn should finish before its block is seeded",
    timeout: 60_000,
  });
  const recoveryCreatedAt = new Date(Date.now() - 5 * 60_000).toISOString();
  const recoveryBlockId = withDatabase(backend.tmpDir, (db) => {
    const blockId = `inbox-triage-recovery:${randomUUID()}`;
    const inserted = db
      .prepare(
        `INSERT INTO session_recovery_blocks
         (id, session_id, incarnation_id, expected_generation, reason, state,
          consumer_reference, created_at, updated_at)
         SELECT ?, ts.id, g.incarnation_id, g.generation, 'native_state_missing', 'open',
          'native_resume', ?, ?
         FROM task_sessions ts
         JOIN harness_session_generations g
          ON g.session_id = ts.id AND g.incarnation_id = ts.queue_incarnation_id
         WHERE ts.id = ? AND g.generation = (
          SELECT MAX(current.generation)
          FROM harness_session_generations current
          WHERE current.session_id = ts.id AND current.incarnation_id = ts.queue_incarnation_id
         )`,
      )
      .run(blockId, recoveryCreatedAt, recoveryCreatedAt, recoveryTask.session_id) as {
      changes?: number;
    };
    if (Number(inserted.changes) !== 1) {
      throw new Error(
        `expected one current recovery generation for session ${recoveryTask.session_id}, inserted ${Number(inserted.changes)}`,
      );
    }
    return blockId;
  });

  const failedTitle = "Inbox failed task";
  const failed = await seedFailedInboxTask(
    apiClient,
    seedData,
    failedTitle,
    "The combined Inbox failure fixture.",
  );

  const unansweredTitle = "Inbox unanswered question";
  const unansweredTask = await apiClient.seedTask(seedData.workspaceId, unansweredTitle, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: unansweredSessionId } = await apiClient.seedTaskSession(
    unansweredTask.task_id,
    { state: "WAITING_FOR_INPUT" },
  );
  const unansweredPendingId = `inbox-unanswered-${randomUUID()}`;
  const unansweredTurnStartedAt = new Date(Date.now() - 4 * 60_000).toISOString();
  const laterTurnStartedAt = new Date(Date.now() - 2 * 60_000).toISOString();
  await apiClient.seedSessionMessage(unansweredSessionId, {
    type: "clarification_request",
    newTurn: true,
    turnStartedAt: unansweredTurnStartedAt,
    turnCompletedAt: unansweredTurnStartedAt,
    createdAt: unansweredTurnStartedAt,
    metadata: {
      pending_id: unansweredPendingId,
      session_id: unansweredSessionId,
      question_id: `inbox-question-${unansweredPendingId}`,
      question_index: 0,
      question_total: 1,
      status: "pending",
      question: {
        id: `inbox-question-${unansweredPendingId}`,
        title: "Which option should the task use?",
        prompt: "Choose an option for the next turn.",
        options: [{ option_id: "first", label: "The first option", description: "" }],
      },
    },
  });
  await apiClient.seedSessionMessage(unansweredSessionId, {
    type: "message",
    content: "Starting a later turn without answering the earlier question.",
    newTurn: true,
    turnStartedAt: laterTurnStartedAt,
    createdAt: laterTurnStartedAt,
  });

  const questionTitle = "Inbox active clarification";
  const question = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    questionTitle,
    seedData.agentProfileId,
    {
      description: "/e2e:clarification",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!question.session_id) throw new Error("question fixture has no active session");
  await waitForSessionState(apiClient, {
    taskId: question.id,
    sessionId: question.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "question fixture should be waiting before the Inbox opens",
    timeout: 60_000,
  });

  return {
    taskIds: {
      question: question.id,
      permission: permissionTask.task_id,
      recovery: recoveryTask.id,
      failed: failed.taskId,
      unanswered: unansweredTask.task_id,
      pull_request: pullRequest.id,
    },
    titles: {
      question: questionTitle,
      permission: permissionTitle,
      recovery: recoveryTitle,
      failed: failedTitle,
      unanswered: unansweredTitle,
    },
    recoveryBlockId,
  };
}

/**
 * Checks the row geometry contract on a phone: text keeps the row's width, and
 * one main action is visible while the others stay in the menu.
 */
export async function expectPhoneInboxRowLayout(list: Locator): Promise<void> {
  const rows = await list.locator("[data-kind]").evaluateAll((elements) =>
    elements.map((row) => {
      const visible = (element: Element) => element.getClientRects().length > 0;
      const width = (element: Element | null) => element?.getBoundingClientRect().width ?? 0;
      return {
        kind: row.getAttribute("data-kind") ?? "",
        textShare:
          width(row.querySelector('[data-testid="inbox-row-text"]')) / Math.max(1, width(row)),
        quickAnswers: [...row.querySelectorAll('[data-testid="inbox-quick-answer"]')].filter(
          visible,
        ).length,
        mainActions: [
          ...row.querySelectorAll('[data-testid="inbox-row-main-actions"] :is(a, button)'),
        ].filter(visible).length,
      };
    }),
  );
  expect(rows.length).toBeGreaterThan(0);
  for (const row of rows) {
    expect(row.textShare, `${row.kind} text width`).toBeGreaterThan(0.7);
    expect(row.mainActions, `${row.kind} visible actions`).toBe(row.quickAnswers > 0 ? 0 : 1);
  }
}
