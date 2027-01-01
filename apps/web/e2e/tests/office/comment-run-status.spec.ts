import type { Response } from "@playwright/test";
import { test, expect } from "../../fixtures/office-fixture";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";

// Keep queued seed rows out of the live scheduler. Each test drives its own
// status transitions, so an automatic claim would make the initial UI state
// depend on scheduler timing.
const holdQueuedRun = () => new Date(Date.now() + 60 * 60 * 1000).toISOString();

/**
 * E2E coverage for the per-comment run status badge on the office task
 * chat page. A user comment that triggers a `task_comment` wakeup
 * carries a small pill that mirrors the run lifecycle:
 *
 *   queued    -> "Queued" pill
 *   claimed   -> "Waiting for agent activity" until linked events confirm it
 *   finished  -> no badge (the agent reply lands moments later)
 *   failed    -> red "Failed" pill + tooltip with error_message
 *   cancelled -> "Cancelled" pill
 *
 * The newest linked claim keeps its activity row until the run settles.
 *
 * Each test seeds its own task + comment + run so they remain independent
 * even though the worker-scoped officeSeed is shared.
 *
 * Comment snapshots supply the recorded status. The expanded activity row
 * also receives per-run WebSocket events directly.
 */
const COMMENTS_PATH = /^\/api\/v1\/office\/tasks\/[^/]+\/comments$/;

type CommentsBody = { comments: Array<{ runStatus?: string }> };

