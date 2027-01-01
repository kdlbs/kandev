import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { seedSecondaryClarificationTask } from "../../helpers/clarification";
import { waitForLatestSessionDone } from "../../helpers/session";
import {
  answerLongThreadQuestion,
  attachQuestionRecord,
  expectThreadQuestionSubmitted,
  questionTargetGeometry,
  seedLongThreadQuestion,
  threadDeckGeometry,
  withNativeThreadZoom,
} from "./threads-clarification-helpers";
import {
  captureThreadSettings,
  capturePresentation,
  seedThreadPresentation,
  startPresentationThread,
  type ThreadPresentationSettings,
} from "./threads-presentation-helpers";

let original: ThreadPresentationSettings;

for (const layout of ["grid", "columns"] as const) {
  test(`expands a required question within the ${layout} tile budget and retains the transcript floor`, async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 1366, height: 1100 });
    const { task } = await seedLongThreadQuestion(apiClient, seedData);
    await seedThreadPresentation(apiClient, { layout, autoHideComposer: true });
    await testPage.goto(`/threads?taskId=${task.id}`);

    const board = testPage.getByTestId("threads-board");
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const container = tile.getByTestId("clarification-overlay-container");
    const transcript = tile.locator(".chat-message-list");
    await expect(board).toHaveAttribute("data-layout", layout);
    await expect(tile.getByTestId("clarification-option")).toHaveCount(3, {
      timeout: 30_000,
    });
    await expect(container).toBeVisible();
    await expect
      .poll(() => transcript.evaluate((el) => el.getBoundingClientRect().height))
      .toBeGreaterThanOrEqual(79);

    const geometry = await container.evaluate((element) => ({
      hostMax: Number((element as HTMLElement).dataset.hostMaxHeight),
      maxHeight: Number.parseFloat((element as HTMLElement).style.maxHeight),
      viewportHeight: window.innerHeight,
    }));
    const initialCap = Math.round(geometry.viewportHeight * 0.5);
    expect(geometry.hostMax).toBeGreaterThan(0);
    expect(geometry.maxHeight).toBe(Math.min(initialCap, geometry.hostMax));
    const sizeToggle = tile.getByTestId("clarification-panel-size-toggle");
    await expect(sizeToggle).toHaveCount(1);
    await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");
    if (geometry.hostMax > initialCap) {
      await expect(sizeToggle).toBeEnabled();
      await sizeToggle.click();
      await expect(container).toHaveCSS("height", `${geometry.hostMax}px`);
      await expect(container).toHaveCSS("max-height", `${geometry.hostMax}px`);
      await expect(sizeToggle).toHaveAttribute("aria-label", "Restore");
      await expect(sizeToggle).toBeEnabled();
    } else {
      await expect(sizeToggle).toBeDisabled();
      await expect(container).toHaveCSS("max-height", `${geometry.hostMax}px`);
    }
    await expect
      .poll(() => transcript.evaluate((el) => el.getBoundingClientRect().height))
      .toBeGreaterThanOrEqual(79);
    await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
    await testInfo.attach(`threads-${layout}-clarification-expanded.png`, {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });

    if (geometry.hostMax > initialCap) {
      await sizeToggle.click();
      await expect
        .poll(() => container.evaluate((el) => (el as HTMLElement).style.height))
        .toBe("");
      await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");
    }
    await expect
      .poll(() => transcript.evaluate((el) => el.getBoundingClientRect().height))
      .toBeGreaterThanOrEqual(79);
  });
}

