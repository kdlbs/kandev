import { test, expect } from "../../fixtures/test-base";
import { closeModelConfigSheetIfOpen } from "../../helpers/model-config-sheet";
import { holdCancellationSettlement } from "../../helpers/cancellation-observation";
import { assertNoHorizontalOverflow } from "../../helpers/session-stream-overload";
import { seedSecondaryClarificationTask } from "../../helpers/clarification";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { watchWs } from "../../helpers/causal-waits";
import {
  answerLongThreadQuestion,
  expectThreadQuestionSubmitted,
  reachQuestionTarget,
  seedLongThreadQuestion,
  threadDeckGeometry,
} from "./threads-clarification-helpers";
import {
  captureThreadSettings,
  capturePresentation,
  seedThreadPresentation,
  startPresentationThread,
} from "./threads-presentation-helpers";

for (const short of [false, true]) {
  // @covers AC-UI-THREADS-DECK-004.6, AC-UI-THREADS-DECK-004.7, AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.7, AC-UI-THREADS-DECK-005.8
  test(`scrolls and submits a long required question by touch (${short ? "short phone" : "Pixel 5"})`, async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    const original = await captureThreadSettings(apiClient);
    try {
      if (short) await testPage.setViewportSize({ width: 393, height: 500 });
      const { task } = await seedLongThreadQuestion(apiClient, seedData);
      await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
      await testPage.goto(`/threads?taskId=${task.id}`);
      const board = testPage.getByTestId("threads-board");
      const tile = testPage.getByTestId(`thread-column-${task.id}`);
      await expect(board).toHaveAttribute("data-layout", "columns");
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      await expect(tile.getByTestId("clarification-option")).toHaveCount(3);
      await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
      await expect(board.getByTestId("collapse-composer")).toHaveCount(0);
      expect(
        (await tile.locator(".chat-message-list").boundingBox())!.height,
      ).toBeGreaterThanOrEqual(79);
      const baseline = await threadDeckGeometry(testPage);
      await capturePresentation(testPage, testInfo, "phone-long-question-before");
      await answerLongThreadQuestion(testPage, tile, "touch", testInfo);
      await expectThreadQuestionSubmitted(apiClient, task.session_id!, tile);
      expect(await threadDeckGeometry(testPage)).toEqual(baseline);
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
      const tileBox = (await tile.boundingBox())!;
      expect(tileBox.y + tileBox.height).toBeLessThanOrEqual(testPage.viewportSize()!.height);
      await assertNoHorizontalOverflow(testPage, "phone long question submitted");
      await capturePresentation(testPage, testInfo, "phone-long-question-submitted");

      await testPage.setViewportSize({ width: 767, height: 1100 });
      await expect(board).toHaveAttribute("data-layout", "columns");
      await expect(board.getByTestId("session-chat")).toHaveCount(1);
      await testPage.setViewportSize({ width: 768, height: 1100 });
      await expect(board).toHaveAttribute("data-layout", "grid");
      await expect(board.getByTestId("session-chat")).toHaveCount(2);
      await expect(board.getByTestId("collapse-composer")).toHaveCount(0);
      expect((await captureThreadSettings(apiClient)).thread_views[0]).toMatchObject({
        layout: "grid",
        auto_hide_composer: true,
      });
      await assertNoHorizontalOverflow(testPage, "phone to tablet boundary");
    } finally {
      await apiClient.saveUserSettings(original);
    }
  });
}