/** Match the comments read whose body already carries `runStatus`. */
function commentsCarrying(status: string) {
  return async (response: Response) => {
    const body = (await response.json()) as CommentsBody;
    return body.comments.some((comment) => comment.runStatus === status);
  };
}
test.describe("User comment run status badge", () => {
  test("user comment shows Queued badge when its task_comment run is queued", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Run badge — queued", {
      workflow_id: officeSeed.workflowId,
    });

    const comment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "what's the current date?",
    });

    await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "queued",
      taskId: task.id,
      commentId: comment.comment_id,
      idempotencyKey: `task_comment:${comment.comment_id}`,
      scheduledRetryAt: holdQueuedRun(),
    });

    const commentsLoaded = waitForHttp(testPage, "GET", COMMENTS_PATH);
    await testPage.goto(`/office/tasks/${task.id}`);
    await commentsLoaded;
    await expect(testPage.getByText("what's the current date?")).toBeVisible();

    const badge = testPage.getByTestId("user-comment-run-badge");
    await expect(badge).toBeVisible();
    // The reactive scheduler subscribes to office_run events and may
    // promote a freshly-seeded queued row to `claimed` before the page
    // commits its first render of the badge. Both states are valid
    // initial renders of an active run; the next test exercises the
    // transition explicitly. Accept either and pin that the textual
    // pill is the matching active label.
    const initialStatus = await badge.getAttribute("data-status");
    expect(initialStatus).toMatch(/^(queued|claimed)$/);
    await expect(badge).toContainText(
      initialStatus === "queued" ? "Queued" : /Waiting for agent activity|Run claimed/,
    );
  });

  test("badge reflects cancellation over WS without page reload", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Run badge — live transition", {
      workflow_id: officeSeed.workflowId,
    });

    const comment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "kick off a run please",
    });

    const seeded = await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "queued",
      taskId: task.id,
      commentId: comment.comment_id,
      idempotencyKey: `task_comment:${comment.comment_id}`,
      scheduledRetryAt: holdQueuedRun(),
    });

    const commentsLoaded = waitForHttp(testPage, "GET", COMMENTS_PATH);
    await testPage.goto(`/office/tasks/${task.id}`);
    await commentsLoaded;
    await expect(testPage.getByText("kick off a run please")).toBeVisible();

    const badge = testPage.getByTestId("user-comment-run-badge");
    await expect(badge).toBeVisible();
    // The reactive scheduler can promote a freshly-seeded queued row to
    // `claimed` before the page renders the first badge frame — under
    // 50ms in mock mode. Accept either initial state; the contract
    // under test is that a WS-pushed status update mutates the badge
    // *without* a page reload, not the exact starting state.
    const initialStatus = await badge.getAttribute("data-status");
    expect(initialStatus).toMatch(/^(queued|claimed)$/);

    // Drive the run to a terminal `cancelled` state via the harness
    // PATCH route. Using a terminal state instead of `claimed` makes
    // the assertion observable regardless of whether the scheduler
    // already auto-claimed — and `cancelled` won't be undone by the
    // dispatcher. The patchRun handler publishes office.run.processed
    // which the gateway fans out — no page.reload() should be needed.
    // Armed before the PATCH. Matching on the body rather than the route makes
    // this immune to an unrelated refetch landing first: only the read that
    // actually carries `cancelled` satisfies it.
    const cancelledDelivered = waitForHttp(testPage, "GET", COMMENTS_PATH, {
      predicate: commentsCarrying("cancelled"),
    });
    await apiClient.updateRunStatus(seeded.run_id, { status: "cancelled" });
    await cancelledDelivered;

    await expect(badge).toHaveAttribute("data-status", "cancelled");
    await expect(badge).toContainText("Cancelled");
  });

  test("shows activity from the linked claim without reloading chat", async ({
    testPage,
    apiClient,
    officeSeed,
    prCapture,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Chat run activity", {
      workflow_id: officeSeed.workflowId,
    });
    const destination = await apiClient.createTask(officeSeed.workspaceId, "Run destination", {
      workflow_id: officeSeed.workflowId,
    });
    const comment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "Which jobs are ready to playtest?",
    });
    const { run_id: runId } = await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "claimed",
      claimedAt: new Date().toISOString(),
      taskId: destination.id,
      commentId: comment.comment_id,
      idempotencyKey: `task_comment:${comment.comment_id}:work:${destination.id}:${officeSeed.agentId}`,
    });
    await apiClient.seedRunEvent({ runId, eventType: "runtime.action", level: "info" });
    await apiClient.seedRunEvent({ runId, eventType: "error", level: "error" });
    await apiClient.seedRunEvent({ runId, eventType: "init", level: "info" });

    const ws = watchWs(testPage);
    const subscribed = ws.waitForResponse("run.subscribe", {
      requestWhere: (payload) => payload.run_id === runId,
    });
    await testPage.goto(`/office/tasks/${task.id}`);
    await subscribed;
    const badge = testPage.getByTestId("user-comment-run-badge");
    await expect(badge).toContainText("Waiting for agent activity");
    await expect(badge).toHaveAttribute("aria-expanded", "false");
    await badge.press("Enter");
    await expect(testPage.getByText("Run claimed", { exact: true })).toBeVisible();
    await expect(testPage.getByRole("link", { name: "View run" })).toHaveAttribute(
      "href",
      `/office/agents/${officeSeed.agentId}/runs/${runId}`,
    );
    const activityReceived = ws.waitForEvent("run.event.appended", {
      where: (payload) => payload.run_id === runId,
    });
    await apiClient.seedRunEvent({ runId, eventType: "runtime.action", level: "info" });
    await activityReceived;
    await expect(badge).toContainText("Last activity");
    await expect(testPage.getByText("Agent action recorded", { exact: true })).toBeVisible();
    await prCapture.screenshot("office-chat-run-activity", {
      caption:
        "Office chat shows when the linked run last recorded activity and its recent events.",
    });
  });

  test("keeps live evidence after a detail load failure and hides the row on completion", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Run snapshot unavailable", {
      workflow_id: officeSeed.workflowId,
    });
    const comment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "Please run the checks.",
      createdAt: new Date(Date.now() - 60_000).toISOString(),
    });
    const { run_id: runId } = await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "claimed",
      claimedAt: new Date().toISOString(),
      taskId: task.id,
      commentId: comment.comment_id,
      idempotencyKey: `task_comment:${comment.comment_id}`,
    });
    await apiClient.seedComment({
      taskId: task.id,
      authorType: "agent",
      authorId: officeSeed.agentId,
      body: "The checks are underway.",
      source: "session",
    });
    await testPage.route(
      `**/api/v1/office/agents/${officeSeed.agentId}/runs/${runId}`,
      (route) =>
        route.fulfill({ status: 503, json: { error: "Run details temporarily unavailable" } }),
      { times: 1 },
    );

    const ws = watchWs(testPage);
    const subscribed = ws.waitForResponse("run.subscribe", {
      requestWhere: (payload) => payload.run_id === runId,
    });
    await testPage.goto(`/office/tasks/${task.id}`);
    await subscribed;
    const badge = testPage.getByTestId("user-comment-run-badge");
    await badge.press("Enter");
    await expect(testPage.getByText("Could not load run details.")).toBeVisible();
    const activity = ws.waitForEvent("run.event.appended", {
      where: (payload) => payload.run_id === runId,
    });
    await apiClient.seedRunEvent({ runId, eventType: "runtime.action", level: "info" });
    await activity;
    await expect(badge).toContainText("Last activity");

    const diagnostic = ws.waitForEvent("run.event.appended", {
      where: (payload) => payload.run_id === runId,
    });
    await apiClient.seedRunEvent({ runId, eventType: "error", level: "error" });
    await diagnostic;
    await expect(badge).toHaveAttribute("data-status", "claimed");

    const retried = waitForHttp(testPage, "GET", new RegExp(`/runs/${runId}$`), {
      predicate: (response) => response.ok(),
    });
    await testPage.getByRole("button", { name: "Retry", exact: true }).click();
    await retried;
    await expect(testPage.getByRole("link", { name: "View run" })).toBeVisible();

    const completion = waitForHttp(testPage, "GET", COMMENTS_PATH, {
      predicate: commentsCarrying("finished"),
    });
    await apiClient.updateRunStatus(runId, { status: "finished" });
    await completion;
    await expect(badge).toHaveCount(0);
  });

  test("failed run shows Failed pill with error_message tooltip", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Run badge — failed", {
      workflow_id: officeSeed.workflowId,
    });

    const comment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "this one will fail",
    });

    // Seed queued first then PATCH to failed with error_message —
    // the seedRun POST route does not currently persist
    // error_message on insert (CreateRun's INSERT statement omits
    // the column), but the PATCH route writes it via
    // SetRunErrorMessageForTest. Driving the transition through
    // PATCH also exercises the office.run.processed event path.
    const seeded = await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "queued",
      taskId: task.id,
      commentId: comment.comment_id,
      idempotencyKey: `task_comment:${comment.comment_id}`,
      scheduledRetryAt: holdQueuedRun(),
    });
    await apiClient.updateRunStatus(seeded.run_id, {
      status: "failed",
      errorMessage: "agent failed: budget exceeded",
    });

    const commentsLoaded = waitForHttp(testPage, "GET", COMMENTS_PATH, {
      predicate: commentsCarrying("failed"),
    });
    await testPage.goto(`/office/tasks/${task.id}`);
    await commentsLoaded;
    await expect(testPage.getByText("this one will fail")).toBeVisible();

    const badge = testPage.getByTestId("user-comment-run-badge");
    await expect(badge).toBeVisible();
    await expect(badge).toHaveAttribute("data-status", "failed");
    await expect(badge).toContainText("Failed");

    // Surface the Radix tooltip. Hover the trigger and assert the
    // portal-rendered content carries the error message.
    await badge.scrollIntoViewIfNeeded();
    await badge.hover();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]');
    await expect(tooltip).toBeVisible({ timeout: 10_000 });
    await expect(tooltip).toContainText("agent failed: budget exceeded");
  });

  test("badge is hidden once a later agent reply exists", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Run badge — replied", {
      workflow_id: officeSeed.workflowId,
    });

    // Seed user comment with an explicit older timestamp so the agent
    // reply we seed next reliably has created_at > comment.createdAt.
    const earlier = new Date(Date.now() - 60_000).toISOString();
    const userComment = await apiClient.seedComment({
      taskId: task.id,
      authorType: "user",
      authorId: "user",
      body: "did you get this?",
      createdAt: earlier,
    });

    // Run is still queued, but a later agent comment already exists
    // — the gating logic must hide the badge regardless.
    await apiClient.seedRun({
      agentProfileId: officeSeed.agentId,
      reason: "task_comment",
      status: "queued",
      taskId: task.id,
      commentId: userComment.comment_id,
      idempotencyKey: `task_comment:${userComment.comment_id}`,
      scheduledRetryAt: holdQueuedRun(),
    });

    await apiClient.seedComment({
      taskId: task.id,
      authorType: "agent",
      authorId: officeSeed.agentId,
      body: "yes, on it",
      source: "session",
    });

    const commentsLoaded = waitForHttp(testPage, "GET", COMMENTS_PATH);
    await testPage.goto(`/office/tasks/${task.id}`);
    await commentsLoaded;
    await expect(testPage.getByText("did you get this?")).toBeVisible();
    await expect(testPage.getByText("yes, on it")).toBeVisible();

    // The user comment carries a queued runStatus, but the agent
    // reply with a later created_at should suppress the badge.
    await expect(testPage.getByTestId("user-comment-run-badge")).toHaveCount(0);
  });
});
