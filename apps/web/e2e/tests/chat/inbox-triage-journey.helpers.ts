import { randomUUID } from "node:crypto";
import { expect, type Locator, type Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import {
  refreshAndWaitForInboxPRAttention,
  seedInboxPRAttention,
} from "../../helpers/inbox-pr-attention";
import { withDatabase } from "../../helpers/interrupted-prompt-recovery";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { seedFailedInboxTask, seedFinishedInboxUpdate } from "./inbox-triage.helpers";
import { seedLivePermissionTask, seedUnansweredQuestion } from "./inbox-triage-answers.helpers";

export async function seedInboxTriageJourney(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: { tmpDir: string },
) {
  const pullRequest = await seedInboxPRAttention(apiClient, seedData, {
    prOverrides: {
      21: { base_sha: "journey-base-21", mergeable_state: "dirty", requested_reviewers: [] },
      22: { requested_reviewers: [] },
    },
    beforeRefresh: async ({ api, owner, repo }) => {
      await api.mockGitHubSeedPRFeedback({
        owner,
        repo,
        pr_number: 22,
        checks: [{ name: "ci", status: "completed", conclusion: "failure" }],
      });
    },
  });
  if (!pullRequest.session_id) throw new Error("journey pull request has no task session");

  const permissionTitle = "Inbox journey permission";
  const permission = await seedLivePermissionTask(
    apiClient,
    seedData,
    permissionTitle,
    "/e2e:permission-flow",
  );

  const recoveryTitle = "Inbox journey recovery";
  const recovery = await apiClient.createTaskWithAgent(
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
  if (!recovery.session_id) throw new Error("journey recovery has no session");
  await waitForSessionState(apiClient, {
    taskId: recovery.id,
    sessionId: recovery.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "journey recovery session should finish before its block is seeded",
    timeout: 60_000,
  });
  const recoveryBlockId = withDatabase(backend.tmpDir, (db) => {
    const blockId = `inbox-journey-recovery:${randomUUID()}`;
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
      .run(blockId, new Date().toISOString(), new Date().toISOString(), recovery.session_id) as {
      changes?: number;
    };
    if (Number(inserted.changes) !== 1) {
      throw new Error(`expected a current recovery generation for ${recovery.session_id}`);
    }
    return blockId;
  });

  const failed = await seedFailedInboxTask(
    apiClient,
    seedData,
    "Inbox journey failed task",
    "The integrated Inbox failure fixture.",
  );
  const unanswered = await seedUnansweredQuestion(
    apiClient,
    seedData,
    "Inbox journey unanswered question",
  );

  const questionTitle = "Inbox journey active question";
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
  if (!question.session_id) throw new Error("journey question has no session");
  await waitForSessionState(apiClient, {
    taskId: question.id,
    sessionId: question.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "journey question should wait for its answer",
    timeout: 60_000,
  });

  const update = await seedFinishedInboxUpdate(
    apiClient,
    seedData,
    backend,
    "Inbox journey finished update",
  );
  return {
    taskIds: {
      pullRequest: pullRequest.id,
      permission: permission.taskId,
      recovery: recovery.id,
      failed: failed.taskId,
      unanswered: unanswered.taskId,
      question: question.id,
    },
    pendingIds: {
      unanswered: unanswered.pendingId,
    },
    titles: {
      permission: permissionTitle,
      recovery: recoveryTitle,
      failed: "Inbox journey failed task",
      unanswered: "Inbox journey unanswered question",
      question: questionTitle,
      update: "Inbox journey finished update",
    },
    sessions: {
      pullRequest: pullRequest.session_id,
      permission: permission.sessionId,
      recovery: recovery.session_id,
      unansweredTarget: unanswered.targetSessionId,
      question: question.session_id,
    },
    recoveryBlockId,
    update,
    prFixtures: pullRequest.prFixtures,
  };
}

export async function activateInboxControl(locator: Locator, touch: boolean) {
  if (touch) await locator.tap();
  else await locator.click();
}

async function openPhoneInboxLink(page: Page) {
  await activateInboxControl(page.getByTestId("app-nav-trigger"), true);
  const menu = page.getByTestId("app-nav-sheet");
  await expect(menu).toBeVisible();
  const inboxLink = menu.locator('a[href="/needs-you-inbox"]');
  await expect(inboxLink).toBeVisible();
  return { menu, inboxLink };
}

async function expectPhoneInboxCount(page: Page, expected: string | null) {
  const { menu, inboxLink } = await openPhoneInboxLink(page);
  if (expected === null) await expect(inboxLink).not.toContainText(/\d/);
  else await expect(inboxLink.getByText(expected, { exact: true })).toBeVisible();
  await activateInboxControl(menu.getByRole("button", { name: "Close", exact: true }), true);
  await expect(menu).toBeHidden();
}

export async function snoozeJourneyRow(page: Page, row: Locator, touch: boolean) {
  await activateInboxControl(row.getByTestId("inbox-row-actions"), touch);
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  const snooze = menu.getByRole("menuitem", { name: "Snooze", exact: true });
  if (touch) await snooze.tap();
  else {
    await snooze.hover();
  }
  const oneHour = page.getByRole("menuitem", { name: "1 hour", exact: true });
  await expect(oneHour).toBeVisible();
  await activateInboxControl(oneHour, touch);
  await expect(page.getByRole("menu")).toHaveCount(0);
}

export async function expireJourneySnooze(backend: { tmpDir: string }, taskId: string) {
  const update = withDatabase(
    backend.tmpDir,
    (db) =>
      db
        .prepare(
          `UPDATE inbox_item_sidecar SET snooze_until = ?
         WHERE item_kind = 'failed' AND item_key = ? AND state = 'snoozed'`,
        )
        .run(new Date(Date.now() - 60_000).toISOString(), taskId) as { changes?: number },
  );
  if (Number(update.changes) !== 1) throw new Error(`failed to expire snooze for task ${taskId}`);
}

export async function resolveJourneyRecovery(
  apiClient: ApiClient,
  backend: { tmpDir: string },
  fixture: { taskId: string; sessionId: string; blockId: string },
) {
  const resolvedAt = new Date().toISOString();
  const update = withDatabase(
    backend.tmpDir,
    (db) =>
      db
        .prepare(
          `UPDATE session_recovery_blocks
         SET state = 'resolved', authorized_action = 'resume', updated_at = ?, resolved_at = ?
         WHERE id = ? AND state = 'open'`,
        )
        .run(resolvedAt, resolvedAt, fixture.blockId) as { changes?: number },
  );
  if (Number(update.changes) !== 1) throw new Error(`failed to resolve block ${fixture.blockId}`);
  await apiClient.seedTaskSession(fixture.taskId, {
    sessionId: fixture.sessionId,
    state: "IDLE",
  });
}

export async function answerJourneyUnanswered(page: Page, row: Locator, touch: boolean) {
  await activateInboxControl(row.getByTestId("inbox-unanswered-answer"), touch);
  await expect(row.getByTestId("clarification-overlay")).toBeVisible();
  await activateInboxControl(row.getByTestId("inbox-unanswered-target"), touch);
  await activateInboxControl(
    page.getByRole("option", { name: "Current task session", exact: true }),
    touch,
  );
  await activateInboxControl(
    page.getByTestId("clarification-option").filter({ hasText: "Staging" }),
    touch,
  );
  await activateInboxControl(page.getByTestId("clarification-late-submit"), touch);
}

export async function expectJourneyCount(
  page: Page,
  secondPage: Page,
  count: number,
  incomplete = false,
  touch = false,
) {
  const expectedText = `${count}${incomplete ? " !" : ""}`;
  const badge = page.getByTestId("inbox-tab-needs-you-badge");
  const rows = page.getByTestId("inbox-item-list").locator("[data-kind]");
  const sidebar = page.getByTestId("sidebar-needs-you-inbox");
  const secondSidebar = secondPage.getByTestId("sidebar-needs-you-inbox");
  if (count === 0) {
    await expect(badge).toHaveCount(0);
    await expect(rows).toHaveCount(0);
    await expect(sidebar).not.toContainText(/\d/);
  } else {
    await expect(badge).toHaveText(expectedText);
    await expect(rows).toHaveCount(count);
    if (!touch) await expect(sidebar.getByText(expectedText, { exact: true })).toHaveCount(1);
  }
  await Promise.all([page.clock.fastForward(60_001), secondPage.clock.fastForward(60_001)]);
  if (count === 0) {
    if (touch) await expectPhoneInboxCount(secondPage, null);
    else await expect(secondSidebar).not.toContainText(/\d/);
  } else {
    if (touch) await expectPhoneInboxCount(secondPage, expectedText);
    else await expect(secondSidebar.getByText(expectedText, { exact: true })).toHaveCount(1);
  }
}

type JourneyFixture = Awaited<ReturnType<typeof seedInboxTriageJourney>>;

export async function runInboxTriageJourney(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: { baseUrl: string; tmpDir: string };
  prCapture: PrAssetCapture;
  touch: boolean;
}) {
  const { page, apiClient, seedData, backend, prCapture, touch } = options;
  const fixture = await seedInboxTriageJourney(apiClient, seedData, backend);
  const secondPage = await page.context().newPage();
  await page.clock.install({ time: new Date() });
  await secondPage.clock.install({ time: new Date() });
  let secondPageLoadCount = 0;
  secondPage.on("load", () => {
    secondPageLoadCount += 1;
  });

  try {
    await Promise.all([
      page.goto("/"),
      secondPage.goto(`${backend.baseUrl}/t/${fixture.taskIds.question}`),
    ]);
    await page.bringToFront();
    if (touch) {
      const { inboxLink } = await openPhoneInboxLink(page);
      await expect(inboxLink).toContainText("6 !");
      await activateInboxControl(inboxLink, true);
    } else {
      await expect(
        page.getByTestId("sidebar-needs-you-inbox").getByText("6 !", { exact: true }),
      ).toHaveCount(1, { timeout: 30_000 });
      await expect(
        secondPage.getByTestId("sidebar-needs-you-inbox").getByText("6 !", { exact: true }),
      ).toHaveCount(1, { timeout: 30_000 });
      await activateInboxControl(page.getByTestId("sidebar-needs-you-inbox"), false);
    }
    const list = page.getByTestId("inbox-item-list");
    await expect(list.locator("[data-kind]")).toHaveCount(6, { timeout: 30_000 });
    await expectJourneyCount(page, secondPage, 6, true, touch);
    await prCapture.screenshot(
      touch ? "phone-inbox-triage-journey" : "desktop-inbox-triage-journey",
      { caption: `${touch ? "Phone" : "Desktop"} Inbox journey begins with all six source types` },
    );

    await answerActiveJourneyQuestion(page, apiClient, fixture, touch, list);
    await expectJourneyCount(page, secondPage, 5, true, touch);

    await allowJourneyPermission(apiClient, fixture, touch, list);
    await expectJourneyCount(page, secondPage, 4, true, touch);

    await askAgentAndResolveJourneyPR({ page, apiClient, seedData, fixture, touch, list });
    await expectJourneyCount(page, secondPage, 3, false, touch);

    await resolveJourneyRecovery(apiClient, backend, {
      taskId: fixture.taskIds.recovery,
      sessionId: fixture.sessions.recovery,
      blockId: fixture.recoveryBlockId,
    });
    await expect(
      list.locator('[data-kind="recovery"]').filter({ hasText: fixture.titles.recovery }),
    ).toHaveCount(0, { timeout: 30_000 });
    await expectJourneyCount(page, secondPage, 2, false, touch);

    await answerStaleJourneyQuestion(page, apiClient, fixture, touch, list);
    await expectJourneyCount(page, secondPage, 1, false, touch);

    const failedRow = list
      .locator('[data-kind="failed"]')
      .filter({ hasText: fixture.titles.failed });
    await expect(failedRow).toHaveCount(1);
    await snoozeJourneyRow(page, failedRow, touch);
    await expect(failedRow).toHaveCount(0);
    await expectJourneyCount(page, secondPage, 0, false, touch);

    await openJourneyUpdate(page, fixture, touch);
    await expectJourneyCount(page, secondPage, 0, false, touch);

    await expireJourneySnooze(backend, fixture.taskIds.failed);
    await Promise.all([page.clock.fastForward(60_001), secondPage.clock.fastForward(60_001)]);
    const returnedFailure = list
      .locator('[data-kind="failed"]')
      .filter({ hasText: fixture.titles.failed });
    await expect(returnedFailure).toHaveCount(1, { timeout: 30_000 });
    await expectJourneyCount(page, secondPage, 1, false, touch);
    await expect(secondPage).toHaveURL(new RegExp(`/t/${fixture.taskIds.question}(?:$|\\?)`));
    expect(secondPageLoadCount).toBe(1);

    await activateInboxControl(returnedFailure.getByTestId("inbox-row-actions"), touch);
    await activateInboxControl(page.getByRole("menuitem", { name: "Dismiss", exact: true }), touch);
    await expect(returnedFailure).toHaveCount(0);
    await expectJourneyCount(page, secondPage, 0, false, touch);

    await activateInboxControl(page.getByTestId("inbox-tab-history"), touch);
    const lateAnsweredHistory = page.locator(
      `[data-pending-id="${fixture.pendingIds.unanswered}"]`,
    );
    await expect(lateAnsweredHistory).toBeVisible({
      timeout: 30_000,
    });
    await expect(lateAnsweredHistory.getByTestId("inbox-history-row-reason")).toContainText(
      /superseded/i,
    );
    const askedTimeBounds = await lateAnsweredHistory
      .getByTestId("inbox-history-row-asked-time")
      .boundingBox();
    const openHistoryTaskBounds = await lateAnsweredHistory
      .getByTestId("inbox-history-open-task")
      .boundingBox();
    expect(askedTimeBounds).not.toBeNull();
    expect(openHistoryTaskBounds).not.toBeNull();
    const timeAndActionOverlap =
      askedTimeBounds!.x < openHistoryTaskBounds!.x + openHistoryTaskBounds!.width &&
      openHistoryTaskBounds!.x < askedTimeBounds!.x + askedTimeBounds!.width &&
      askedTimeBounds!.y < openHistoryTaskBounds!.y + openHistoryTaskBounds!.height &&
      openHistoryTaskBounds!.y < askedTimeBounds!.y + askedTimeBounds!.height;
    expect(timeAndActionOverlap).toBe(false);
    await expect(
      page.getByTestId("inbox-history-row").filter({ hasText: fixture.titles.question }),
    ).toHaveCount(0);
    await prCapture.screenshot(
      touch ? "phone-inbox-triage-journey-history" : "desktop-inbox-triage-journey-history",
      {
        caption: `${touch ? "Phone" : "Desktop"} History keeps the late-answered question and omits the directly answered question`,
      },
    );
    prCapture.flush();
  } finally {
    await secondPage.close();
  }
}

async function answerActiveJourneyQuestion(
  page: Page,
  apiClient: ApiClient,
  fixture: JourneyFixture,
  touch: boolean,
  list: Locator,
) {
  const row = list.locator('[data-kind="question"]').filter({ hasText: fixture.titles.question });
  await expect(row).toHaveCount(1);
  await activateInboxControl(
    row.getByTestId("inbox-quick-answer").filter({ hasText: "PostgreSQL" }),
    touch,
  );
  await expect(row).toHaveCount(0, { timeout: 30_000 });
  await waitForAgentMessage(apiClient, fixture.sessions.question, "You answered:", 30_000);
}

async function allowJourneyPermission(
  apiClient: ApiClient,
  fixture: JourneyFixture,
  touch: boolean,
  list: Locator,
) {
  const row = list
    .locator('[data-kind="permission"]')
    .filter({ hasText: fixture.titles.permission });
  await expect(row).toHaveCount(1);
  await activateInboxControl(row.getByRole("button", { name: "Review", exact: true }), touch);
  await activateInboxControl(row.getByRole("button", { name: "Allow", exact: true }), touch);
  await expect(row).toHaveCount(0, { timeout: 30_000 });
  await waitForAgentMessage(
    apiClient,
    fixture.sessions.permission,
    "Permission was granted and command executed.",
    30_000,
  );
}

async function askAgentAndResolveJourneyPR({
  page,
  apiClient,
  seedData,
  fixture,
  touch,
  list,
}: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  fixture: JourneyFixture;
  touch: boolean;
  list: Locator;
}) {
  const row = list
    .locator('[data-kind="pull_request"]')
    .filter({ hasText: "Inbox PR review task" });
  await expect(row).toHaveCount(1);
  await activateInboxControl(row.getByTestId("inbox-ask-agent"), touch);
  await expect
    .poll(async () => {
      const { messages } = await apiClient.listSessionMessages(fixture.sessions.pullRequest);
      return messages.filter(
        (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
      ).length;
    })
    .toBe(1);
  await expect
    .poll(async () => {
      if (!(await row.count())) return "left";
      return (await row.getByTestId("inbox-agent-asked").count()) ? "asked" : "pending";
    })
    .not.toBe("pending");
  await apiClient.mockGitHubAddPRs(fixture.prFixtures.map((pr) => ({ ...pr, state: "closed" })));
  const closed = await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (pageState) => {
      const task = pageState.tasks.find(
        (candidate) => candidate.task_id === fixture.taskIds.pullRequest,
      );
      return (
        pageState.complete &&
        pageState.health.state === "ready" &&
        (!task || task.prs.every((pr) => pr.reasons.length === 0))
      );
    },
    "closed journey pull requests should leave the actionable projection",
  );
  expect(closed.complete).toBe(true);
  await page.clock.fastForward(60_001);
  await expect(row).toHaveCount(0, { timeout: 30_000 });
}