// @covers AC-UI-THREADS-DECK-004.6, AC-UI-THREADS-DECK-005.7, AC-UI-THREADS-DECK-005.8, AC-UI-THREADS-DECK-005.10
test("keeps the touch composer visible and restores drafts through single-chat navigation", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);
  const original = await captureThreadSettings(apiClient);
  try {
    const first = await startPresentationThread(apiClient, seedData, "A touch composer");
    const second = await startPresentationThread(apiClient, seedData, "B touch composer");
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    await testPage.goto("/threads");
    const board = testPage.getByTestId("threads-board");
    const a = testPage.getByTestId(`thread-column-${first.id}`);
    const b = testPage.getByTestId(`thread-column-${second.id}`);
    const editor = a.getByTestId("chat-input-editor");
    await expect(editor).toBeVisible();
    await expect(board.getByTestId("session-chat")).toHaveCount(1);
    await expect(board.getByTestId("collapse-composer")).toHaveCount(0);
    await editor.tap();
    await editor.fill("My mobile draft");
    await a.getByTestId("thread-picker-trigger").tap();
    await testPage.getByTestId(`thread-picker-row-${second.id}`).tap();
    await expect(testPage.getByRole("dialog", { name: "Choose thread", exact: true })).toBeHidden();
    await waitForFiniteAnimations(testPage.locator("body"));
    await expect(a.getByTestId("session-chat")).toHaveCount(0);
    await expect(b.getByTestId("chat-input-editor")).toBeVisible();
    await b.getByTestId("thread-picker-trigger").tap();
    await testPage.getByTestId(`thread-picker-row-${first.id}`).tap();
    await expect(testPage.getByRole("dialog", { name: "Choose thread", exact: true })).toBeHidden();
    await waitForFiniteAnimations(testPage.locator("body"));
    await expect(testPage.getByTestId("thread-swipe-cue")).toHaveText("1/2");
    await expect(b.getByTestId("session-chat")).toHaveCount(0);
    await expect(editor).toHaveText("My mobile draft");
    await testPage.setViewportSize({ width: 393, height: 500 });
    await expect(editor).toBeVisible();
    expect((await a.locator(".chat-message-list").boundingBox())!.height).toBeGreaterThanOrEqual(
      79,
    );
    const send = a.getByTestId("submit-message-button");
    expect((await send.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await send.tap();
    await expect(
      a.locator(".chat-message-list").getByText("My mobile draft", { exact: true }),
    ).toBeVisible();
    await expect(editor).toBeEmpty();
    await assertNoHorizontalOverflow(testPage, "short phone composer after sending");
    await capturePresentation(testPage, testInfo, "phone-visible-composer-short-height");
    await testPage.setViewportSize({ width: 900, height: 1100 });
    await expect(board).toHaveAttribute("data-layout", "grid");
    await expect(a.getByTestId("chat-input-editor")).toBeVisible();
    await expect(b.getByTestId("chat-input-editor")).toBeVisible();
    await expect(board.getByTestId("collapse-composer")).toHaveCount(0);
    expect((await captureThreadSettings(apiClient)).thread_views[0].auto_hide_composer).toBe(true);
    await capturePresentation(testPage, testInfo, "tablet-visible-composers");
    await assertNoHorizontalOverflow(testPage, "touch tablet visible composers");
  } finally {
    await apiClient.saveUserSettings(original);
  }
});

// @covers AC-UI-THREADS-DECK-005.4, AC-UI-THREADS-DECK-005.8
test("keeps required answers reachable above a short mobile viewport", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const original = await captureThreadSettings(apiClient);
  try {
    const task = await seedSecondaryClarificationTask(apiClient, seedData, "Touch required answer");
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    await testPage.setViewportSize({ width: 393, height: 500 });
    await testPage.goto(`/threads?taskId=${task.id}&sessionId=${task.clarificationSessionId}`);
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const question = tile.getByTestId("clarification-overlay-container");
    await expect(question).toBeVisible();
    const sizeToggle = tile.getByTestId("clarification-panel-size-toggle");
    await expect(sizeToggle).toBeVisible();
    const sizeBox = await sizeToggle.boundingBox();
    if (!sizeBox) throw new Error("phone clarification sizing control is missing");
    expect(sizeBox.height).toBeGreaterThanOrEqual(44);
    expect(sizeBox.width).toBeGreaterThanOrEqual(44);
    const answer = question.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" });
    await expect(answer).toBeVisible();
    expect((await answer.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect((await tile.locator(".chat-message-list").boundingBox())!.height).toBeGreaterThanOrEqual(
      79,
    );
    await answer.tap();
    await question.getByTestId("clarification-custom-submit").tap();
    await expect(question).toHaveCount(0);
    await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
    await expect(testPage.getByTestId("session-chat")).toHaveCount(1);
    await assertNoHorizontalOverflow(testPage, "short phone required answer");
  } finally {
    await apiClient.saveUserSettings(original);
  }
});

test("keeps clarification sizing controls touch-sized on a coarse-pointer tablet", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const original = await captureThreadSettings(apiClient);
  try {
    const task = await seedSecondaryClarificationTask(
      apiClient,
      seedData,
      "Tablet sizing controls",
    );
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    await testPage.setViewportSize({ width: 900, height: 1100 });
    await testPage.goto(`/threads?taskId=${task.id}&sessionId=${task.clarificationSessionId}`);
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    await expect(tile.getByTestId("clarification-overlay-container")).toBeVisible();
    expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);

    const sizeToggle = tile.getByTestId("clarification-panel-size-toggle");
    await expect(sizeToggle).toHaveCount(1);
    const box = await sizeToggle.boundingBox();
    if (!box) throw new Error("the size toggle is missing on the coarse-pointer tablet");
    expect(box.height).toBeGreaterThanOrEqual(44);
    expect(box.width).toBeGreaterThanOrEqual(44);
  } finally {
    await apiClient.saveUserSettings(original);
  }
});

