// The task transcript can grow long enough that the user's own prompts scroll
// out of view. The "scroll-to-last-prompt" button appears only after the most
// recent prompt has cleared the transcript's settle tolerance, while
// "scroll-to-start" appears once the first prompt is no longer fully visible.
// The opt-in desktop anchored prompt bar additionally sticks a shortened copy
// of the last prompt under the view tab selector, with expand + the same
// scroll-up action.
import { test, expect } from "../../fixtures/test-base";
import { waitForTranscriptEnd } from "./reading-stability-helpers";
import {
  FIRST_PROMPT_MARKER,
  LAST_PROMPT_MARKER,
  expectPromptAlignedAtStart,
  persistedLastPromptId,
  seedScrolledPastLastPrompt,
} from "./last-prompt-scroll-helpers";

const ANCHORED_PROMPT_NAME = "e2e-anchored-template";
const ANCHORED_PROMPT_CONTENT = "Pinned prompt preview content.";

const PROMPT_MENTION_CHIP = "custom-prompt-mention";

test.use({ trace: "retain-on-failure" });

test.describe("@chat last prompt scroll affordance", () => {
  test.afterEach(async ({ apiClient }) => {
    const { prompts } = await apiClient.listPrompts();
    for (const prompt of prompts) {
      if (!prompt.builtin && prompt.name === ANCHORED_PROMPT_NAME) {
        await apiClient.deletePrompt(prompt.id).catch(() => undefined);
      }
    }
    // The anchored-bar test flips this setting; restore the default so later
    // tests in this worker see it again.
    await apiClient.saveUserSettings({
      show_anchored_prompt_bar: false,
      show_scroll_to_last_prompt: true,
      show_scroll_to_start: false,
      show_transcript_auto_scroll_control: true,
    });
  });

  test("scroll-to-last-prompt button jumps back to the top of the last prompt", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "last-prompt-scroll-button",
    );
    const chat = session.activeChat();
    const marker = chat.getByText(LAST_PROMPT_MARKER, { exact: false }).first();
    await expect(marker).not.toBeInViewport();

    const button = chat.getByTestId("scroll-to-last-prompt-button");
    await expect(button).toBeVisible();
    // The anchored bar is off by default.
    await expect(chat.getByTestId("anchored-last-prompt-bar")).toHaveCount(0);

    await button.click();
    await expect(marker).toBeInViewport({ timeout: 10_000 });
    await expect(button).toBeHidden({ timeout: 10_000 });

    await test.step("scroll-to-start button jumps back to the first prompt", async () => {
      await chat.getByText("filler message 50", { exact: true }).scrollIntoViewIfNeeded();
      const firstMarker = chat.getByText(FIRST_PROMPT_MARKER, { exact: false }).first();
      await expect(firstMarker).not.toBeInViewport();

      const button = chat.getByTestId("scroll-to-start-button");
      await expect(button).toBeVisible();

      await button.click();
      await expect(firstMarker).toBeInViewport({ timeout: 10_000 });

      // Scrolling to the start hides the button again — the first message is
      // now fully visible, so there's nothing left to jump back to.
      await expect(button).toBeHidden({ timeout: 10_000 });
    });
  });

  test("hides disabled transcript navigation controls", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    await apiClient.saveUserSettings({
      show_scroll_to_last_prompt: false,
      show_scroll_to_start: false,
    });
    const { settings } = await apiClient.getUserSettings();
    expect(settings.show_scroll_to_last_prompt).toBe(false);
    expect(settings.show_scroll_to_start).toBe(false);
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "disabled-transcript-navigation",
      { showScrollControls: false },
    );
    const chat = session.activeChat();

    await expect(chat.getByTestId("scroll-to-last-prompt-button")).toHaveCount(0);
    await expect(chat.getByTestId("scroll-to-start-button")).toHaveCount(0);
  });

  test("keeps task opening bounded before last-prompt navigation", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "paginated-last-prompt-scroll",
      { trailingFillerCount: 80 },
    );
    const olderPageRequests: string[] = [];
    testPage.on("request", (request) => {
      const url = new URL(request.url());
      if (
        url.pathname.includes("/task-sessions/") &&
        url.pathname.endsWith("/messages") &&
        url.searchParams.has("before")
      ) {
        olderPageRequests.push(url.toString());
      }
    });

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const chat = session.activeChat();
    const marker = chat.getByText(LAST_PROMPT_MARKER, { exact: false }).first();

    await expect(marker).not.toBeInViewport();
    const button = chat.getByTestId("scroll-to-last-prompt-button");
    await expect(button).toBeVisible({ timeout: 15_000 });
    // Opening the task must not fetch older pages just to locate the prompt.
    expect(olderPageRequests).toHaveLength(0);
    // The mock agent quotes the prompt in its response, so match the original
    // user message exactly when checking whether its row is still paginated out.
    await expect(chat.getByText(FIRST_PROMPT_MARKER, { exact: true })).toHaveCount(0);
    await button.click();
    await expect(marker).toBeInViewport({ timeout: 10_000 });

    await test.step("scroll-to-start drains older pages until it finds the true first prompt", async () => {
      const olderPageRequests: string[] = [];
      testPage.on("request", (request) => {
        const url = new URL(request.url());
        if (
          url.pathname.includes("/task-sessions/") &&
          url.pathname.endsWith("/messages") &&
          url.searchParams.has("before")
        ) {
          olderPageRequests.push(url.toString());
        }
      });

      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 30_000 });
      const chat = session.activeChat();
      // Scoped to the transcript row itself (not `.first()` over bare text):
      // the mock agent's reply to the seeded prompt quotes it back verbatim,
      // so a loose text match could resolve to that echo instead of the real
      // user message once both are loaded post-drain.
      const firstMarker = chat
        .locator("[id^='msg-']")
        .filter({ has: testPage.getByText(FIRST_PROMPT_MARKER, { exact: true }) });

      // The initial fetch window doesn't reach back far enough to include it.
      await expect(firstMarker).toHaveCount(0);
      const button = chat.getByTestId("scroll-to-start-button");
      await expect(button).toBeVisible({ timeout: 15_000 });

      // Regression: clicking used to jump straight to the oldest message in
      // whatever page happened to be loaded — a partial-page boundary, not the
      // transcript's real start — because `hasMore` was never consulted first.
      await button.click();
      await expect(firstMarker).toBeInViewport({ timeout: 20_000 });
      expect(olderPageRequests.length).toBeGreaterThan(1);
      await expect(button).toBeHidden({ timeout: 10_000 });
    });
  });

  test("retains an unloaded last prompt after reload and navigates from both desktop controls", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    let sessionId = "";
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "unloaded-last-prompt-desktop",
      {
        trailingFillerCount: 120,
        onSessionId: (id) => {
          sessionId = id;
        },
      },
    );
    const promptId = await persistedLastPromptId(apiClient, sessionId);
    const chat = session.activeChat();
    const row = chat.locator(`#msg-${promptId}`);
    const bar = chat.getByTestId("anchored-last-prompt-bar");
    const control = chat.getByTestId("chat-status-bar").getByTestId("scroll-to-last-prompt-button");
    const newestRow = chat.locator("[id^='msg-']").filter({
      has: testPage.getByText("filler message 120", { exact: true }),
    });
    const reloadUnloadedWindow = async () => {
      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 30_000 });
      await expect(row).toHaveCount(0);
      await expect(control).toBeVisible({ timeout: 15_000 });
      await expect(control.locator("svg")).toHaveClass(/tabler-icon-arrow-up/);
      await expect(bar).toHaveAttribute("data-state", "open");
      await expect(bar.getByTestId("anchored-last-prompt-text")).toContainText(LAST_PROMPT_MARKER);
      await expect(bar.getByTestId("scroll-to-last-prompt-button")).toBeVisible();
    };

    await reloadUnloadedWindow();
    await bar.getByTestId("scroll-to-last-prompt-button").click();
    await expect(row).toHaveCount(1);
    await expectPromptAlignedAtStart(row);
    await expect(newestRow).toHaveCount(1);

    await reloadUnloadedWindow();
    await control.click();
    await expect(row).toHaveCount(1);
    await expectPromptAlignedAtStart(row);
    await expect(newestRow).toHaveCount(1);
  });

  test("anchored bar shows the last prompt while scrolled past it, expands, and scrolls back up", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "last-prompt-anchored-bar",
    );
    const chat = session.activeChat();

    // The footer action remains available until the anchored bar scrolls the
    // prompt itself back into view.
    const footerButton = chat
      .getByTestId("chat-status-bar")
      .getByTestId("scroll-to-last-prompt-button");
    await expect(footerButton).toBeVisible();

    const bar = chat.getByTestId("anchored-last-prompt-bar");
    await expect(bar).toHaveAttribute("data-state", "open", { timeout: 10_000 });

    const expandButton = bar.getByTestId("anchored-last-prompt-expand");
    await expect(expandButton).toHaveAttribute("aria-expanded", "false");
    await expandButton.click();
    await expect(expandButton).toHaveAttribute("aria-expanded", "true");
    await expect(bar.getByTestId("anchored-last-prompt-text")).toContainText(LAST_PROMPT_MARKER);

    await bar.getByTestId("scroll-to-last-prompt-button").click();
    await expect(bar).toHaveAttribute("data-state", "closed", { timeout: 10_000 });
    await expect(footerButton).toBeHidden({ timeout: 10_000 });
  });

  test("anchored bar preserves Markdown from the pinned user prompt", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    await apiClient.createPrompt(ANCHORED_PROMPT_NAME, ANCHORED_PROMPT_CONTENT);
    const richPrompt = `${LAST_PROMPT_MARKER} @${ANCHORED_PROMPT_NAME}\n\nRun \`terraform apply\` after review.`;
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "last-prompt-anchored-markdown",
      { lastPromptText: richPrompt },
    );
    const bar = session.activeChat().getByTestId("anchored-last-prompt-bar");

    await expect(bar).toHaveAttribute("data-state", "open", { timeout: 10_000 });
    await expect(bar.locator("code")).toHaveText("terraform apply");
    const chip = bar.getByTestId(PROMPT_MENTION_CHIP);
    await expect(chip).toHaveAttribute("data-prompt-name", ANCHORED_PROMPT_NAME);
    // Smooth scrolling can reveal the bar while its entrance is still running.
    await bar.evaluate(async (element) => {
      await Promise.all(
        element
          .getAnimations({ subtree: true })
          .map((animation) => animation.finished.catch(() => {})),
      );
    });
    await chip.hover();
    await expect(testPage.getByText(ANCHORED_PROMPT_CONTENT, { exact: false })).toBeVisible({
      timeout: 10_000,
    });
  });

  test("anchored bar stays closed while the last prompt is partially visible", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "last-prompt-partial-clip",
    );
    const chat = session.activeChat();
    // Scope to the transcript row itself: with the anchored bar enabled, a
    // shortened copy of the same marker text also renders in the sticky bar
    // (always in viewport by design), and the mock agent's reply quotes the
    // marker back too. Require an exact-text descendant so only the user's
    // own prompt row — never the sticky bar or the agent's quoting reply —
    // satisfies the assertions below.
    const marker = chat
      .locator("[id^='msg-']")
      .filter({ has: testPage.getByText(LAST_PROMPT_MARKER, { exact: true }) });
    await expect(marker).toHaveCount(1);
    await expect(marker).toHaveAttribute("id", /^msg-.+/);
    const scrollButton = chat
      .getByTestId("chat-status-bar")
      .getByTestId("scroll-to-last-prompt-button");
    await scrollButton.click();
    await expect(marker).toBeInViewport({ timeout: 10_000 });
    // The scroll is animated, so `toBeInViewport` can pass mid-flight. Wait
    // for the container's scrollTop to stop changing before sampling geometry
    // from it, rather than assuming the animation fits in a fixed budget.
    let previousScrollTop = Number.NaN;
    await expect
      .poll(
        async () => {
          const current = await chat.evaluate(
            (root) =>
              root.querySelector<HTMLElement>(".chat-message-list")?.scrollTop ?? Number.NaN,
          );
          const settled = current === previousScrollTop;
          previousScrollTop = current;
          return settled;
        },
        { timeout: 10_000, message: "scroll animation did not settle" },
      )
      .toBe(true);

    const partialGeometry = await chat.evaluate((root, markerText) => {
      const scrollContainer = root.querySelector<HTMLElement>(".chat-message-list");
      const target = Array.from(root.querySelectorAll<HTMLElement>("[id^='msg-']")).find(
        (element) => element.textContent?.includes(markerText),
      );
      if (!scrollContainer || !target) throw new Error("last prompt row is unavailable");
      scrollContainer.scrollTop +=
        target.getBoundingClientRect().top - scrollContainer.getBoundingClientRect().top + 3;
      scrollContainer.dispatchEvent(new Event("scroll"));
      return {
        containerTop: scrollContainer.getBoundingClientRect().top,
        targetTop: target.getBoundingClientRect().top,
        targetBottom: target.getBoundingClientRect().bottom,
      };
    }, LAST_PROMPT_MARKER);

    expect(partialGeometry.targetTop).toBeLessThan(partialGeometry.containerTop);
    expect(partialGeometry.targetBottom).toBeGreaterThan(partialGeometry.containerTop);
    await expect(chat.getByTestId("anchored-last-prompt-bar")).toHaveAttribute(
      "data-state",
      "closed",
      { timeout: 10_000 },
    );

    const fullyOutOfViewGeometry = await chat.evaluate((root, markerText) => {
      const scrollContainer = root.querySelector<HTMLElement>(".chat-message-list");
      const target = Array.from(root.querySelectorAll<HTMLElement>("[id^='msg-']")).find(
        (element) => element.textContent?.includes(markerText),
      );
      if (!scrollContainer || !target) throw new Error("last prompt row is unavailable");
      scrollContainer.scrollTop +=
        target.getBoundingClientRect().bottom - scrollContainer.getBoundingClientRect().top + 3;
      scrollContainer.dispatchEvent(new Event("scroll"));
      return {
        containerTop: scrollContainer.getBoundingClientRect().top,
        targetBottom: target.getBoundingClientRect().bottom,
      };
    }, LAST_PROMPT_MARKER);

    expect(fullyOutOfViewGeometry.targetBottom).toBeLessThan(fullyOutOfViewGeometry.containerTop);
    await expect(chat.getByTestId("anchored-last-prompt-bar")).toHaveAttribute(
      "data-state",
      "open",
      { timeout: 10_000 },
    );
  });

  test("anchored bar closes and the scroll button points down while browsing history above the last prompt", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "last-prompt-below-state",
    );
    const chat = session.activeChat();
    const bar = chat.getByTestId("anchored-last-prompt-bar");
    const footerButton = chat
      .getByTestId("chat-status-bar")
      .getByTestId("scroll-to-last-prompt-button");

    // Seeding leaves the transcript scrolled past the last prompt (it sits
    // above the viewport): the bar is open and the button points up.
    await expect(bar).toHaveAttribute("data-state", "open", { timeout: 10_000 });
    await expect(footerButton.locator("svg")).toHaveClass(/tabler-icon-arrow-up/);
    await prCapture.screenshot("directional-above-state", {
      caption: "Scrolled past the last prompt: anchored bar open, up arrow",
    });
    await prCapture.screenshot("directional-up-arrow", {
      caption: "Scroll-to-last-prompt control pointing up",
    });

    // Jump to the very start of the transcript: the last prompt now sits
    // below the viewport (not yet reached) rather than above it (already
    // passed) — the anchored bar must stay closed, and the scroll button
    // must point the way the transcript will actually move: down.
    const marker = chat
      .locator("[id^='msg-']")
      .filter({ has: testPage.getByText(LAST_PROMPT_MARKER, { exact: true }) });
    await chat.getByTestId("scroll-to-start-button").click();
    await expect(chat.getByText(FIRST_PROMPT_MARKER, { exact: false }).first()).toBeInViewport({
      timeout: 10_000,
    });
    await expect(marker).not.toBeInViewport();

    await expect(bar).toHaveAttribute("data-state", "closed", { timeout: 10_000 });
    await expect(footerButton).toBeVisible();
    await expect(footerButton.locator("svg")).toHaveClass(/tabler-icon-arrow-down/);
    await prCapture.screenshot("directional-below-state", {
      caption: "Browsing history above the last prompt: anchored bar closed, down arrow",
    });
    await prCapture.screenshot("directional-down-arrow", {
      caption: "Scroll-to-last-prompt control pointing down",
    });

    // The action still scrolls to the last prompt, regardless of direction.
    await footerButton.click();
    await expect(marker).toBeInViewport({ timeout: 10_000 });
  });

  test("scroll-to-start survives a message streaming in mid-scroll", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    let sessionId = "";
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "streaming-scroll-race",
      { onSessionId: (id) => (sessionId = id) },
    );
    const chat = session.activeChat();
    const firstMarker = chat
      .locator("[id^='msg-']")
      .filter({ has: testPage.getByText(FIRST_PROMPT_MARKER, { exact: true }) });

    // Await the click so the scroll-to-start action has definitely started
    // (scrollIntoView kicks off the animation and returns immediately), then
    // fire a streamed message right away, no intervening wait — landing
    // while the smooth scroll is still animating. This used to race
    // useAutoScroll's follow-bottom effect: it would read a stale "near
    // bottom" state and snap the transcript straight back down, silently
    // cancelling the scroll-to-start action.
    await chat.getByTestId("scroll-to-start-button").click();
    await apiClient.seedAgentMessages(sessionId, 1, "race filler");

    await expect(firstMarker).toBeInViewport({ timeout: 10_000 });
    const isAtBottom = await chat.evaluate((root) => {
      const el = root.querySelector<HTMLElement>(".chat-message-list");
      if (!el) return false;
      return el.scrollHeight - el.scrollTop - el.clientHeight < 5;
    });
    expect(isAtBottom).toBe(false);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21
  test("inner-input: expanded anchored prompt preview consumes scrolling without pausing follow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    let sessionId = "";
    const longPrompt = Array.from(
      { length: 22 },
      (_, i) => `${LAST_PROMPT_MARKER} nested preview line ${i + 1}`,
    ).join("\n\n");
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "anchored-preview-nested-scroll",
      { lastPromptText: longPrompt, onSessionId: (id) => (sessionId = id) },
    );
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const bar = chat.getByTestId("anchored-last-prompt-bar");
    await expect(bar).toHaveAttribute("data-state", "open", { timeout: 10_000 });
    await bar.getByTestId("anchored-last-prompt-expand").click();
    const preview = bar.getByTestId("anchored-last-prompt-text");
    await expect(preview).toHaveAttribute("data-expanded", "true");

    const overflow = await preview.evaluate(
      (element) => element.scrollHeight - element.clientHeight,
    );
    expect(overflow).toBeGreaterThan(40);
    await preview.hover();
    await testPage.mouse.wheel(0, 160);
    await expect.poll(() => preview.evaluate((element) => element.scrollTop)).toBeGreaterThan(20);
    const transcriptTop = await list.evaluate((element) => element.scrollTop);
    const previewTop = await preview.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, -60);
    await expect
      .poll(() => preview.evaluate((element) => element.scrollTop))
      .toBeLessThan(previewTop - 5);
    await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBe(transcriptTop);

    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "NESTED-PREVIEW-TAIL",
    });
    await expect(chat.getByText("NESTED-PREVIEW-TAIL", { exact: true })).toBeVisible({
      timeout: 15_000,
    });
    await waitForTranscriptEnd(list);

    // At the preview's top edge, the wheel reaches the transcript and pauses follow.
    await preview.evaluate((element) => {
      element.scrollTop = 0;
    });
    await preview.hover();
    await testPage.mouse.wheel(0, -200);
    await expect
      .poll(() => list.evaluate((element) => element.scrollTop))
      .toBeLessThan(transcriptTop - 20);
    await expect(chat.getByTestId("jump-to-latest-button")).toBeVisible();
  });

  test("expanded anchored prompt caps at 40% of the transcript panel height", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    await testPage.setViewportSize({ width: 1440, height: 1200 });
    await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.show_anchored_prompt_bar)
      .toBe(true);
    const longPrompt = Array.from(
      { length: 20 },
      (_, i) => `${LAST_PROMPT_MARKER} Line ${i + 1} of a deliberately long prompt.`,
    ).join("\n\n");
    const session = await seedScrolledPastLastPrompt(
      testPage,
      apiClient,
      seedData,
      "anchored-bar-proportional-height",
      { lastPromptText: longPrompt },
    );
    const chat = session.activeChat();
    const bar = chat.getByTestId("anchored-last-prompt-bar");
    await expect(bar).toHaveAttribute("data-state", "open", { timeout: 10_000 });

    const expandButton = bar.getByTestId("anchored-last-prompt-expand");
    await expandButton.click();
    const textEl = bar.getByTestId("anchored-last-prompt-text");
    await expect(textEl).toHaveAttribute("data-expanded", "true");

    // Proportional evidence: the expanded cell's height must track the
    // transcript panel's own height (~40% of it), not a fixed pixel value
    // that would look identical regardless of viewport size.
    const [textBox, panelHeight] = await Promise.all([
      textEl.boundingBox(),
      chat.locator(".chat-message-list").evaluate((el) => el.clientHeight),
    ]);
    expect(textBox).not.toBeNull();
    const expectedHeight = panelHeight * 0.4;
    expect(textBox!.height).toBeGreaterThan(expectedHeight * 0.85);
    expect(textBox!.height).toBeLessThan(expectedHeight * 1.15);

    await prCapture.screenshot("anchored-expanded-proportional-height", {
      caption: `Expanded anchored prompt capped at 40% of the transcript panel height (${Math.round(expectedHeight)}px of a ${panelHeight}px panel), not a fixed size`,
    });
  });
});
