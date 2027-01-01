import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { test, expect } from "../../fixtures/test-base";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import {
  seedInboxPRAttention,
  seedManySnoozedPRAttention,
  captureInboxThemes,
  verifyInboxPRConnectionRecovery,
  readInboxPRAttention,
  refreshAndWaitForInboxPRAttention,
} from "../../helpers/inbox-pr-attention";
let previousAutoStartPreference: boolean | undefined;
test.beforeEach(async ({ apiClient, testPage }) => {
  await testPage.waitForLoadState("domcontentloaded");
  previousAutoStartPreference = undefined;
  const { settings } = await apiClient.getUserSettings();
  previousAutoStartPreference = settings.prevent_auto_start_agent_on_open === true;
  await apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: true });
});
test.afterEach(async ({ apiClient }) => {
  if (previousAutoStartPreference === undefined) return;
  await apiClient.saveUserSettings({
    prevent_auto_start_agent_on_open: previousAutoStartPreference,
  });
});
// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.1, .7, .8, .9, .14, .15, .16
test("keeps grouped PR work current across heads, restart and sibling closure", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const task = await seedInboxPRAttention(apiClient, seedData);
  const originalLinks = await apiClient.listTaskPRs(task.id);
  await testPage.goto("/tasks");
  const sidebar = testPage.getByTestId("sidebar-needs-you-inbox");
  await expect(sidebar).toContainText("1");
  await sidebar.click();
  const row = testPage.getByTestId("pr-attention-row").filter({ hasText: task.title });
  const firstPR = row.getByRole("link", { name: /#21$/ });
  await expect(row).toHaveCount(1);
  const capture = new PrAssetCapture(testPage, `${__dirname}/inbox-pr-attention.spec.ts`, {
    captureKey: "scenario-1",
  });
  await captureInboxThemes(testPage, capture, "desktop-pr-rows");
  await expect(row.getByRole("link", { name: /testorg\/inbox-.*#2[12]/ })).toHaveCount(2);
  await row.getByRole("link", { name: "Open task" }).click();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}`));
  await testPage.goto("/needs-you-inbox");
  await expect(row).toBeVisible();
  await expect(row.getByRole("link", { name: /testorg\/inbox-.*#2[12]/ })).toHaveCount(2);
  const before = await apiClient.getTask(task.id);

  const newHead = task.prFixtures.map((pr) =>
    pr.number === 21 ? { ...pr, head_sha: "new-head-21", requested_reviewers: [] } : pr,
  );
  await apiClient.mockGitHubAddPRs(newHead);
  await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (page) =>
      page.tasks.some(
        (entry) =>
          entry.task_id === task.id && entry.prs.length === 1 && entry.prs[0].number === 22,
      ),
    "a new head without review requests should remove the previous positive reason",
  );
  await expect(firstPR).toHaveCount(0);
  const requestedAgain = newHead.map((pr) => ({
    ...pr,
    requested_reviewers: [{ login: "reviewer", type: "User" }],
  }));
  await apiClient.mockGitHubAddPRs(requestedAgain);
  await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (page) =>
      page.tasks.some(
        (entry) =>
          entry.task_id === task.id &&
          entry.prs.some((pr) => pr.number === 21 && pr.head_sha === "new-head-21"),
      ),
    "a fresh request should be shown for the current head",
  );
  await expect(firstPR).toBeVisible();

  await backend.restart();
  const persisted = await readInboxPRAttention(apiClient, seedData.workspaceId);
  expect(persisted.tasks.find((entry) => entry.task_id === task.id)?.prs).toHaveLength(2);
  await testPage.reload();
  await expect(row).toBeVisible();
  await expect(firstPR).toBeVisible();

  await apiClient.mockGitHubSetUser("reviewer");
  await apiClient.mockGitHubAddPRs(
    requestedAgain.map((pr) => (pr.number === 21 ? { ...pr, state: "closed" } : pr)),
  );
  await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (page) =>
      page.tasks.some(
        (entry) =>
          entry.task_id === task.id && entry.prs.length === 1 && entry.prs[0].number === 22,
      ),
    "a closed sibling must leave the remaining PR work visible",
  );
  await expect(row).toBeVisible();
  await expect(firstPR).toHaveCount(0);
  await apiClient.mockGitHubAddPRs(
    requestedAgain.map((pr) => ({
      ...pr,
      state: pr.number === 21 ? "closed" : "merged",
      merged_at: pr.number === 22 ? "2026-12-02T12:00:00Z" : undefined,
    })),
  );
  await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (page) => !page.tasks.some((entry) => entry.task_id === task.id),
    "closing and merging siblings should clear PR attention",
  );
  await expect(row).toHaveCount(0);
  const links = await apiClient.listTaskPRs(task.id);
  expect(links.map((pr) => pr.id).sort()).toEqual(originalLinks.map((pr) => pr.id).sort());
  expect(links.map((pr) => pr.pr_url).sort()).toEqual(originalLinks.map((pr) => pr.pr_url).sort());
  expect(links.every((pr) => ["closed", "merged"].includes(pr.state))).toBe(true);
  const after = await apiClient.getTask(task.id);
  expect({ state: after.state, workflow: after.workflow_id, step: after.workflow_step_id }).toEqual(
    { state: before.state, workflow: before.workflow_id, step: before.workflow_step_id },
  );
});
// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10, .11, .13
test("keeps question answering available through PR read failure and session hiding", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(90_000);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Question during PR failure",
    seedData.agentProfileId,
    {
      description: "/e2e:clarification",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("expected a clarification session");
  await waitForSessionState(apiClient, {
    taskId: task.id,
    sessionId: task.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "question should be ready before PR reads fail",
    timeout: 60_000,
  });
  await testPage.route("**/api/v1/github/inbox-attention?*", (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/json",
      body: JSON.stringify({ error: "unavailable" }),
    }),
  );
  await testPage.goto("/needs-you-inbox");
  const notice = testPage.getByTestId("pr-attention-status");
  await expect(notice).toHaveAttribute("data-read-status", "error");
  await expect(notice).toBeVisible();
  const capture = new PrAssetCapture(testPage, `${__dirname}/inbox-pr-attention.spec.ts`, {
    captureKey: "scenario-2",
  });
  await captureInboxThemes(testPage, capture, "desktop-pr-status-unavailable");
  await notice.getByRole("button", { name: "Hide" }).click();
  await expect(notice.getByRole("button", { name: "Retry" })).toHaveCount(0);
  await testPage.reload();
  await expect(notice.getByRole("button", { name: "Details" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  await notice.getByRole("button", { name: "Details" }).click();
  await expect(notice.getByRole("button", { name: "Retry" })).toBeVisible();
  await expect(testPage.getByTestId("needs-you-inbox-empty")).toHaveCount(0);
  const question = testPage.getByTestId("needs-you-inbox-row").filter({ hasText: task.title });
  await question.getByTestId("needs-you-inbox-row-toggle").click();
  const overlay = question.getByTestId("clarification-overlay");
  await overlay.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" }).click();
  await overlay.getByTestId("clarification-custom-submit").click();
  await expect(question).toHaveCount(0);
  await waitForAgentMessage(apiClient, task.session_id, "You answered:", 30_000);
  await expect(notice).toBeVisible();
  await testPage.unroute("**/api/v1/github/inbox-attention?*");
  await verifyInboxPRConnectionRecovery(testPage, apiClient, seedData.workspaceId, {
    taskId: task.id,
    repositoryId: seedData.repositoryId,
  });
});

test("loads and restores a hidden PR task beyond the first page", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedManySnoozedPRAttention(apiClient, seedData);
  await testPage.goto("/needs-you-inbox?tab=snoozed");
  const rows = testPage.getByTestId("pr-attention-row");
  await expect(testPage.getByTestId("inbox-tab-snoozed-badge")).toHaveText("51");
  await expect(rows).toHaveCount(50, { timeout: 30_000 });
  const loadMore = testPage.getByTestId("pr-attention-hidden-load-more");
  await expect(loadMore).toBeVisible();
  await loadMore.click();

  const laterRow = rows.filter({
    has: testPage.getByText(fixture.targetTitle, { exact: true }),
  });
  await expect(laterRow).toBeVisible({ timeout: 30_000 });
  await expect(rows).toHaveCount(51);
  await laterRow.getByTestId("inbox-restore").click();
  await expect(laterRow).toHaveCount(0, { timeout: 30_000 });
  await expect(rows).toHaveCount(50);
});