// @covers AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.8
test("uses the Threads footer as the sole scroll owner when a short phone exhausts the question budget", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);
  const original = await captureThreadSettings(apiClient);
  try {
    await testPage.setViewportSize({ width: 393, height: 320 });
    const { task } = await seedLongThreadQuestion(apiClient, seedData);
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    // The clarification renders only after the thread's history response lands.
    const messagesLoaded = watchWs(testPage).waitForResponse("message.list", {
      requestWhere: (payload) => payload.session_id === task.session_id,
    });
    await testPage.goto(`/threads?taskId=${task.id}`);
    await messagesLoaded;

    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const question = tile.getByTestId("clarification-overlay-container");
    const footer = tile.getByTestId("thread-footer-allocation");
    const inner = tile.getByTestId("clarification-scroll-region");
    await expect(question).toBeVisible();
    await expect(question).toHaveAttribute("data-scroll-owner", "thread-footer");
    await expect(inner).toHaveCSS("overflow-y", "visible");
    await expect
      .poll(() => footer.evaluate((el) => el.scrollHeight - el.clientHeight))
      .toBeGreaterThan(0);
    await inner.scrollIntoViewIfNeeded();
    await answerLongThreadQuestion(testPage, tile, "touch", testInfo);
    await expectThreadQuestionSubmitted(apiClient, task.session_id!, tile);
  } finally {
    await apiClient.saveUserSettings(original);
  }
});

