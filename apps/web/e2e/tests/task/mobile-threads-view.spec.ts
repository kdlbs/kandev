import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { seedSecondaryClarificationTask } from "../../helpers/clarification";
import { openTaskSession } from "../../helpers/git-helper";
import { assertNoHorizontalOverflow } from "../../helpers/session-stream-overload";
import { waitForLatestSessionDone } from "../../helpers/session";
import { attachGatewayTrafficCapture, type GatewayTrafficFrame } from "../../helpers/ws-traffic";
import { requireBox } from "../../helpers/layout-assertions";
import { expectTouchControl } from "../../helpers/control-sizing";
import { expectContentSizedBottomConfirmation } from "../../helpers/mobile-confirmations";
import { closeQuickTerminalTab } from "../terminal/terminal-test-helpers";
import { swipeDeckLeft, swipeDeckRight } from "./mobile-threads-swipe-helpers";
import {
  captureThreadSettings,
  capturePresentation,
  expectTwoRows,
  openFullThreadView,
  seedThreadPresentation,
  startPresentationThread,
} from "./threads-presentation-helpers";

const AGENT_TITLE = "Mobile threads live work";

function sentSessionIds(frames: readonly GatewayTrafficFrame[], action: string): string[] {
  return frames
    .filter((frame) => frame.direction === "sent" && frame.action === action && frame.sessionId)
    .map((frame) => frame.sessionId as string);
}

async function expectSwipeCue(page: Page, column: Locator, total: number) {
  const topbar = page.getByTestId("threads-mobile-topbar");
  const cue = topbar.getByTestId("thread-swipe-cue");
  const position = await column.evaluate(
    (element) => Array.from(element.parentElement!.children).indexOf(element) + 1,
  );
  await expect(cue).toHaveText(`${position}/${total}`);
  await expect(page.getByTestId("thread-swipe-cue")).toHaveCount(1);
  await expect(column.getByTestId("thread-swipe-cue")).toHaveCount(0);
  await expect(cue.getByTestId("thread-page-dot")).toHaveCount(total);
  await expect(cue.locator('[data-active="true"]')).toHaveCount(1);
  await expect(cue.getByTestId("thread-page-dot").nth(position - 1)).toHaveAttribute(
    "data-active",
    "true",
  );
  const topbarBox = await topbar.boundingBox();
  const viewBox = await topbar.getByTestId("mobile-topbar-page-context").boundingBox();
  const menuBox = await topbar.getByTestId("app-nav-trigger").boundingBox();
  const cueBox = await cue.boundingBox();
  expect(topbarBox!.height).toBe(56);
  expect(cueBox!.x).toBeGreaterThanOrEqual(viewBox!.x + viewBox!.width);
  expect(cueBox!.x + cueBox!.width).toBeLessThanOrEqual(menuBox!.x);
  expect(cueBox!.y).toBeGreaterThanOrEqual(topbarBox!.y);
  expect(cueBox!.y + cueBox!.height).toBeLessThanOrEqual(topbarBox!.y + topbarBox!.height);
  expect(cueBox!.y + cueBox!.height / 2).toBeCloseTo(viewBox!.y + viewBox!.height / 2, 1);
}