for (const zoom of [1, 0.9]) {
  for (const autoHideComposer of [false, true]) {
    // @covers AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.6, AC-UI-THREADS-DECK-004.1
    test(`scrolls long required questions through the Grid footer (zoom ${zoom}, auto-hide ${autoHideComposer})`, async ({
      apiClient,
      seedData,
      backend,
    }, testInfo) => {
      test.setTimeout(180_000);
      const { task } = await seedLongThreadQuestion(apiClient, seedData);
      // The history must fit the first timeline window, which also holds the appended reply.
      await apiClient.seedAgentMessages(task.session_id!, 12, "Question history");
      await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer });
      await withNativeThreadZoom(backend.frontendUrl, zoom, testInfo, async (page) => {
        const messagesLoaded = watchWs(page).waitForResponse("message.list", {
          requestWhere: (payload) => payload.session_id === task.session_id,
        });
        await page.goto(`/threads?taskId=${task.id}`);
        await messagesLoaded;
        const board = page.getByTestId("threads-board");
        const tile = page.getByTestId(`thread-column-${task.id}`);
        await expect(board).toHaveAttribute("data-layout", "grid");
        await expect(tile.getByTestId("clarification-option")).toHaveCount(3);
        await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
        const list = tile.locator(".chat-message-list");
        await expect(list.getByText("Question history 12", { exact: true })).toHaveCount(1);
        expect((await list.boundingBox())!.height).toBeGreaterThanOrEqual(79);
        await expect
          .poll(() => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight))
          .toBeLessThan(3);
        if (autoHideComposer) {
          await expect(tile.getByTestId("session-chat")).toHaveAttribute(
            "data-session-id",
            task.session_id!,
          );
          await tile.focus();
          const freeze = tile.getByTestId("auto-scroll-toggle-button");
          await expect(freeze).toHaveAttribute("aria-pressed", "true");
          await freeze.focus();
          await expect(freeze).toBeFocused();
          await freeze.press("Space");
          await expect(freeze).toHaveAttribute("aria-pressed", "false");
          // Return from the composer control to the question's original allocation.
          const footer = tile.getByTestId("thread-footer-allocation");
          const box = (await footer.boundingBox())!;
          await page.mouse.move(box.x + 2, box.y + box.height - 10);
          await page.mouse.wheel(0, -3000);
          await expect.poll(() => footer.evaluate((el) => el.scrollTop)).toBe(0);
        }
        // Frozen positions only adopt real reader gestures, never synthetic scrollTop writes.
        await list.evaluate((el) => {
          el.setAttribute("data-history-scrolling", "true");
          el.addEventListener("scrollend", () => el.removeAttribute("data-history-scrolling"), {
            once: true,
          });
        });
        const listBox = (await list.boundingBox())!;
        await page.mouse.move(listBox.x + listBox.width / 2, listBox.y + listBox.height / 2);
        await page.mouse.wheel(0, -600);
        await expect(list).not.toHaveAttribute("data-history-scrolling", "true");
        const anchor = await list.evaluate((el) => {
          const top = el.getBoundingClientRect().top;
          const paragraph = Array.from(el.querySelectorAll("p")).find(
            (p) =>
              p.textContent?.startsWith("Question history") &&
              p.getBoundingClientRect().top > top + 5,
          )!;
          return {
            text: paragraph.textContent!,
            y: paragraph.getBoundingClientRect().y,
            scrollTop: el.scrollTop,
          };
        });
        const baseline = await threadDeckGeometry(page);
        await attachQuestionRecord(testInfo, "question-before-wheel", {
          ...(await questionTargetGeometry(tile.getByTestId("clarification-option").last())),
          tile: await tile.boundingBox(),
          footer: await tile.getByTestId("thread-footer-allocation").boundingBox(),
        });
        await answerLongThreadQuestion(page, tile, "wheel", testInfo, async () => {
          expect((await list.getByText(anchor.text, { exact: true }).boundingBox())!.y).toBeCloseTo(
            anchor.y,
            0,
          );
          expect(await threadDeckGeometry(page)).toEqual(baseline);
        });
        await expectThreadQuestionSubmitted(apiClient, task.session_id!, tile);
        expect(await threadDeckGeometry(page)).toEqual(baseline);
        if (autoHideComposer) {
          expect(await list.evaluate((el) => el.scrollTop)).toBeCloseTo(anchor.scrollTop, 0);
        } else {
          // The reply stays below the reading position after a deliberate upward scroll.
          await expect
            .poll(async () => {
              return list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight);
            })
            .toBeGreaterThan(300);
        }
      });
    });
  }
}