// @covers AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.8
test("drops expanded height in the footer fallback and restores it with host space", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);
  const original = await captureThreadSettings(apiClient);
  try {
    await testPage.setViewportSize({ width: 393, height: 1100 });
    const { task } = await seedLongThreadQuestion(apiClient, seedData);
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    await testPage.goto(`/threads?taskId=${task.id}`);

    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const question = tile.getByTestId("clarification-overlay-container");
    const footer = tile.getByTestId("thread-footer-allocation");
    const inner = tile.getByTestId("clarification-scroll-region");
    await expect(question).toBeVisible();
    await expect(question).toHaveAttribute("data-scroll-owner", "clarification-panel");
    const hostBeforeExpand = Number(await question.getAttribute("data-host-max-height"));
    expect(hostBeforeExpand).toBeGreaterThan(120);
    const sizeToggle = tile.getByTestId("clarification-panel-size-toggle");
    await expect(sizeToggle).toBeVisible();
    await sizeToggle.tap();
    await expect(sizeToggle).toHaveAttribute("aria-label", "Restore");
    await expect
      .poll(() =>
        question.evaluate((element) => {
          const host = Number((element as HTMLElement).dataset.hostMaxHeight);
          return Math.abs(element.getBoundingClientRect().height - host) <= 1;
        }),
      )
      .toBe(true);

    await testPage.setViewportSize({ width: 393, height: 320 });
    await expect(question).toHaveAttribute("data-scroll-owner", "thread-footer");
    await expect
      .poll(() => question.evaluate((element) => (element as HTMLElement).style.height))
      .toBe("");
    await expect(inner).toHaveCSS("overflow-y", "visible");
    await expect
      .poll(() => footer.evaluate((element) => element.scrollHeight - element.clientHeight))
      .toBeGreaterThan(0);
    const questionOptionLabels = testPage.getByTestId("clarification-option-label");
    const sqliteLabel = questionOptionLabels.getByText("SQLite", { exact: true });
    const lastOption = tile.getByTestId("clarification-option").filter({ has: sqliteLabel });
    await reachQuestionTarget(testPage, tile, lastOption, "touch");

    await testPage.setViewportSize({ width: 393, height: 1100 });
    await expect(question).toHaveAttribute("data-scroll-owner", "clarification-panel");
    await expect
      .poll(() =>
        question.evaluate((element) => {
          const host = Number((element as HTMLElement).dataset.hostMaxHeight);
          return Math.abs(element.getBoundingClientRect().height - host) <= 1;
        }),
      )
      .toBe(true);

    await testPage.setViewportSize({ width: 393, height: 320 });
    await expect(question).toHaveAttribute("data-scroll-owner", "thread-footer");
    await expect
      .poll(() => question.evaluate((element) => (element as HTMLElement).style.height))
      .toBe("");
    await answerLongThreadQuestion(testPage, tile, "touch", testInfo);
    await expectThreadQuestionSubmitted(apiClient, task.session_id!, tile);
    await expect(question).toHaveCount(0);
    const composer = tile.getByTestId("chat-input-editor");
    await expect(composer).toBeVisible();
    await composer.scrollIntoViewIfNeeded();
    const [composerBox, tileBox] = await Promise.all([composer.boundingBox(), tile.boundingBox()]);
    expect(composerBox).not.toBeNull();
    expect(tileBox).not.toBeNull();
    expect(composerBox!.y).toBeGreaterThanOrEqual(tileBox!.y - 1);
    expect(composerBox!.y + composerBox!.height).toBeLessThanOrEqual(
      tileBox!.y + tileBox!.height + 1,
    );
  } finally {
    await apiClient.saveUserSettings(original);
  }
});

// @covers AC-UI-THREADS-DECK-005.4, AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.7
test("keeps native model, cancellation and attachment controls usable by touch", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const original = await captureThreadSettings(apiClient);
  try {
    const task = await startPresentationThread(apiClient, seedData, "Touch agent controls");
    const cancellation = await holdCancellationSettlement(testPage);
    await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
    await testPage.goto("/threads");
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const model = tile.getByTestId("model-config-trigger");
    await model.tap();
    await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
    await expect(model).toContainText("Mock Smart");
    await closeModelConfigSheetIfOpen(testPage);
    const editor = tile.getByTestId("chat-input-editor");
    await editor.fill("/slow 8s");
    await tile.getByTestId("submit-message-button").tap();
    const cancel = tile.getByTestId("cancel-agent-button");
    await expect(cancel).toBeVisible();
    expect((await cancel.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    cancellation.arm(task.session_id!);
    try {
      await cancel.tap();
      await expect.poll(cancellation.pendingObserved).toBe(true);
      await expect(cancel).toBeDisabled();
      await expect(editor).toBeVisible();
    } finally {
      cancellation.release();
    }
    await expect(cancel).toBeHidden({ timeout: 15_000 });
    await expect(tile.getByText("Turn cancelled by user", { exact: true })).toBeVisible();
    await tile.locator('input[type="file"]').setInputFiles({
      name: "touch-notes.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("Touch attachment draft"),
    });
    await expect(tile.getByText("touch-notes.txt", { exact: false })).toBeVisible();
    await expect(tile.getByTestId("submit-message-button")).toBeEnabled();
    await expect(tile.getByTestId("collapse-composer")).toHaveCount(0);
    await assertNoHorizontalOverflow(testPage, "phone composer controls and attachment");
  } finally {
    await apiClient.saveUserSettings(original);
  }
});
