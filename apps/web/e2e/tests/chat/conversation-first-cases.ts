import { waitForActiveTaskSession } from "../../helpers/session-store";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { routeSessionEntryRecovery } from "../../helpers/session-entry-recovery";
import {
  installConversationFrameProbe,
  stopConversationFrameProbe,
} from "./conversation-first-helpers";

export function conversationFirstCases(phone: boolean) {
  test("reload shows a stable summary before inspecting operations", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Conversation first", {
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: id } = await apiClient.seedTaskSession(task.id, {
      state: "IDLE",
      repositoryId: seedData.repositoryId,
    });
    const marker = "Latest answer after a long run";
    await apiClient.seedSessionMessage(id, {
      type: "message",
      authorType: "user",
      content: "Inspect the workspace",
      newTurn: true,
    });
    await apiClient.seedToolCallMessages(id, 300, { status: "complete" });
    await apiClient.seedSessionMessage(id, { type: "message", content: marker });
    const history: string[] = [];
    const members: string[] = [];
    testPage.on("request", (req) => {
      const url = new URL(req.url());
      if (!url.pathname.includes(`/task-sessions/${id}/`)) return;
      if (url.pathname.endsWith("/messages") && url.searchParams.has("before"))
        history.push(url.search);
      if (url.pathname.includes("/activity-groups/") && !url.searchParams.has("summary_only"))
        members.push(url.search);
    });
    await installConversationFrameProbe(testPage.context(), marker, id);
    await testPage.goto(`/t/${task.id}`);
    await waitForActiveTaskSession(testPage, task.id, id);
    await expect(testPage.getByText(marker, { exact: true })).toBeVisible();
    const toggle = testPage.getByTestId("activity-toggle");
    const proxy = await routeSessionEntryRecovery(testPage);
    proxy.holdResponses("session.subscribe", { sessionId: id });
    try {
      await testPage.reload();
      await expect.poll(() => proxy.heldResponseCount("session.subscribe")).toBeGreaterThan(0);
      await expect(testPage.getByText(marker, { exact: true })).toBeInViewport();
      await expect(toggle).toContainText("300");
      expect(proxy.requestCount("message.list")).toBe(0);
    } finally {
      proxy.releaseHeldResponses("session.subscribe");
    }
    await expect.poll(() => proxy.requestCount("message.list")).toBeGreaterThan(0);
    await expect(toggle).toHaveCount(1);
    await dwell(testPage, 600, "negative-assertion", "catch passive history traversal after entry");
    expect(history).toEqual([]);
    expect(members).toEqual([]);
    const report = await stopConversationFrameProbe(testPage);
    expect(report.firstCorrectMs).not.toBeNull();
    expect(report.maxDisplacement).toBeLessThanOrEqual(1);
    expect(report.bootRowCount).toBe(0);
    await testPage.screenshot({ path: test.info().outputPath("collapsed.png") });
    await testPage.route(
      `**/task-sessions/${id}/activity-groups/**`,
      (route) => route.fulfill({ status: 503, json: { error: "unavailable" } }),
      { times: 1 },
    );
    if (phone) {
      expect((await toggle.boundingBox())?.height).toBeGreaterThanOrEqual(44);
      await toggle.tap();
    } else await toggle.press("Enter");
    await expect.poll(() => members.length).toBe(1);
    const retry = testPage.getByRole("button", { name: "Retry", exact: true });
    await expect(retry).toBeVisible();
    await testPage.screenshot({ path: test.info().outputPath("retry.png") });
    if (phone) await retry.tap();
    else await retry.click();
    const older = testPage.getByRole("button", { name: "Load older messages" });
    await expect(older).toBeVisible();
    expect(members).toHaveLength(2);
    await testPage.screenshot({ path: test.info().outputPath("expanded.png") });
    if (phone) await older.tap();
    else await older.click();
    await expect.poll(() => members.length).toBe(3);
    expect(new URLSearchParams(members[2]).get("before")).toBeTruthy();
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
  });

  test("pages an expanded run while live tools keep arriving", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Live conversation history", {
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: id } = await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
      repositoryId: seedData.repositoryId,
    });
    await apiClient.seedSessionMessage(id, {
      type: "message",
      authorType: "user",
      content: "Review the activity",
      newTurn: true,
    });
    await apiClient.seedToolCallMessages(id, 300, { status: "complete" });
    const proxy = await routeSessionEntryRecovery(testPage);
    await testPage.goto(`/t/${task.id}`);
    const toggle = testPage.getByTestId("activity-toggle");
    await expect(toggle).toContainText("300");
    await expect.poll(() => proxy.requestCount("message.list")).toBeGreaterThan(0);
    if (phone) await toggle.tap();
    else await toggle.press("Enter");

    const pending = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let heldUrl: string | undefined;
    await testPage.route("**/activity-groups/**", async (route) => {
      const url = route.request().url();
      if (heldUrl || !new URL(url).searchParams.has("before")) return route.continue();
      heldUrl = url;
      pending.resolve();
      await release.promise;
      return route.continue();
    });
    const older = testPage.getByRole("button", { name: "Load older messages" });
    const response = testPage.waitForResponse((item) => item.url() === heldUrl);
    try {
      if (phone) await older.tap();
      else await older.click();
      await pending.promise;
      await apiClient.seedToolCallMessages(id, 20, { status: "complete" });
      await expect(toggle).toContainText("320", { timeout: 1_000 });
    } finally {
      release.resolve();
    }
    expect((await response).status()).toBe(200);
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await expect(testPage.getByRole("button", { name: "Retry", exact: true })).toHaveCount(0);
  });
}