async function answerStaleJourneyQuestion(
  page: Page,
  apiClient: ApiClient,
  fixture: JourneyFixture,
  touch: boolean,
  list: Locator,
) {
  const row = list
    .locator('[data-kind="unanswered"]')
    .filter({ hasText: fixture.titles.unanswered });
  await expect(row).toHaveCount(1);
  await answerJourneyUnanswered(page, row, touch);
  await expect(row).toHaveCount(0, { timeout: 30_000 });
  const answered = await apiClient.listSessionMessages(fixture.sessions.unansweredTarget);
  expect(
    answered.messages.filter(
      (message) => message.author_type === "user" && message.content.includes("Staging"),
    ),
  ).toHaveLength(1);
}

async function openJourneyUpdate(page: Page, fixture: JourneyFixture, touch: boolean) {
  await activateInboxControl(page.getByTestId("inbox-tab-updates"), touch);
  const update = page.getByTestId("inbox-update-row").filter({ hasText: fixture.titles.update });
  await expect(update).toHaveCount(1);
  await activateInboxControl(update.getByTestId("inbox-update-open"), touch);
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.update.taskId}(?:$|\\?)`));
  await page.goBack();
  await expect(update).toHaveCount(0, { timeout: 30_000 });
  await activateInboxControl(page.getByRole("tab", { name: /Needs you/ }), touch);
  await expect(page.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);
}