test.describe("Mobile Threads view", () => {
  let previousViewSettings: Record<string, unknown> | null = null;
  test.afterEach(async ({ apiClient }) => {
    if (!previousViewSettings) return;
    const restored = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/user/settings",
      previousViewSettings,
    );
    previousViewSettings = null;
    expect(restored.ok).toBe(true);
  });

  // @covers AC-UI-THREADS-SAVED-VIEWS-003.19, AC-UI-THREADS-SAVED-VIEWS-003.20
  test("sorts a newly created task and keeps the reader on a surviving chat", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    previousViewSettings = await captureThreadSettings(apiClient);
    const { board, column, bravoId, expectOrder, createThread } = await openFullThreadView(
      testPage,
      apiClient,
      seedData,
    );
    const picker = testPage.getByTestId("thread-picker-sheet");
    const trigger = (id: string) => column(id).getByTestId("thread-picker-trigger");
    const row = (id: string) => picker.getByTestId(`thread-picker-row-${id}`);
    const expectCurrent = async (id: string, position: number) => {
      await expect(testPage.getByTestId("thread-swipe-cue")).toHaveText(`${position}/2`);
      await expect(column(id)).toBeInViewport({ ratio: 0.95 });
      await expect(column(id).getByTestId("session-chat")).toBeVisible();
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
    };
    await expectCurrent(bravoId, 1);
    const alphaId = await createThread("Alpha");
    await expectOrder(alphaId, bravoId);
    await expectCurrent(bravoId, 2);
    await capturePresentation(testPage, testInfo, "phone-sorted");

    await trigger(bravoId).tap();
    await expect(picker.getByTestId(/^thread-picker-row-/)).toContainText(["Alpha", "Bravo"]);
    await expect(row(bravoId)).toHaveAttribute("aria-current", "true");
    await capturePresentation(testPage, testInfo, "phone-picker");
    await row(alphaId).tap();
    await expect(trigger(alphaId)).toBeFocused();
    await expectCurrent(alphaId, 1);
    await capturePresentation(testPage, testInfo, "phone-selected");

    await trigger(alphaId).tap();
    await row(bravoId).tap();
    await expect(trigger(bravoId)).toBeFocused();
    await expectCurrent(bravoId, 2);
    const aardvarkId = await createThread("Aardvark");
    await expectOrder(aardvarkId, alphaId);
    await expectCurrent(alphaId, 2);
    await assertNoHorizontalOverflow(testPage, "phone after thread replacement");
    await capturePresentation(testPage, testInfo, "phone-recovery");
  });

  // @covers AC-UI-THREADS-DECK-004.4, AC-UI-THREADS-DECK-004.6, AC-UI-THREADS-DECK-004.8
  test("keeps phone navigation single-chat while restoring Grid on a touch tablet", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(240_000);
    const original = await captureThreadSettings(apiClient);
    try {
      const tasks = [];
      for (const title of ["A responsive grid", "B responsive grid", "C responsive grid"]) {
        tasks.push(await startPresentationThread(apiClient, seedData, title));
      }
      await seedThreadPresentation(apiClient, { layout: "grid" });
      await testPage.goto("/threads");
      const board = testPage.getByTestId("threads-board");
      await expect(board).toHaveAttribute("data-layout", "columns");
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      await testPage
        .getByTestId(`thread-column-${tasks[0].id}`)
        .getByTestId("thread-picker-trigger")
        .tap();
      await testPage.getByTestId(`thread-picker-row-${tasks[1].id}`).tap();
      await expect(testPage.getByTestId("thread-swipe-cue")).toHaveText("2/3");
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      await capturePresentation(testPage, testInfo, "grid-phone-fallback");
      await testPage.setViewportSize({ width: 767, height: 1100 });
      await expect(board).toHaveAttribute("data-layout", "columns");
      await expect(testPage.getByTestId("thread-swipe-cue")).toHaveText("2/3");
      await testPage.setViewportSize({ width: 768, height: 1100 });
      await expectTwoRows(board);
      await expect(board.getByTestId("session-chat")).toHaveCount(3);
      const openTask = board
        .getByTestId(`thread-column-${tasks[0].id}`)
        .getByRole("button", { name: "Open task", exact: true });
      expect((await openTask.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await capturePresentation(testPage, testInfo, "grid-touch-tablet");
      await testPage.setViewportSize({ width: 393, height: 851 });
      await expect(testPage.getByTestId("thread-swipe-cue")).toHaveText("2/3");
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      expect((await captureThreadSettings(apiClient)).thread_views[0].layout).toBe("grid");
      await assertNoHorizontalOverflow(testPage, "phone Grid fallback after tablet resize");
    } finally {
      await apiClient.saveUserSettings(original);
    }
  });
  test("reaches the deck from the drawer and pages one full-width column", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      AGENT_TITLE,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await openTaskSession(testPage, AGENT_TITLE);
    await waitForLatestSessionDone(apiClient, task.id, 1, `agent turn for ${AGENT_TITLE}`);

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.viewOptionsButton.click();
    const menu = testPage.getByRole("dialog", { name: "View options" });
    await menu.getByRole("radio", { name: "Threads", exact: true }).click();
    await expect(testPage).toHaveURL(/\/threads/);

    const column = testPage.getByTestId(`thread-column-${task.id}`);
    await expect(column).toBeVisible();
    await expect(column).toContainText(AGENT_TITLE);
    expect(
      await column
        .locator("header")
        .getByTestId(/^thread-status-/)
        .ariaSnapshot(),
    ).toBe("");

    // The phone layout pages the deck: one column fills the viewport rather
    // than shrinking several into an unreadable row.
    const viewportWidth = testPage.viewportSize()?.width ?? 0;
    const columnWidth = (await column.boundingBox())?.width ?? 0;
    expect(viewportWidth).toBeGreaterThan(0);
    // @covers AC-UI-THREADS-DECK-003.8
    expect(columnWidth).toBeGreaterThanOrEqual(viewportWidth - 2);
    expect(columnWidth).toBeLessThanOrEqual(viewportWidth);
    await expect(testPage.getByTestId("thread-swipe-cue")).toHaveCount(0);

    const viewControl = testPage.getByTestId("mobile-topbar-page-context");
    await testPage.setViewportSize({ width: 820, height: 1180 });
    const tabletViewControl = testPage.getByTestId("threads-mobile-view-trigger");
    await expect(tabletViewControl).toBeVisible();
    await expect(tabletViewControl.getByText("Threads", { exact: true })).toHaveCount(0);
    await expect(column.getByTestId("thread-picker-trigger")).toHaveCount(0);
    expect((await tabletViewControl.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await testPage.setViewportSize({ width: 360, height: 740 });
    await expect(viewControl.getByText("Threads", { exact: true })).toBeVisible();
    await expect(column.getByTestId("thread-picker-trigger")).toBeVisible();
  });

  // @covers AC-UI-THREADS-DECK-003.9, AC-UI-THREADS-DECK-003.10, AC-UI-THREADS-DECK-003.11, AC-UI-THREADS-DECK-003.12
  test("chooses a thread from its title and keeps narrow chat controls contained", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const titles = [
      "Review checkout accessibility across keyboard and touch",
      "Investigate a very long payment reconciliation identifier",
      "Prepare the release notes",
    ];
    const tasks = [];
    for (const title of titles) {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        title,
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      await openTaskSession(testPage, title);
      await waitForLatestSessionDone(apiClient, task.id, 1, `agent turn for ${title}`);
      const { sessions } = await apiClient.listTaskSessions(task.id);
      const session = sessions.find((item) => item.is_primary);
      if (!session) throw new Error(`No primary session for ${title}`);
      await apiClient.seedSessionMessage(session.id, {
        type: "message",
        content: `Findings for ${title}.\n\n\`\`\`text\n${"reconciliation_".repeat(30)}\n\`\`\``,
      });
      tasks.push(task);
    }

    await testPage.goto(`/threads?taskId=${tasks[0].id}`);
    await testPage.setViewportSize({ width: 360, height: 740 });
    const board = testPage.getByTestId("threads-board");
    const firstColumn = testPage.getByTestId(`thread-column-${tasks[0].id}`);
    const firstPicker = firstColumn.getByTestId("thread-picker-trigger");
    await expect(firstPicker).toBeVisible();
    await expectSwipeCue(testPage, firstColumn, 3);
    expect((await firstColumn.locator("header").first().boundingBox())!.height).toBeLessThanOrEqual(
      112,
    );
    const titleLines = await firstColumn.getByTestId("thread-mobile-title").evaluate((element) => {
      return (
        element.getBoundingClientRect().height / parseFloat(getComputedStyle(element).lineHeight)
      );
    });
    expect(titleLines).toBeCloseTo(2, 1);
    const viewControl = testPage.getByTestId("mobile-topbar-page-context");
    const pageLabel = await viewControl.getByText("Threads", { exact: true }).boundingBox();
    const viewLabel = await viewControl.getByText("E2E Workspace", { exact: true }).boundingBox();
    expect(pageLabel!.y).toBeGreaterThanOrEqual(viewLabel!.y + viewLabel!.height);
    await firstPicker.tap();
    const picker = testPage.getByRole("dialog", { name: "Choose thread", exact: true });
    await expect(picker).toBeVisible();
    await expect(picker.getByTestId(/^thread-picker-row-/)).toHaveCount(3);
    await picker.getByTestId(`thread-picker-row-${tasks[2].id}`).tap();
    await expect(picker).toBeHidden();

    const selected = testPage.getByTestId(`thread-column-${tasks[2].id}`);
    const selectedPicker = selected.getByTestId("thread-picker-trigger");
    await expect(selectedPicker).toBeFocused();
    await expectSwipeCue(testPage, selected, 3);
    await expect(selected.getByTestId("session-chat")).toBeVisible();
    await expect(board.getByTestId("session-chat")).toHaveCount(1);
    await expect
      .poll(async () => {
        const deckBox = await board.boundingBox();
        const columnBox = await selected.boundingBox();
        return Math.abs((columnBox?.x ?? -100) - (deckBox?.x ?? 0));
      })
      .toBeLessThanOrEqual(1);

    await selectedPicker.tap();
    await expect(picker.getByTestId(`thread-picker-row-${tasks[2].id}`)).toHaveAttribute(
      "aria-current",
      "true",
    );
    await testPage.keyboard.press("Escape");
    await expect(picker).toBeHidden();
    await expect(selectedPicker).toBeFocused();

    await testPage.setViewportSize({ width: 360, height: 740 });
    const viewPicker = testPage.getByTestId("mobile-topbar-page-context");
    const menu = testPage.getByTestId("app-nav-trigger");
    for (const control of [viewPicker, menu, selected.getByTestId("thread-picker-trigger")]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(360);
      expect(
        await control.evaluate((element) => {
          const rect = element.getBoundingClientRect();
          return element.contains(
            document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
          );
        }),
      ).toBe(true);
    }
    await expect(testPage.getByTestId("mobile-topbar-action-strip")).toHaveCount(0);
    const chat = selected.getByTestId("session-chat");
    expect(await chat.evaluate((element) => element.scrollWidth <= element.clientWidth + 1)).toBe(
      true,
    );
    await assertNoHorizontalOverflow(testPage, "full-width phone Threads");

    await menu.tap();
    await expect(testPage.getByRole("dialog", { name: "Menu", exact: true })).toBeVisible();
    await expect(testPage.getByRole("link", { name: "Stats", exact: true })).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByRole("dialog", { name: "Menu", exact: true })).toBeHidden();

    const columnIds = await board
      .locator("[data-thread-column-id]")
      .evaluateAll((columns) =>
        columns.map((column) => column.getAttribute("data-thread-column-id")),
      );
    const selectedIndex = columnIds.indexOf(tasks[2].id);
    expect(selectedIndex).toBeGreaterThanOrEqual(0);
    const hasNextThread = selectedIndex < columnIds.length - 1;
    const scrollEnd = await board.evaluateHandle((element) => {
      const state = { complete: false };
      element.addEventListener(
        "scrollend",
        () => {
          state.complete = true;
        },
        { once: true },
      );
      return state;
    });
    try {
      if (hasNextThread) await swipeDeckLeft(testPage);
      else await swipeDeckRight(testPage);
      await expect.poll(() => scrollEnd.evaluate((state) => state.complete)).toBe(true);
    } finally {
      await scrollEnd.dispose();
    }
    const settledIndex = await board.evaluate((element) =>
      Math.round(element.scrollLeft / element.clientWidth),
    );
    if (hasNextThread) expect(settledIndex).toBeGreaterThan(selectedIndex);
    else expect(settledIndex).toBeLessThan(selectedIndex);
    const settledTaskId = columnIds[settledIndex];
    expect(settledTaskId).toBeTruthy();
    const activeColumn = board.getByTestId(`thread-column-${settledTaskId}`);
    await expect(selected.getByTestId("session-chat")).toHaveCount(0);
    await expect(activeColumn.getByTestId("session-chat")).toHaveCount(1);
    await expect(board.getByTestId("session-chat")).toHaveCount(1);
    await expect
      .poll(() =>
        board.evaluate((element) => {
          const page = element.scrollLeft / element.clientWidth;
          return Math.abs(page - Math.round(page));
        }),
      )
      .toBeLessThanOrEqual(0.01);
    await expectSwipeCue(testPage, activeColumn, 3);
    await testPage.setViewportSize({ width: 820, height: 1180 });
    await expect(testPage.getByTestId("thread-swipe-cue")).toHaveCount(0);
    await testPage.setViewportSize({ width: 360, height: 740 });
    await expect(activeColumn.getByTestId("session-chat")).toHaveCount(1);
    await expect(board.getByTestId("session-chat")).toHaveCount(1);
    await expectSwipeCue(testPage, activeColumn, 3);
  });

  test("keeps home, status, Quick Chat, and terminal reachable from the menu", async ({
    testPage,
    apiClient,
  }) => {
    await apiClient.saveUserSettings({ app_status_bar_enabled: true });
    await testPage.goto("/threads");
    await expect(testPage.getByTestId("thread-swipe-cue")).toHaveCount(0);
    const trigger = testPage.getByTestId("app-nav-trigger");
    const menu = testPage.getByRole("dialog", { name: "Menu", exact: true });
    await trigger.tap();
    await expect(menu.getByRole("link", { name: "Home", exact: true })).toBeVisible();
    await expect(menu.getByTestId("mobile-home-status-button")).toBeVisible();
    const quickChat = menu.getByTestId("mobile-quick-chat-button");
    const terminal = menu.getByTestId("mobile-quick-terminal-button");
    await waitForFiniteAnimations(menu);
    for (const action of [quickChat, terminal]) {
      await expect(action).toBeVisible();
      expect((await action.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    }
    await quickChat.tap();
    await expect(menu).toBeHidden();
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat", exact: true });
    await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible();
    await dialog.getByTestId("quick-chat-close").tap();
    await expect(dialog).toBeHidden();
    await trigger.tap();
    await terminal.tap();
    await expect(menu).toBeHidden();
    try {
      await expect(dialog.getByTestId("quick-terminal-tab-panel")).toBeVisible();
    } finally {
      await closeQuickTerminalTab(testPage, dialog.getByTestId("quick-terminal-tab"));
    }
    await expect(dialog.getByTestId("quick-terminal-tab")).toHaveCount(0);
    await expect(dialog).toBeHidden();
  });

  test("uses a bounded native picker for the selected session on phone", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const target = await seedSecondaryClarificationTask(
      apiClient,
      seedData,
      "Mobile threads multi-session target",
    );
    const capture = attachGatewayTrafficCapture(testPage);
    await testPage.goto(`/threads?taskId=${target.id}&sessionId=${target.clarificationSessionId}`);

    const board = testPage.getByTestId("threads-board");
    const column = testPage.getByTestId(`thread-column-${target.id}`);
    await expect(board).toBeVisible();
    await expect(column).toBeVisible();
    const picker = column.getByTestId("thread-session-picker-trigger");
    await expect(picker).toBeVisible();
    await expect
      .poll(() => sentSessionIds(capture.frames, "session.subscribe"), {
        timeout: 30_000,
        message: "mobile Threads did not subscribe the deep-linked session",
      })
      .toContain(target.clarificationSessionId);
    expect(sentSessionIds(capture.frames, "session.subscribe")).not.toContain(
      target.primarySessionId,
    );
    await expect(column.getByTestId("session-chat")).toHaveCount(1);

    await picker.tap();
    const sheet = testPage.getByRole("dialog", { name: "Select session" });
    await expect(sheet).toBeVisible();
    const sheetContent = testPage.getByTestId("thread-session-picker-sheet");
    await expect(sheetContent).toBeVisible();
    await expect
      .poll(() => sheet.getByTestId(/^thread-session-row-/).count(), {
        timeout: 15_000,
        message: "mobile session picker did not load every task session",
      })
      .toBe(2);
    await expect(
      sheet.getByTestId(`thread-session-row-${target.clarificationSessionId}`),
    ).toHaveAttribute("aria-current", "true");
    const primaryRow = sheet.getByTestId(`thread-session-row-${target.primarySessionId}`);
    const primaryRowBox = await primaryRow.boundingBox();
    expect(primaryRowBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(await sheetContent.evaluate((element) => element.className)).toContain(
      "safe-area-inset-bottom",
    );

    await primaryRow.tap();
    await expect(sheet).toBeHidden();
    await expect
      .poll(() => sentSessionIds(capture.frames, "session.subscribe"), {
        timeout: 30_000,
        message: "mobile picker did not activate the primary session",
      })
      .toContain(target.primarySessionId);
    await expect
      .poll(() => sentSessionIds(capture.frames, "session.unsubscribe"), {
        timeout: 30_000,
        message: "mobile picker did not release the sibling session",
      })
      .toContain(target.clarificationSessionId);
    await expect(column.getByTestId("session-chat")).toHaveCount(1);
    await assertNoHorizontalOverflow(testPage, "mobile Threads session picker");
  });

  test("switches and edits saved views in one native drawer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const firstTask = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile saved view first work",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    const secondTask = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile saved view second work",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await openTaskSession(testPage, "Mobile saved view first work");
    await waitForLatestSessionDone(apiClient, firstTask.id, 1, "first saved view agent turn");
    await openTaskSession(testPage, "Mobile saved view second work");
    await waitForLatestSessionDone(apiClient, secondTask.id, 1, "second saved view agent turn");

    await testPage.goto("/threads");
    const trigger = testPage.getByTestId("mobile-topbar-page-context");
    await expect(trigger).toBeVisible();
    await trigger.tap();

    const drawer = testPage.getByTestId("threads-mobile-view-drawer");
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId("threads-mobile-view-list")).toBeVisible();
    await drawer.getByTestId("threads-mobile-new-view").tap();

    const editor = drawer.getByTestId("threads-view-editor");
    await expect(editor).toBeVisible();
    await expect(editor.getByTestId("threads-max-columns")).toHaveValue("5");
    await editor.getByTestId("threads-scope-select").tap();
    await testPage.getByRole("option", { name: "Selected tasks", exact: true }).tap();
    await editor.getByTestId("threads-open-task-picker").tap();
    await expect(drawer.getByTestId("threads-task-picker")).toBeVisible();
    await drawer.getByTestId("threads-task-picker-search").fill("Mobile saved");
    await expect(drawer.getByTestId("threads-task-picker-row")).toHaveCount(2);
    await expect(
      drawer
        .getByTestId("threads-task-picker-row")
        .first()
        .getByRole("img", { name: "Turn finished, awaiting instruction" }),
    ).toBeVisible();
    await expect(
      drawer.getByTestId("threads-task-picker-row").first().getByTestId("threads-task-picker-step"),
    ).toHaveText("Review");
    await drawer.getByTestId("threads-task-picker-select-all").tap();
    const row = drawer.getByTestId("threads-task-picker-row").first();
    const rowBox = await row.boundingBox();
    expect(rowBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await drawer.getByTestId("threads-task-picker-back").tap();
    await expect(editor).toBeVisible();

    await editor.getByTestId("threads-filter-add").tap();
    await editor.getByTestId("threads-filter-dimension").tap();
    await testPage.getByRole("option", { name: "Title", exact: true }).tap();
    await editor.getByTestId("threads-filter-value").fill("Mobile saved view");
    await editor.getByTestId("threads-sort-select").tap();
    const titleSort = testPage.getByRole("option", { name: "Title", exact: true });
    await expect(titleSort).toContainText("alphabetical");
    await titleSort.tap();
    await editor.getByTestId("threads-max-columns").fill("1");

    const savedViewResponse = testPage.waitForResponse((response) => {
      const request = response.request();
      if (
        !response.ok() ||
        request.method() !== "PATCH" ||
        !request.url().includes("/api/v1/user/settings")
      ) {
        return false;
      }
      const payload = request.postDataJSON() as {
        thread_view_draft?: unknown;
        thread_views?: Array<{ max_columns?: number | null }>;
      } | null;
      return (
        payload?.thread_view_draft === null &&
        payload.thread_views?.some((view) => view.max_columns === 1) === true
      );
    });
    await editor.getByTestId("threads-view-save").tap();
    await savedViewResponse;

    await drawer.getByTestId("threads-mobile-view-back").tap();
    await drawer
      .locator('[data-testid^="threads-mobile-view-option-"]')
      .filter({ hasText: "New view" })
      .tap();
    const board = testPage.getByTestId("threads-board");
    await expect(board.locator("[data-thread-column-id]")).toHaveCount(1);

    await testPage.reload();
    await expect(testPage.getByTestId("mobile-topbar-page-context")).toContainText("Threads");
    await expect(
      testPage.getByTestId("threads-board").locator("[data-thread-column-id]"),
    ).toHaveCount(1);

    const reloadedTrigger = testPage.getByTestId("mobile-topbar-page-context");
    await reloadedTrigger.tap();
    const reloadedDrawer = testPage.getByTestId("threads-mobile-view-drawer");
    await reloadedDrawer.getByTestId("threads-mobile-view-option-view-all-threads").tap();
    await expect(
      testPage.getByTestId("threads-board").locator("[data-thread-column-id]"),
    ).toHaveCount(2);

    const drawerAfterSwitch = testPage.getByTestId("threads-mobile-view-drawer");
    await expect(drawerAfterSwitch).toBeHidden();
    await expect(reloadedTrigger).toBeFocused();

    // The settings list remains a native touch surface after the saved view
    // round trip. Reopen it to validate the same geometry and safe-area
    // contract used by the editor and picker pages.
    await reloadedTrigger.tap();
    const geometryDrawer = testPage.getByTestId("threads-mobile-view-drawer");
    await expect(geometryDrawer).toBeVisible();
    await expect(geometryDrawer.getByTestId("threads-mobile-view-list")).toBeVisible();
    await waitForFiniteAnimations(geometryDrawer);
    const buttons = geometryDrawer.locator("button:visible");
    const buttonCount = await buttons.count();
    for (let index = 0; index < buttonCount; index += 1) {
      await expectTouchControl(buttons.nth(index));
    }
    await assertNoHorizontalOverflow(testPage, "mobile Threads saved views");
    await expect(testPage.getByTestId("mobile-home-menu-scroll")).toHaveClass(
      /safe-area-inset-bottom/,
    );

    await geometryDrawer.getByTestId("threads-mobile-view-option-view-all-threads").tap();
    await expect(geometryDrawer).toBeHidden();
    await expect(reloadedTrigger).toBeFocused();
  });

  // @covers AC-UI-THREADS-SAVED-VIEWS-003.14, AC-UI-THREADS-SAVED-VIEWS-003.18
  test("offers Selection order and numbers picked tasks in the native drawer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const { settings } = await apiClient.getUserSettings();
    previousViewSettings = {
      thread_views: settings.thread_views ?? [],
      thread_active_view_id: settings.thread_active_view_id ?? "view-all-threads",
      thread_view_draft: settings.thread_view_draft ?? null,
    };
    const titles = ["Mobile selection first work", "Mobile selection second work"];
    for (const title of titles) {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        title,
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      await openTaskSession(testPage, title);
      await waitForLatestSessionDone(apiClient, task.id, 1, `agent turn for ${title}`);
    }

    await testPage.goto("/threads");
    await testPage.getByTestId("mobile-topbar-page-context").tap();
    const drawer = testPage.getByTestId("threads-mobile-view-drawer");
    await drawer.getByTestId("threads-mobile-new-view").tap();
    const editor = drawer.getByTestId("threads-view-editor");
    await expect(editor).toBeVisible();

    await editor.getByTestId("threads-sort-select").tap();
    await expect(testPage.getByRole("option", { name: "Selection order" })).toHaveCount(0);
    await testPage.getByRole("option", { name: "Attention" }).tap();

    await editor.getByTestId("threads-scope-select").tap();
    await testPage.getByRole("option", { name: "Selected tasks", exact: true }).tap();
    await editor.getByTestId("threads-sort-select").tap();
    await testPage.getByRole("option", { name: "Selection order" }).tap();
    await expect(editor.getByTestId("threads-sort-select")).toContainText("Selection order");

    await editor.getByTestId("threads-open-task-picker").tap();
    const picker = drawer.getByTestId("threads-task-picker");
    await expect(picker).toBeVisible();
    const pickerRow = (title: string) =>
      picker.getByTestId("threads-task-picker-row").filter({ hasText: title });
    await pickerRow(titles[1]).getByTestId("threads-task-picker-checkbox").tap();
    await pickerRow(titles[0]).getByTestId("threads-task-picker-checkbox").tap();
    await expect(pickerRow(titles[1]).getByTestId("threads-task-picker-position")).toHaveText("1");
    await expect(pickerRow(titles[0]).getByTestId("threads-task-picker-position")).toHaveText("2");
    const rowBox = await pickerRow(titles[0]).boundingBox();
    expect(rowBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await assertNoHorizontalOverflow(testPage, "mobile Threads selection order picker");
  });

  test("confirms deletion of a saved view inside the native drawer", async ({
    testPage,
    apiClient,
  }, testInfo) => {
    await testPage.setViewportSize({ width: 393, height: 640 });
    const { settings } = await apiClient.getUserSettings();
    previousViewSettings = {
      thread_views: settings.thread_views ?? [],
      thread_active_view_id: settings.thread_active_view_id ?? "view-all-threads",
      thread_view_draft: settings.thread_view_draft ?? null,
    };
    const baseView = {
      task_scope: { mode: "all", task_ids: [] },
      filters: [],
      sort: { key: "attention", direction: "asc" },
      max_columns: null,
    };
    const seedResponse = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      thread_views: [
        { ...baseView, id: "view-all-threads", name: "All threads" },
        { ...baseView, id: "view-release", name: "Release threads" },
      ],
      thread_active_view_id: "view-release",
      thread_view_draft: null,
    });
    expect(seedResponse.ok).toBe(true);
    await testPage.goto("/threads");

    const trigger = testPage.getByTestId("mobile-topbar-page-context");
    await expect(trigger).toContainText("Threads");
    await trigger.tap();
    const drawer = testPage.locator('[data-slot="drawer-content"]');
    await expect(drawer.getByTestId("threads-mobile-view-drawer")).toContainText("Release threads");
    await drawer.getByTestId("threads-mobile-view-settings").tap();
    const editor = drawer.getByTestId("threads-view-editor");
    // Invalid input stays local; a valid persisted draft intentionally hides Delete.
    await editor.getByTestId("threads-max-columns").fill("0");
    await expect(editor.getByTestId("threads-max-columns")).toHaveAttribute("aria-invalid", "true");
    await editor.getByTestId("threads-view-delete").scrollIntoViewIfNeeded();
    const scrollRegion = drawer.getByTestId("mobile-home-menu-scroll");
    const scrollTop = await scrollRegion.evaluate((element) => element.scrollTop);
    expect(scrollTop).toBeGreaterThan(0);
    await waitForFiniteAnimations(drawer);
    const originalBox = await requireBox(drawer, "view editor");
    const drawerId = await drawer.getAttribute("id");
    await editor.getByTestId("threads-view-delete").tap();
    const confirmation = drawer.getByTestId("saved-task-view-delete-confirmation");
    await expect(confirmation).toHaveAccessibleName("Delete Release threads?");
    await expect(testPage.locator('[role="dialog"]:visible')).toHaveCount(1);
    // @covers AC-UI-MOBILE-CONFIRMATION-002.4
    const compactBox = await expectContentSizedBottomConfirmation(drawer, confirmation);
    const viewportHeight = testPage.viewportSize()!.height;
    expect(compactBox.height).toBeLessThan(viewportHeight * 0.6);
    await expect(drawer).toHaveAttribute("id", drawerId!);
    await expect(testPage.getByText("Kandev update available", { exact: true })).toBeHidden();
    await testPage.screenshot({ path: testInfo.outputPath("compact-view-confirmation.png") });
    await testInfo.attach("confirmation bounds", {
      body: JSON.stringify({
        editor: originalBox,
        confirmation: compactBox,
        viewportHeight,
        drawerScroll: await drawer.evaluate((element) => ({
          top: element.scrollTop,
          height: element.scrollHeight,
          clientHeight: element.clientHeight,
        })),
      }),
      contentType: "application/json",
    });
    await expectContentSizedBottomConfirmation(drawer, confirmation);
    for (const action of await confirmation.getByRole("button").all()) {
      const box = await action.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    }
    await confirmation.getByRole("button", { name: "Cancel" }).tap();
    await expect(drawer).toBeVisible();
    await waitForFiniteAnimations(drawer);
    expect((await requireBox(drawer, "restored view editor")).height).toBeCloseTo(
      originalBox.height,
      0,
    );
    await expect(editor.getByTestId("threads-view-delete")).toBeFocused();
    expect(await scrollRegion.evaluate((element) => element.scrollTop)).toBe(scrollTop);
    await expect(editor.getByTestId("threads-max-columns")).toHaveValue("0");
    await expect(editor.getByTestId("threads-max-columns")).toHaveAttribute("aria-invalid", "true");

    await editor.getByTestId("threads-view-delete").tap();
    const deletedViewResponse = testPage.waitForResponse(
      (response) =>
        response.ok() &&
        response.request().method() === "PATCH" &&
        response.url().includes("/api/v1/user/settings"),
    );
    await drawer
      .getByTestId("saved-task-view-delete-confirmation")
      .getByRole("button", { name: "Delete Release threads" })
      .tap();
    await deletedViewResponse;
    await expect(drawer).toBeHidden();
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.thread_active_view_id)
      .toBe("view-all-threads");
    await expect(trigger).toBeFocused();
    await trigger.tap();
    await expect(drawer.getByTestId("threads-mobile-view-list")).toBeVisible();
    await expect(drawer.getByTestId("threads-view-editor")).toHaveCount(0);
  });
});
