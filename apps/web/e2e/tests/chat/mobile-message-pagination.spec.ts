import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { stabilizeTranscriptLayout, waitForTranscriptEnd } from "./reading-stability-helpers";
import {
  DEEP_PROMPT_MARKER,
  EAGER_HISTORY_PROMPT_MARKER,
  INITIAL_PROMPT_MARKER,
  PRE_PROMPT_MARKER,
  RECENT_AGENT_MARKER,
  SHORT_PAGE_BOUNDARY_MARKER,
  TASK_DESCRIPTION_MARKER,
  TEXT_BATCH_ANCHOR_MARKER,
  TEXT_BATCH_MARKER,
  VISIBLE_PAGE_MARKER,
  LONG_HISTORY_TAIL_MARKER,
  readMessageRowTopById,
  readStandaloneMessageTop,
  seedCollapsedMessageHistory,
  seedLongMessageHistory,
  seedShortBoundaryPageHistory,
  seedTextSparseMessageHistory,
  seedToolHeavyOpeningHistory,
  seedVisibleMessageHistory,
  scrollToOldestLoadedEdge,
  suppressChatPaginationIntersections,
  watchOlderMessageRequests,
} from "./message-pagination-helpers";

test.describe("Mobile chat message pagination", () => {
  test.describe.configure({ timeout: 180_000 });

  test("uses a hard-top touch gesture to recover a missed sentinel entry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await suppressChatPaginationIntersections(testPage);
    const { taskId, sessionId } = await seedVisibleMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-hard-top-touch-recovery",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const list = session.activeChat().locator(".chat-message-list");
    await waitForTranscriptEnd(list);
    await stabilizeTranscriptLayout(testPage, list);
    await expect(async () => {
      await list.evaluate((element) => {
        element.scrollTop = 0;
      });
      await stabilizeTranscriptLayout(testPage, list);
      expect(await list.evaluate((element) => element.scrollTop)).toBe(0);
    }).toPass({ timeout: 10_000 });

    await list.dispatchEvent("touchstart", { touches: [{ identifier: 1, clientY: 300 }] });
    await list.dispatchEvent("touchmove", { touches: [{ identifier: 1, clientY: 350 }] });

    await expect.poll(() => olderRequests.length).toBeGreaterThan(0);
    expect(new URL(olderRequests[0]).searchParams.get("before")).toBeTruthy();
  });

  test("does not load older history while opening a task", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedToolHeavyOpeningHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-does-not-eager-load",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await dwell(testPage, 500, "negative-assertion", "observe mobile pagination after open");
    const chat = session.activeChat();

    await expect(chat.getByText(TASK_DESCRIPTION_MARKER, { exact: true })).toHaveCount(0);
    await expect(chat.getByText(EAGER_HISTORY_PROMPT_MARKER, { exact: true })).toHaveCount(1);
    expect(olderRequests).toHaveLength(0);

    const list = chat.locator(".chat-message-list");
    await list.dispatchEvent("touchstart", { touches: [{ identifier: 1, clientY: 300 }] });
    await list.dispatchEvent("touchmove", { touches: [{ identifier: 1, clientY: 350 }] });
    await expect(chat.getByText(EAGER_HISTORY_PROMPT_MARKER, { exact: true })).toBeVisible({
      timeout: 15_000,
    });
  });

  test("crosses over twenty raw pages in one projected upward read", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedLongMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-long-history",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");

    await expect(chat.getByText(DEEP_PROMPT_MARKER, { exact: true })).toHaveCount(0);
    const edge = await scrollToOldestLoadedEdge(list, LONG_HISTORY_TAIL_MARKER);
    expect(Number.isFinite(edge.rowTop)).toBe(true);
    // Isolate prepend stability from the browser settling the synthetic edge scroll.
    await expect.poll(() => olderRequests.length).toBeGreaterThan(0);
    const anchoredTop = await readStandaloneMessageTop(list, LONG_HISTORY_TAIL_MARKER);

    await expect
      .poll(() => olderRequests.length, {
        timeout: 30_000,
        intervals: [100],
        message: "Long mobile history reaches the deep stored prompt",
      })
      .toBe(1);
    expect(new URL(olderRequests[0]).searchParams.get("projection")).toBe("timeline_v1");
    await expect(chat.getByText(DEEP_PROMPT_MARKER, { exact: true })).toBeVisible({
      timeout: 30_000,
    });

    const afterLoadTop = await readStandaloneMessageTop(list, LONG_HISTORY_TAIL_MARKER);
    expect(Math.abs(afterLoadTop - anchoredTop)).toBeLessThanOrEqual(8);
    await expect(chat.getByText(TASK_DESCRIPTION_MARKER, { exact: true })).toHaveCount(0);
    await expect(chat.getByTestId("load-older-messages")).toHaveCount(0);
  });

  test("loads one visible page per upward reach without cascading", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedVisibleMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-does-not-cascade",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const list = session.activeChat().locator(".chat-message-list");
    const edge = await scrollToOldestLoadedEdge(list, VISIBLE_PAGE_MARKER);
    expect(edge.rowId).not.toBeNull();
    expect(Number.isFinite(edge.rowTop)).toBe(true);

    await expect
      .poll(
        async () =>
          olderRequests.length === 1 &&
          (await list.evaluate((element) => element.scrollHeight)) > edge.scrollHeight,
        { timeout: 15_000, intervals: [100], message: "One older mobile page loaded" },
      )
      .toBe(true);
    const afterLoadTop = await readMessageRowTopById(list, edge.rowId!);
    expect(Math.abs(afterLoadTop - edge.rowTop)).toBeLessThanOrEqual(8);
    await dwell(testPage, 750, "negative-assertion", "observe mobile pagination cascade");
    expect(olderRequests).toHaveLength(1);
  });

  test("continues across a short boundary page and stops outside preload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedShortBoundaryPageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-retries-short-page",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const edge = await scrollToOldestLoadedEdge(list, VISIBLE_PAGE_MARKER);

    await expect(chat.getByText(SHORT_PAGE_BOUNDARY_MARKER, { exact: true })).toBeVisible();
    await expect.poll(() => olderRequests.length).toBe(2);
    const heightAfterShortPage = await list.evaluate((element) => element.scrollHeight);
    expect(heightAfterShortPage - edge.scrollHeight).toBeGreaterThan(0);
    await dwell(testPage, 500, "negative-assertion", "observe mobile short-page stop");
    expect(olderRequests).toHaveLength(2);
  });

  test("counts text parts instead of tool activity per upward reach", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedTextSparseMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-counts-text-parts",
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");

    await expect(chat.getByText(TEXT_BATCH_MARKER, { exact: true })).toHaveCount(0);
    const edge = await scrollToOldestLoadedEdge(list, TEXT_BATCH_ANCHOR_MARKER);
    expect(Number.isFinite(edge.rowTop)).toBe(true);

    await expect.poll(() => olderRequests.length).toBe(2);
    await expect(chat.getByText(TEXT_BATCH_MARKER, { exact: true })).toBeVisible();
    const afterLoadTop = await readStandaloneMessageTop(list, TEXT_BATCH_ANCHOR_MARKER);
    expect(Math.abs(afterLoadTop - edge.rowTop)).toBeLessThanOrEqual(8);
    await expect(chat.getByTestId("load-older-messages")).toHaveCount(0);
  });

  test("hides the older control when only hidden pre-prompt rows remain", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId } = await seedCollapsedMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-scrolls-to-start",
    );

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");

    await expect(chat.getByText(INITIAL_PROMPT_MARKER, { exact: true })).toBeVisible();
    await expect(chat.getByText(TASK_DESCRIPTION_MARKER, { exact: true })).toHaveCount(0);
    await expect(chat.getByText(PRE_PROMPT_MARKER, { exact: false })).toHaveCount(0);
    await expect(chat.getByTestId("load-older-messages")).toHaveCount(0);

    const edge = await scrollToOldestLoadedEdge(list, INITIAL_PROMPT_MARKER);
    expect(Number.isFinite(edge.rowTop)).toBe(true);
    await expect(chat.getByText(PRE_PROMPT_MARKER, { exact: false })).toHaveCount(0);
    await expect(chat.getByTestId("load-older-messages")).toHaveCount(0);
  });

  test("preserves the prepend anchor while reaching the first prompt", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { taskId, sessionId } = await seedCollapsedMessageHistory(
      apiClient,
      seedData,
      "mobile-message-pagination-preserves-prepend-anchor",
      { promptOutsideInitialWindow: true },
    );
    const olderRequests = watchOlderMessageRequests(testPage, sessionId);

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");

    await expect(chat.getByText(TASK_DESCRIPTION_MARKER, { exact: true })).toHaveCount(0);
    await expect(chat.getByText(INITIAL_PROMPT_MARKER, { exact: true })).toHaveCount(0);

    const edge = await scrollToOldestLoadedEdge(list, RECENT_AGENT_MARKER);
    expect(Number.isFinite(edge.rowTop)).toBe(true);
    await expect(chat.getByText(INITIAL_PROMPT_MARKER, { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    const afterLoadTop = await readStandaloneMessageTop(list, RECENT_AGENT_MARKER);
    expect(Math.abs(afterLoadTop - edge.rowTop)).toBeLessThanOrEqual(8);
    expect(olderRequests).toHaveLength(1);
    expect(new URL(olderRequests[0]).searchParams.get("projection")).toBe("timeline_v1");

    await expect(chat.getByText(INITIAL_PROMPT_MARKER, { exact: true })).toBeVisible();
    await expect(chat.getByText(TASK_DESCRIPTION_MARKER, { exact: true })).toHaveCount(0);
    await expect(chat.getByTestId("load-older-messages")).toHaveCount(0);
  });
});