for (const scenario of [
  {
    name: "answers a long required question with keyboard navigation",
    layout: "grid",
    input: "keyboard",
  },
  { name: "keeps long required answers usable in Columns", layout: "columns", input: "wheel" },
] as const) {
  // @covers AC-UI-THREADS-DECK-005.5, AC-UI-THREADS-DECK-005.6, AC-UI-THREADS-DECK-005.9
  test(scenario.name, async ({ testPage, apiClient, seedData }, testInfo) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 1366, height: 768 });
    const { task } = await seedLongThreadQuestion(apiClient, seedData);
    await seedThreadPresentation(apiClient, { layout: scenario.layout, autoHideComposer: true });
    await testPage.goto(`/threads?taskId=${task.id}`);
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    await expect(testPage.getByTestId("threads-board")).toHaveAttribute(
      "data-layout",
      scenario.layout,
    );
    await expect(tile.getByTestId("clarification-option")).toHaveCount(3);
    const baseline = await threadDeckGeometry(testPage);
    await answerLongThreadQuestion(testPage, tile, scenario.input, testInfo);
    await expectThreadQuestionSubmitted(apiClient, task.session_id!, tile);
    expect(await threadDeckGeometry(testPage)).toEqual(baseline);
    await capturePresentation(testPage, testInfo, `question-${scenario.input}-${scenario.layout}`);
  });
}

async function observeDisclosureMotion(tile: Locator) {
  await tile.evaluate((root) => {
    const samples: { early: number; late: number; duration: number; ciVisible: boolean }[] = [];
    root.setAttribute("data-motion-samples", "[]");
    root.addEventListener("transitionrun", (event) => {
      if ((event as TransitionEvent).propertyName !== "grid-template-rows") return;
      const target = event.target as HTMLElement;
      const animation = target
        .getAnimations()
        .find(
          (item) =>
            item instanceof CSSTransition && item.transitionProperty === "grid-template-rows",
        );
      if (!animation) return;
      const duration = Number(animation.effect!.getComputedTiming().duration);
      const footer = root.querySelector('[data-testid="thread-footer-allocation"]')!;
      const ci = root.querySelector('[data-testid="pr-status-chip"]') as HTMLElement;
      // Sample the browser's real interpolation deterministically, not a sleep.
      animation.pause();
      animation.currentTime = duration * 0.25;
      const early = footer.getBoundingClientRect().height;
      animation.currentTime = duration * 0.75;
      const late = footer.getBoundingClientRect().height;
      const ciVisible =
        !!ci && getComputedStyle(ci).visibility === "visible" && !ci.closest("[inert]");
      animation.finish();
      samples.push({ early, late, duration, ciVisible });
      root.setAttribute("data-motion-samples", JSON.stringify(samples));
    });
  });
}

async function expectDisclosureMotion(tile: Locator, count: number, expanding: boolean) {
  await expect
    .poll(async () => JSON.parse((await tile.getAttribute("data-motion-samples"))!))
    .toHaveLength(count);
  const sample = JSON.parse((await tile.getAttribute("data-motion-samples"))!)[count - 1];
  expect(sample.duration).toBeGreaterThanOrEqual(100);
  expect(sample.duration).toBeLessThanOrEqual(250);
  expect(sample.ciVisible).toBe(true);
  expect(expanding ? sample.late - sample.early : sample.early - sample.late).toBeGreaterThan(5);
}

test.beforeEach(async ({ apiClient, testPage }) => {
  void testPage;
  original = await captureThreadSettings(apiClient);
});

// @covers AC-UI-THREADS-DECK-005.4
test("surfaces a live permission without hover and retains the existing approval path", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false" });
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Required thread permission",
      seedData.agentProfileId,
      {
        description: "/e2e:permission-flow",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await seedThreadPresentation(apiClient, { layout: "columns", autoHideComposer: true });
    await testPage.mouse.move(0, 0);
    await testPage.goto("/threads");
    const tile = testPage.getByTestId(`thread-column-${task.id}`);
    const approve = tile.getByTestId("permission-approve");
    await expect(approve).toHaveCount(1, { timeout: 30_000 });
    await expect(tile.getByTestId("chat-input-editor")).toBeVisible();
    await expect(tile.getByTestId("collapse-composer")).toBeDisabled();
    await approve.click();
    await waitForLatestSessionDone(apiClient, task.id, 1, "permission approval in Threads");
    await expect(approve).toHaveCount(0);
  } finally {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "true" });
  }
});
test.afterEach(async ({ apiClient }) => {
  await apiClient.saveUserSettings(original);
});

