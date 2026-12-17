import { expect, type Page, type SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { SessionPage } from "../pages/session-page";
import { createSettledHistoryTask, routeSessionEntryRecovery } from "./session-entry-recovery";

const HISTORY_ACTION = "message.list";

export async function verifyCachedTaskRefresh(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  selectTask: (title: string) => Promise<void>,
) {
  const proxy = await routeSessionEntryRecovery(page);
  const target = await createSettledHistoryTask(api, seed, "Cached task to reopen");
  const other = await createSettledHistoryTask(api, seed, "Task to visit while away");
  if (!target.session_id || !other.session_id) throw new Error("Expected two sessions");
  const targetSessionId = target.session_id;
  const scope = { sessionId: targetSessionId };
  const session = new SessionPage(page);
  const refresh = session.activeChat().getByTestId("conversation-refresh-status");
  try {
    await api.seedAgentMessages(targetSessionId, 60, "Cached conversation paragraph ".repeat(10));
    await api.seedSessionMessage(targetSessionId, {
      type: "message",
      content: "Cached transcript ending",
      authorType: "agent",
    });
    await page.goto(`/t/${target.id}`);
    await session.waitForLoad();
    const oldMessage = session.activeChat().getByText("Cached transcript ending", { exact: true });
    await expect(oldMessage).toBeInViewport();

    await selectTask(other.title);
    await expect(page).toHaveURL(new RegExp(`/t/${other.id}(?:\\?|$)`));
    await session.waitForChatIdle();
    await api.seedToolCallMessages(targetSessionId, 105, { status: "complete" });
    await api.seedSessionMessage(targetSessionId, {
      type: "message",
      content: "Updated transcript ending",
      authorType: "agent",
    });
    proxy.holdResponses(HISTORY_ACTION, scope);
    await selectTask(target.title);
    await expect.poll(() => proxy.heldResponseCount(HISTORY_ACTION)).toBeGreaterThan(0);
    await expect(oldMessage).toBeInViewport();
    await expect(refresh).toBeInViewport({ timeout: 2_000 });
    await expect(refresh).toHaveText("Updating conversation…");

    proxy.releaseHeldResponses(HISTORY_ACTION);
    await expect(
      session.activeChat().getByText("Updated transcript ending", { exact: true }),
    ).toBeInViewport();
    await expect(refresh).toBeHidden();

    await selectTask(other.title);
    await expect(page).toHaveURL(new RegExp(`/t/${other.id}(?:\\?|$)`));
    proxy.holdResponses(HISTORY_ACTION, scope);
    await selectTask(target.title);
    await expect(refresh).toBeInViewport();
    await selectTask(other.title);
    await expect(page).toHaveURL(new RegExp(`/t/${other.id}(?:\\?|$)`));
    await expect(refresh).toBeHidden();
    proxy.releaseHeldResponses(HISTORY_ACTION);

    proxy.rejectResponsesUntilReleased(HISTORY_ACTION, "History read failed", scope);
    await selectTask(target.title);
    const retry = session.activeChat().getByTestId("session-history-retry");
    await expect(retry).toBeInViewport();
    await expect(refresh).toBeHidden();
    proxy.releaseRejectedResponses(HISTORY_ACTION);
    const heldBeforeRetry = proxy.heldResponseCount(HISTORY_ACTION);
    proxy.holdResponses(HISTORY_ACTION, scope);
    await api.seedSessionMessage(targetSessionId, {
      type: "message",
      content: "Transcript recovered after retry",
      authorType: "agent",
    });
    await retry.click();
    await expect
      .poll(() => proxy.heldResponseCount(HISTORY_ACTION))
      .toBeGreaterThan(heldBeforeRetry);
    await expect(refresh).toBeInViewport({ timeout: 2_000 });
    proxy.releaseHeldResponses(HISTORY_ACTION);
    await expect(
      session.activeChat().getByText("Transcript recovered after retry"),
    ).toBeInViewport();
    await expect(retry).toBeHidden();
    await expect(refresh).toBeHidden();
  } finally {
    proxy.releaseRejectedResponses(HISTORY_ACTION);
    proxy.releaseHeldResponses(HISTORY_ACTION);
    await api.deleteTask(target.id).catch(() => undefined);
    await api.deleteTask(other.id).catch(() => undefined);
  }
}