// @covers AC-UI-THREADS-DECK-005.1, AC-UI-THREADS-DECK-005.2, AC-UI-THREADS-DECK-005.3, AC-UI-THREADS-DECK-005.4, AC-UI-THREADS-DECK-005.7, AC-UI-THREADS-DECK-005.11
test("hides the whole composer except CI and preserves drafts through hover and keyboard reveal", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1440, height: 1100 });
  const task = await startPresentationThread(apiClient, seedData, "A disclosure");
  const sibling = await startPresentationThread(apiClient, seedData, "B disclosure");
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: task.id,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: "test-owner",
    repo: "test-repo",
    pr_number: 321,
    pr_url: "https://github.com/test-owner/test-repo/pull/321",
    pr_title: "Disclosure PR",
    head_branch: "feature/disclosure",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "success",
    checks_total: 1,
    checks_passing: 1,
  });
  await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
  await testPage.mouse.move(0, 0);
  await testPage.goto("/threads");
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  const other = testPage.getByTestId(`thread-column-${sibling.id}`);
  const editor = tile.locator('.tiptap.ProseMirror[contenteditable="true"]');
  await expect(tile.getByTestId("session-chat")).toBeVisible();
  await expect(editor).toHaveCount(1);
  await expect(editor).toBeHidden();
  await expect(tile.getByTestId("pr-status-chip")).toBeVisible();
  await expect(tile.getByTestId("chat-input-area").locator("button:visible")).toHaveCount(1);
  await expect(other.getByTestId("chat-input-area")).toHaveJSProperty("offsetHeight", 0);
  await capturePresentation(testPage, testInfo, "grid-ci-only");
  await observeDisclosureMotion(tile);
  const siblingBounds = await other.boundingBox();
  await tile.locator("header").hover();
  await expect(editor).toBeVisible();
  await expectDisclosureMotion(tile, 1, true);
  await expect(editor).not.toBeFocused();
  expect(await other.boundingBox()).toEqual(siblingBounds);
  await testPage.mouse.move(0, 0);
  await expect(editor).toBeHidden();
  await expectDisclosureMotion(tile, 2, false);
  await tile.focus();
  await expect(editor).toBeVisible();
  await editor.fill("Keep this exact draft");
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
  await expect(tile).toBeFocused();
  await testPage.keyboard.press("Enter");
  await expect(editor).toHaveText("Keep this exact draft");
  await expect(editor).toBeVisible();
  await capturePresentation(testPage, testInfo, "grid-revealed-draft");
  await tile.getByRole("button", { name: "Open task", exact: true }).click();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}`));
  await expect(testPage.locator('.tiptap.ProseMirror[contenteditable="true"]')).toBeVisible();
  await expect(testPage.getByTestId("collapse-composer")).toHaveCount(0);
});

// @covers AC-UI-THREADS-DECK-005.3, AC-UI-THREADS-DECK-005.11
test("reveals and collapses immediately with reduced motion", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await testPage.emulateMedia({ reducedMotion: "reduce" });
  const task = await startPresentationThread(apiClient, seedData, "Reduced motion composer");
  await seedThreadPresentation(apiClient, { layout: "columns", autoHideComposer: true });
  await testPage.mouse.move(0, 0);
  await testPage.goto("/threads");
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  const editor = tile.getByTestId("chat-input-editor");
  await expect(editor).toBeAttached();
  await expect(editor).toBeHidden();
  await tile.focus();
  await expect(editor).toBeVisible();
  expect(
    await tile.locator(".thread-composer-disclosure").evaluate((el) => {
      const content = el.querySelector(".thread-composer-content")!;
      return [...el.getAnimations(), ...content.getAnimations()].length;
    }),
  ).toBe(0);
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
  await expect(tile).toBeFocused();
  await expect(tile.getByTestId("chat-input-area")).toHaveJSProperty("offsetHeight", 0);
  await testPage.keyboard.press("Enter");
  await expect(editor).toBeVisible();
});

// @covers AC-UI-THREADS-DECK-005.6, AC-UI-THREADS-DECK-005.8
test("preserves history and bottom following while the footer changes height", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1250, height: 1000 });
  const task = await startPresentationThread(apiClient, seedData, "A anchored transcript");
  await startPresentationThread(apiClient, seedData, "B stable sibling");
  await apiClient.seedAgentMessages(task.session_id!, 35, "History marker");
  await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
  await testPage.mouse.move(0, 0);
  await testPage.goto("/threads");
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  const list = tile.locator(".chat-message-list");
  const editor = tile.getByTestId("chat-input-editor");
  await expect(editor).toBeHidden();
  await expect(list.getByText("History marker 35", { exact: true })).toHaveCount(1);
  await expect
    .poll(() => list.evaluate((el) => el.scrollHeight - el.clientHeight))
    // One timeline window holds 20 rows, which bounds the loaded scroll range.
    .toBeGreaterThan(500);
  await list.evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await tile.locator("header").hover();
  await expect(editor).toBeVisible();
  await expect
    .poll(() => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight))
    .toBeLessThan(3);
  await testPage.mouse.move(0, 0);
  await expect(editor).toBeHidden();
  await expect
    .poll(() => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight))
    .toBeLessThan(3);

  await list.evaluate((el) => {
    el.scrollTop = (el.scrollHeight - el.clientHeight) / 2;
  });
  const marker = await list.evaluate((el) => {
    const top = el.getBoundingClientRect().top;
    const node = Array.from(el.querySelectorAll("p")).find(
      (p) =>
        p.textContent?.startsWith("History marker") && p.getBoundingClientRect().top > top + 10,
    );
    if (!node) throw new Error("No visible history anchor");
    return { text: node.textContent!, y: node.getBoundingClientRect().top };
  });
  await tile.locator("header").hover();
  await expect(editor).toBeVisible();
  expect((await list.getByText(marker.text, { exact: true }).boundingBox())!.y).toBeCloseTo(
    marker.y,
    0,
  );
  await testPage.mouse.move(0, 0);
  await expect(editor).toBeHidden();
  expect((await list.getByText(marker.text, { exact: true }).boundingBox())!.y).toBeCloseTo(
    marker.y,
    0,
  );
  await tile.focus();
  const toggle = tile.getByTestId("auto-scroll-toggle-button");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  const frozenTop = await list.evaluate((el) => el.scrollTop);
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
  expect(await list.evaluate((el) => el.scrollTop)).toBeCloseTo(frozenTop, 0);
  await testPage.keyboard.press("Enter");
  await expect(editor).toBeVisible();
  expect(await list.evaluate((el) => el.scrollTop)).toBeCloseTo(frozenTop, 0);
  await editor.fill(Array.from({ length: 30 }, (_, i) => `Draft line ${i}`).join("\n"));
  expect((await list.boundingBox())!.height).toBeGreaterThanOrEqual(79);
  const footer = tile.getByTestId("thread-footer-allocation");
  const bounds = await footer.boundingBox();
  const tileBounds = await tile.boundingBox();
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(tileBounds!.y + tileBounds!.height);
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
});

// @covers AC-UI-THREADS-DECK-005.4, AC-UI-THREADS-DECK-005.8, AC-UI-THREADS-DECK-005.10
test("only the selected session's required question forces its composer open", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const task = await seedSecondaryClarificationTask(
    apiClient,
    seedData,
    "Selected required action",
  );
  await seedThreadPresentation(apiClient, { layout: "grid", autoHideComposer: true });
  await testPage.mouse.move(0, 0);
  await testPage.goto(`/threads?taskId=${task.id}&sessionId=${task.primarySessionId}`);
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  const editor = tile.getByTestId("chat-input-editor");
  await expect(tile.getByTestId("session-chat")).toHaveAttribute(
    "data-session-id",
    task.primarySessionId,
  );
  await expect(editor).toBeHidden();
  await tile.getByTestId(`thread-session-tab-${task.clarificationSessionId}`).click();
  await expect(tile.getByTestId("clarification-overlay-container")).toBeVisible();
  await testPage.getByTestId("threads-view-picker").focus();
  await testPage.mouse.move(0, 0);
  await dwell(
    testPage,
    450,
    "negative-assertion",
    "selected required action keeps the normal composer open beyond the exit delay",
  );
  await expect(editor).toBeVisible();
  await expect(tile.getByTestId("collapse-composer")).toBeDisabled();
  expect((await tile.locator(".chat-message-list").boundingBox())!.height).toBeGreaterThanOrEqual(
    79,
  );
  await tile.getByTestId(`thread-session-tab-${task.primarySessionId}`).click();
  await testPage.getByTestId("threads-view-picker").focus();
  await testPage.mouse.move(0, 0);
  await expect(editor).toBeHidden();
});

// @covers AC-UI-THREADS-DECK-005.4, AC-UI-THREADS-DECK-005.5
test("preserves a rejected draft and native cancellation feedback after retry", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const task = await startPresentationThread(apiClient, seedData, "Recoverable composer send");
  let reject = true;
  let rejected = 0;
  await testPage.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      const frame = JSON.parse(message.toString());
      if (reject && frame.type === "request" && frame.action === "message.add") {
        reject = false;
        rejected++;
        socket.send(
          JSON.stringify({
            id: frame.id,
            type: "error",
            action: frame.action,
            payload: { code: "INTERNAL_ERROR", message: "Disclosure send rejected" },
          }),
        );
      } else server.send(message);
    });
  });
  await seedThreadPresentation(apiClient, { layout: "columns", autoHideComposer: true });
  await testPage.goto("/threads");
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  const editor = tile.getByTestId("chat-input-editor");
  await tile.focus();
  await editor.fill("/slow 8s");
  await tile.getByTestId("submit-message-button").click();
  await expect.poll(() => rejected).toBe(1);
  await expect(editor).toHaveText("/slow 8s");
  await expect(tile.getByTestId("collapse-composer")).toBeEnabled();
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
  await testPage.keyboard.press("Enter");
  await expect(editor).toHaveText("/slow 8s");
  await tile.getByTestId("submit-message-button").click();
  await expect(
    tile.locator(".chat-message-list").getByText("/slow 8s", { exact: true }),
  ).toBeVisible();
  const cancel = tile.getByTestId("cancel-agent-button");
  await expect(cancel).toBeVisible();
  await cancel.click();
  await expect(cancel).toBeDisabled();
  await expect(tile.getByTestId("collapse-composer")).toBeDisabled();
  await expect(cancel).toBeHidden({ timeout: 15_000 });
  await expect(editor).toBeEmpty();
});

// @covers AC-UI-THREADS-DECK-005.3, AC-UI-THREADS-DECK-005.4
test("keeps the native model picker and attachment-only draft available after pointer exit", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const ws = watchWs(testPage);
  const task = await startPresentationThread(apiClient, seedData, "Composer controls");
  await apiClient.seedAgentMessages(task.session_id!, 1, "Composer controls readiness");
  await seedThreadPresentation(apiClient, { layout: "columns", autoHideComposer: true });
  await testPage.mouse.move(0, 0);
  await testPage.goto("/threads");
  await expect(testPage.getByTestId("threads-board")).toBeVisible({ timeout: 15_000 });
  const tile = testPage.getByTestId(`thread-column-${task.id}`);
  await expect(tile).toBeVisible({ timeout: 15_000 });
  const editor = tile.getByTestId("chat-input-editor");
  await expect(tile.getByTestId("session-chat")).toBeVisible();
  await expect(editor).toHaveCount(1);
  await expect(editor).toBeHidden();
  await expect(
    tile.locator(".chat-message-list").getByText("Composer controls readiness 1", { exact: true }),
  ).toBeVisible();
  await tile.locator("header").hover();
  await expect(editor).toBeVisible();
  const model = tile.getByRole("button", { name: "Session model settings" });
  await expect(model).toBeVisible();
  await model.click();
  const options = testPage.getByRole("listbox");
  await expect(options).toBeVisible();
  await testPage.mouse.move(0, 0);
  await dwell(
    testPage,
    450,
    "negative-assertion",
    "composer must stay open beyond its exit delay while the owned model picker is open",
  );
  await expect(editor).toBeVisible();
  await options.getByRole("option", { name: /Mock Smart/ }).click();
  await expect(model).toContainText("Mock Smart");
  await tile.locator('input[type="file"]').setInputFiles({
    name: "notes.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("Attachment-only draft"),
  });
  await expect(tile.getByText("notes.txt", { exact: false })).toBeVisible();
  await expect(tile.getByTestId("submit-message-button")).toBeEnabled();
  await tile.getByTestId("collapse-composer").click();
  await expect(editor).toBeHidden();
  await testPage.keyboard.press("Enter");
  await expect(tile.getByText("notes.txt", { exact: false })).toBeVisible();
  await tile.getByTestId("submit-message-button").click();
  await ws.waitForEvent("session.message.added", {
    where: (payload) => payload.session_id === task.session_id,
  });
  const { messages } = await apiClient.listSessionMessages(task.session_id!);
  expect(
    messages.some(
      (message) =>
        message.author_type === "user" &&
        (message.metadata?.attachments as unknown[] | undefined)?.length,
    ),
  ).toBe(true);
});
