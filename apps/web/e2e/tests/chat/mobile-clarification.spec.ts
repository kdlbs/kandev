import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { type Locator, type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  activeSessionId,
  expectCleanSupersededProjection,
  expectNoActiveSupersededQuestion,
  seedClarificationSession,
  seedSupersededClarification,
  type SupersededClarificationStatus,
} from "../../helpers/clarification";
import { setComposerKeyboardOverlay } from "../../helpers/composer-visual-viewport";
import { dwell, waitForHttp, watchWs } from "../../helpers/causal-waits";
import { waitForSessionState } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { expectCompactPhoneAction } from "../../helpers/mobile-action-geometry";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { waitForSessionSettled } from "./quick-chat-helpers";
import { expectClarificationReferencePopup } from "../../helpers/clarification-markdown";

type UpdateNotification = {
  version: string;
  title: string;
  body: string;
  occurrence_id: string;
};

type E2EStoreWindow = Window & {
  __KANDEV_E2E_EXPOSE_STORE__?: boolean;
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      setUpdateAvailableNotification: (notification: UpdateNotification) => void;
    };
  };
};

function panelFillsCurrentHost(container: Locator): Promise<boolean> {
  return container.evaluate((element) => {
    const hostHeight = Number(element.getAttribute("data-host-max-height"));
    return Math.abs(element.getBoundingClientRect().height - hostHeight) <= 1;
  });
}

/**
 * Mobile parity for the multiline custom clarification answer. On a coarse-pointer
 * device Enter inserts a newline instead of submitting, and the send affordance is
 * the inline "Send" button (there is no overlay Submit button for single-question
 * bundles). Runs under the Pixel 5 `mobile-chrome` project.
 */
test.describe("Mobile clarification multiline answer", () => {
  test.describe.configure({ timeout: 120_000 });

  test("requires an offered choice when custom text is disabled", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Choice Only",
      { scenario: "clarification-no-other" },
    );

    const overlay = session.clarificationOverlay();
    await expect(overlay).toBeVisible({ timeout: 30_000 });
    await expect(overlay.getByTestId("clarification-custom-input")).toHaveCount(0);
    if (prCapture.capturing) await waitForFiniteAnimations(overlay);
    await prCapture.screenshot("mobile-clarification-choice-only", {
      caption: "Mobile clarification offers only the choices allowed by Codex",
    });
    await session.clarificationOption("Fast").tap();
    await session.submitClarification();

    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.chat).toContainText("You answered");
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);
  });

  test("Auto-run ON does not bypass a pending clarification on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.addInitScript(() => {
      (window as E2EStoreWindow).__KANDEV_E2E_EXPOSE_STORE__ = true;
    });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Composer Queue",
      { scenario: "clarification" },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    const composer = session.activeChat().getByTestId("chat-input-editor");
    await expect(composer).toHaveAttribute("contenteditable", "true", { timeout: 30_000 });
    await composer.pressSequentially("Queue this from phone 1", { timeout: 30_000 });
    await expect(composer).toContainText("Queue this from phone 1");
    await expect(session.clarificationOverlay()).toBeVisible();
    await testPage.evaluate(
      (notification) => {
        const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
        if (!store) throw new Error("E2E app store is unavailable");
        store.getState().setUpdateAvailableNotification(notification);
      },
      {
        version: "v9.9.9-e2e",
        title: "Kandev update available",
        body: "Kandev v9.9.9-e2e is available. Open Settings > System > Updates to review it.",
        occurrence_id: "mobile-clarification-hit-target",
      },
    );
    const updateToast = testPage.getByTestId("toast-message").filter({ hasText: "v9.9.9-e2e" });
    await expect(updateToast).toHaveCount(1);
    await expect(updateToast).toContainText("Kandev update available");
    await expect(updateToast).toContainText("Kandev v9.9.9-e2e is available.");
    const submit = testPage.getByTestId("submit-message-button");
    const [submitBox, toastBox] = await Promise.all([
      submit.boundingBox(),
      updateToast.boundingBox(),
    ]);
    if (!submitBox || !toastBox) {
      throw new Error("expected mobile send controls and update toast to be measurable");
    }
    const toastOverlapsSubmit =
      toastBox.x < submitBox.x + submitBox.width &&
      toastBox.x + toastBox.width > submitBox.x &&
      toastBox.y < submitBox.y + submitBox.height &&
      toastBox.y + toastBox.height > submitBox.y;
    expect(toastOverlapsSubmit).toBe(false);
    const submitOwnsHitTarget = await submit.evaluate((button) => {
      const rect = button.getBoundingClientRect();
      const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      return target === button || button.contains(target);
    });
    expect(submitOwnsHitTarget).toBe(true);
    await submit.tap();

    await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    await expect(session.clarificationOverlay()).toBeVisible();
    await testPage.getByTestId("queue-chip").tap();
    const panel = testPage.getByTestId("queued-ghost-list");
    await expect(panel).toBeVisible();
    await waitForFiniteAnimations(panel);
    const autoRun = panel.getByTestId("queue-auto-run");
    await expect(autoRun).toHaveAttribute("data-state", "checked");
    await autoRun.tap();
    await expect(autoRun).toHaveAttribute("data-state", "unchecked");
    await autoRun.tap();
    await expect(autoRun).toHaveAttribute("data-state", "checked");
    await expect(panel.getByTestId("queue-entry")).toHaveCount(1);
    await expect(session.clarificationOverlay()).toBeVisible();
  });

  test("Enter inserts a newline and the Send button submits the multiline answer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 393, height: 848 });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify",
      {
        scenario: "clarification",
      },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

    const input = session.clarificationInput();
    // Tap the apparent row surface, outside the textarea itself. The whole row
    // is the mobile touch target and should transfer focus into the textarea.
    await session.clarificationCustomInput().tap({ position: { x: 4, y: 4 } });
    await expect(input).toBeFocused();
    const dock = testPage.locator('[data-keyboard-docked-task-chat="true"]');
    const shell = dock.getByTestId("chat-input-editor-shell");
    for (const height of [470, 550]) {
      await setComposerKeyboardOverlay(testPage, 848 - height);
      await expect(shell).toHaveCSS("height", "110px");
      await expect(input).toBeFocused();
      await expect
        .poll(async () => {
          const area = await dock.boundingBox();
          return area && Math.round(area.y + area.height);
        })
        .toBe(height - 8);
      await expect(session.clarificationCustomInput()).toBeInViewport({ ratio: 0.99 });
      await expect
        .poll(async () => {
          const answer = await session.clarificationCustomInput().boundingBox();
          const area = await dock.boundingBox();
          return !!answer && !!area && answer.y + answer.height <= area.y + 1;
        })
        .toBe(true);
      await prCapture.screenshot(`mobile-question-compact-dock-${height}`, {
        caption: "The custom answer stays above the compact queue input with the keyboard open.",
      });
    }
    const answerRow = session.clarificationCustomInput();
    await input.blur();
    await answerRow.evaluate((row) => {
      const region = row.closest<HTMLElement>('[data-testid="clarification-scroll-region"]')!;
      region.scrollTop -= Math.ceil(
        region.getBoundingClientRect().bottom - row.getBoundingClientRect().top - 16,
      );
    });
    await expect(answerRow).not.toBeInViewport({ ratio: 0.99 });
    const answerBounds = (await answerRow.boundingBox())!;
    await testPage.touchscreen.tap(answerBounds.x + 4, answerBounds.y + 4);
    await expect(input).toBeFocused();
    await expect(answerRow).toBeInViewport({ ratio: 0.99 });
    await input.pressSequentially("first line");
    // On touch, Enter inserts a newline rather than submitting.
    await input.press("Enter");
    await input.pressSequentially("second line");
    await expect(input).toHaveValue("first line\nsecond line");
    // The overlay is still open — Enter did not submit.
    await expect(session.clarificationOverlay()).toBeVisible();

    // The inline Send button is the touch send affordance.
    await expect(session.clarificationCustomSubmit()).toBeVisible();
    await expectCompactPhoneAction(session.clarificationCustomSubmit());
    await prCapture.screenshot("clarification-send-393", {
      caption: "Clarification Send uses a compact face and full phone hit area.",
      locator: session.clarificationOverlay(),
    });
    await testPage.setViewportSize({ width: 320, height: 800 });
    await expectCompactPhoneAction(session.clarificationCustomSubmit());
    await prCapture.screenshot("clarification-send-320", {
      caption: "Clarification Send stays compact at 320px.",
      locator: session.clarificationOverlay(),
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("clarification-send-320-dark", {
      caption: "Clarification Send remains visible in dark mode.",
      locator: session.clarificationOverlay(),
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    await testPage.setViewportSize({ width: 393, height: 848 });
    await session.clarificationCustomSubmit().tap();

    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.chat).toContainText("first line");
    await expect(session.chat).toContainText("second line");
    await expect(session.chat).not.toContainText("linesecond line");
  });

  // @covers AC-UI-MOBILE-TASK-LAYOUT-001.5
  test("keeps a wrapped answer tappable above the keyboard in a full phone chat", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 320, height: 640 });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Phone question",
      {
        scenario: "clarification",
      },
    );
    const sessionId = await activeSessionId(testPage);
    if (!sessionId) throw new Error("Missing clarification session");
    // Fill the phone while keeping the answered question inside the first timeline window.
    await apiClient.seedAgentMessages(sessionId, 12, "Conversation history");
    await testPage.reload();
    await session.waitForLoad();
    const answer = session.clarificationCustomInput();
    const input = session.clarificationInput();
    const submit = session.clarificationCustomSubmit();
    await answer.tap({ position: { x: 4, y: 4 } });
    const draft = "Use PostgreSQL\nKeep the existing schema";
    await input.fill(draft);
    for (const occlusion of [310, 0, 310]) {
      await setComposerKeyboardOverlay(testPage, occlusion);
      await expect(
        session.activeChat().locator('[data-keyboard-docked-task-chat="true"]'),
      ).toHaveCount(occlusion ? 1 : 0);
      await expect(input).toHaveValue(draft);
      await expect(input).toBeFocused();
      await expect(answer).toBeInViewport({ ratio: 0.98 });
      await expect(submit).toBeInViewport({ ratio: 0.98 });
      if (occlusion) {
        await expect
          .poll(() =>
            input.evaluate((field) => field.scrollHeight - field.clientHeight - field.scrollTop),
          )
          .toBeLessThanOrEqual(1);
      }
    }
    await prCapture.screenshot("mobile-short-keyboard-answer", {
      caption: "The answer and Send button fit above the queue input with 330px visible.",
    });
    await submit.tap();
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.chat).toContainText("Keep the existing schema");
  });

  test("shows the header submitting status for a single-question answer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Submit Feedback",
      { scenario: "clarification" },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    const overlay = session.clarificationOverlay();
    const header = overlay.getByTestId("clarification-overlay-header");
    const status = session.clarificationSubmittingStatus();
    await expect(status).toHaveCount(0);

    let releaseResponse = () => undefined;
    const heldResponse = new Promise<void>((resolve) => {
      releaseResponse = resolve;
    });
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      await heldResponse;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true }),
      });
    });

    try {
      await session.clarificationOption("PostgreSQL").tap();
      await session.submitClarification();
      await expect(status).toBeVisible();
      await expect(status).toHaveAttribute("aria-label", "Submitting…");
      await expect(session.clarificationSkip()).toBeDisabled();

      const [headerBox, statusBox, skipBox, collapseBox] = await Promise.all([
        header.boundingBox(),
        status.boundingBox(),
        session.clarificationSkip().boundingBox(),
        session.clarificationCollapseToggle().boundingBox(),
      ]);
      if (!headerBox || !statusBox || !skipBox || !collapseBox) {
        throw new Error("expected mobile clarification header controls to have bounding boxes");
      }

      expect(statusBox.x).toBeGreaterThanOrEqual(headerBox.x);
      expect(statusBox.x + statusBox.width).toBeLessThanOrEqual(headerBox.x + headerBox.width);
      expect(skipBox.height).toBeGreaterThanOrEqual(44);
      expect(skipBox.width).toBeGreaterThanOrEqual(44);
      expect(collapseBox.height).toBeGreaterThanOrEqual(44);
      expect(collapseBox.width).toBeGreaterThanOrEqual(44);

      const statusPrecedesSkip = await header.evaluate((node) => {
        const submitting = node.querySelector('[data-testid="clarification-submitting-status"]');
        const skip = node.querySelector('[data-testid="clarification-skip"]');
        return Boolean(
          submitting &&
          skip &&
          submitting.compareDocumentPosition(skip) & Node.DOCUMENT_POSITION_FOLLOWING,
        );
      });
      expect(statusPrecedesSkip).toBe(true);
      await expect(
        testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).resolves.toBe(true);
    } finally {
      releaseResponse();
    }

    await expect(overlay).not.toBeVisible({ timeout: 30_000 });
  });

  test("keeps the failed-submit Retry action reachable on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const ws = watchWs(testPage);
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Retry",
      { scenario: "clarification" },
    );
    const sessionId = await activeSessionId(testPage);
    if (!sessionId) throw new Error("expected an active session for mobile clarification retry");

    let attempt = 0;
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      attempt += 1;
      if (attempt === 1) {
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({
            error: "clarification response is temporarily unavailable",
            code: "temporarily_unavailable",
          }),
        });
        return;
      }
      await route.continue();
    });

    await session.clarificationOption("PostgreSQL").tap();
    await session.submitClarification();
    const retry = testPage.getByTestId("clarification-retry");
    await expect(retry).toBeVisible();
    await expect(session.clarificationSkip()).toBeEnabled();
    const retryBox = await retry.boundingBox();
    if (!retryBox) throw new Error("expected mobile clarification Retry to have a bounding box");
    expect(retryBox.height).toBeGreaterThanOrEqual(44);
    expect(retryBox.width).toBeGreaterThanOrEqual(44);

    await session.clarificationCollapseToggle().tap();
    await expect(session.clarificationOverlay()).toBeHidden();
    await session.clarificationCollapseToggle().tap();
    await expect(session.clarificationOverlay()).toBeVisible();

    const settled = waitForSessionSettled(ws, sessionId);
    await retry.tap();
    await settled;
    await expect(session.idleInput()).toBeVisible();
    expect(attempt).toBe(2);
  });

  test("inactive dismissal removes the stale panel and does not retry on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Inactive Dismissal",
      { scenario: "clarification" },
    );
    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

    let attempts = 0;
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      attempts += 1;
      await route.fulfill({
        status: 409,
        contentType: "application/json",
        body: JSON.stringify({ code: "not_active" }),
      });
    });

    const inactiveResponse = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/clarification\/[^/]+\/respond$/,
    );
    await session.clarificationSkip().tap();
    await expect((await inactiveResponse).status()).toBe(409);

    await expect(session.clarificationOverlay()).not.toBeVisible();
    await expect(session.anyIdleInput()).toBeVisible();
    await dwell(
      testPage,
      250,
      "negative-assertion",
      "observe that an inactive clarification is not submitted a second time on mobile",
    );
    expect(attempts).toBe(1);
  });

  test("late answer from an inactive historical question sends a new message on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Late Answer",
      { scenario: "clarification" },
    );
    const sessionId = await activeSessionId(testPage);
    if (!sessionId) throw new Error("expected an active session for mobile late answer");

    let responseAttempts = 0;
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      responseAttempts += 1;
      await route.fulfill({
        status: 409,
        contentType: "application/json",
        body: JSON.stringify({ code: "not_active" }),
      });
    });

    const inactiveResponse = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/clarification\/[^/]+\/respond$/,
    );
    await session.clarificationSkip().tap();
    await expect((await inactiveResponse).status()).toBe(409);
    await expect(session.clarificationOverlay()).not.toBeVisible();

    const answerAction = testPage.getByTestId("clarification-answer-as-new-message");
    await expect(answerAction).toBeVisible({ timeout: 15_000 });
    await answerAction.tap();
    await expect(testPage.getByTestId("clarification-late-submit")).toBeDisabled();
    await testPage.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" }).tap();
    await expect(testPage.getByTestId("clarification-late-submit")).toBeEnabled();

    await testPage.getByTestId("clarification-late-submit").tap();

    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(sessionId);
          return messages.some(
            (message) =>
              message.author_type === "user" &&
              message.content.includes("Question 1") &&
              message.content.includes("PostgreSQL"),
          );
        },
        {
          timeout: 30_000,
          message: "mobile late clarification answer should be admitted as a message",
        },
      )
      .toBe(true);
    expect(responseAttempts).toBe(1);
  });

  test("keeps the over-limit counter inside the phone viewport", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Limit",
      { scenario: "clarification" },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    await session.clarificationInput().fill("a".repeat(2001));

    const counter = session.clarificationOverlay().getByTestId("clarification-input-rune-counter");
    await expect(counter).toHaveAttribute("data-over-limit", "true");

    const [counterBox, overlayBox] = await Promise.all([
      counter.boundingBox(),
      session.clarificationOverlay().boundingBox(),
    ]);
    if (!counterBox || !overlayBox) {
      throw new Error("expected mobile counter and overlay to have bounding boxes");
    }
    expect(counterBox.x).toBeGreaterThanOrEqual(overlayBox.x - 1);
    expect(counterBox.x + counterBox.width).toBeLessThanOrEqual(
      overlayBox.x + overlayBox.width + 1,
    );
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
  });

  test("shows shared context once above the question on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Shared Context",
      { scenario: "clarification-multi" },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

    const context = session.clarificationContext();
    await expect(context).toHaveCount(1);
    await expect(context).toHaveText(
      "Picking the foundational stack.\n\nAnswer all three so we can move forward.",
    );
    await expect(context).not.toContainText(String.raw`\n`);
    await expect(context).toHaveCSS("font-size", "13px");
    await expect(context).toHaveCSS("margin-top", "12px");
    await expect(context).toHaveCSS("padding", "0px");
    await expect(context).toHaveCSS("border-width", "0px");
    await expect(context).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
    await expect(
      session.clarificationQuestionCards().getByTestId("clarification-context"),
    ).toHaveCount(0);

    const [contextBox, overlayBox] = await Promise.all([
      context.boundingBox(),
      session.clarificationOverlay().boundingBox(),
    ]);
    if (!contextBox || !overlayBox) {
      throw new Error("expected mobile shared context and overlay to have bounding boxes");
    }
    expect(contextBox.x).toBeGreaterThanOrEqual(overlayBox.x - 1);
    expect(contextBox.x + contextBox.width).toBeLessThanOrEqual(
      overlayBox.x + overlayBox.width + 1,
    );
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);

    await session.clarificationStep(1).tap();
    await expect(session.clarificationStep(1)).toHaveAttribute("data-active", "true");
    await expect(context).toHaveCount(1);
  });

  test("renders lightweight markdown without overflow and submits through formatted content", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarification Markdown",
      { scenario: "clarification-markdown" },
    );

    const overlay = session.clarificationOverlay();
    await expect(overlay).toBeVisible();
    const card = session.clarificationQuestionCardById("markdown");
    const option = session.clarificationOption("Postgres");
    const context = session.clarificationContext();

    await expect(card.getByTestId("clarification-question-title").locator("code")).toHaveText("DB");
    await expect(card.locator("ol > li")).toHaveCount(2);
    await expect(
      option.getByTestId("clarification-option-description").locator("strong"),
    ).toHaveText("production");
    await expect(option.locator("a")).toHaveCount(0);
    await expect(context.locator("strong")).toHaveText("Shared deployment context.");
    await expect(context.locator("table tr")).toHaveCount(2);
    const contextGuide = context.getByRole("link", { name: "context guide" });
    await expectClarificationReferencePopup(
      testPage,
      () => contextGuide.tap(),
      "https://example.com/context",
    );
    await expect(overlay).toBeVisible();

    const guidance = card.getByRole("link", { name: "storage guidance" });
    await expectClarificationReferencePopup(testPage, () => guidance.tap());
    await expect(overlay).toBeVisible();

    await option.scrollIntoViewIfNeeded();
    const [optionBox, overlayBox] = await Promise.all([
      option.boundingBox(),
      overlay.boundingBox(),
    ]);
    if (!optionBox || !overlayBox) {
      throw new Error("expected formatted mobile option and overlay to have bounding boxes");
    }
    expect(optionBox.x).toBeGreaterThanOrEqual(overlayBox.x - 1);
    expect(optionBox.x + optionBox.width).toBeLessThanOrEqual(overlayBox.x + overlayBox.width + 1);
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);

    await option.locator("code").tap();
    await session.submitClarification();
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(
      session
        .activeChat()
        .getByTestId("clarification-request-message")
        .locator("code")
        .filter({ hasText: "Postgres" }),
    ).toBeVisible();
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);
  });

  test("renders paragraph context Markdown and completes the question on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Context Paragraphs",
      { scenario: "clarification-context-paragraphs" },
    );
    const overlay = session.clarificationOverlay();
    const context = session.clarificationContext();

    await expect(overlay).toBeVisible({ timeout: 30_000 });
    await expect(context.locator("strong")).toHaveText("Shared deployment context.");
    const tableRegion = context.locator("[data-clarification-context-table-scroll]");
    await expect(context.locator("table tr")).toHaveCount(2);
    await expect
      .poll(() => tableRegion.evaluate((element) => element.scrollWidth > element.clientWidth))
      .toBe(true);
    const contextGuide = context.getByRole("link", { name: "context guide" });
    await expectClarificationReferencePopup(
      testPage,
      () => contextGuide.tap(),
      "https://example.com/context",
    );
    await expect(overlay).toBeVisible();
    await expect(session.clarificationQuestionCardById("context-paragraphs")).toBeVisible();
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);

    const option = session.clarificationOption("PostgreSQL");
    await option.scrollIntoViewIfNeeded();
    await option.tap();
    await session.submitClarification();
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
  });

  test("separates batch actions from the stepper while showing submission feedback", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 393, height: 852 });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarify Submit Feedback",
      { scenario: "clarification-multi" },
    );

    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    await session.clarificationOption("PostgreSQL").tap();
    await session.clarificationOption("Go").tap();
    await session.clarificationOption("Docker").tap();

    let releaseResponse = () => undefined;
    const heldResponse = new Promise<void>((resolve) => {
      releaseResponse = resolve;
    });
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      await heldResponse;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true }),
      });
    });

    const header = session.clarificationOverlay().getByTestId("clarification-overlay-header");
    const stepper = session.clarificationOverlay().getByTestId("clarification-stepper");
    const submit = session.clarificationSubmit();
    const skip = session.clarificationSkip();
    const collapse = session.clarificationCollapseToggle();
    await expect(submit).toBeEnabled();
    const [headerBox, stepperBox, idleSubmitBox, skipBox, collapseBox] = await Promise.all([
      header.boundingBox(),
      stepper.boundingBox(),
      submit.boundingBox(),
      skip.boundingBox(),
      collapse.boundingBox(),
    ]);
    if (!headerBox || !stepperBox || !idleSubmitBox || !skipBox || !collapseBox) {
      throw new Error("expected mobile clarification header controls to have bounding boxes");
    }
    await expectCompactPhoneAction(submit);
    await expectCompactPhoneAction(skip);
    await expectCompactPhoneAction(collapse);

    expect(idleSubmitBox.y).toBeGreaterThanOrEqual(stepperBox.y + stepperBox.height + 4);
    expect(skipBox.height).toBeGreaterThanOrEqual(44);
    expect(skipBox.width).toBeGreaterThanOrEqual(44);
    expect(collapseBox.height).toBeGreaterThanOrEqual(44);
    expect(collapseBox.width).toBeGreaterThanOrEqual(44);
    expect(idleSubmitBox.x).toBeGreaterThanOrEqual(headerBox.x);
    expect(collapseBox.x + collapseBox.width).toBeLessThanOrEqual(headerBox.x + headerBox.width);
    await prCapture.screenshot("clarification-header-393", {
      caption: "Clarification header actions use compact phone faces.",
      locator: header,
    });
    await testPage.setViewportSize({ width: 320, height: 800 });
    await expectCompactPhoneAction(submit);
    await expectCompactPhoneAction(skip);
    await expectCompactPhoneAction(collapse);
    await prCapture.screenshot("clarification-header-320", {
      caption: "Clarification header actions fit the 320px phone width.",
      locator: header,
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("clarification-header-320-dark", {
      caption: "Clarification header actions remain visible in dark mode.",
      locator: header,
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    await testPage.setViewportSize({ width: 393, height: 852 });
    try {
      await submit.tap();
      await expect(submit).toContainText("Submitting");
      await expect(submit).toBeDisabled();
      const status = session.clarificationSubmittingStatus();
      await expect(status).toBeVisible();
      await expect(status).toHaveAttribute("aria-label", "Submitting…");
      await expect(status).not.toHaveAttribute("aria-hidden");
      await expect(submit).toHaveAttribute("aria-label", "Submit");
      await expect(submit.locator('[role="status"]')).toHaveCount(0);
      await expect(submit.locator("svg.tabler-icon-check")).toHaveCount(0);
      const statusPrecedesSkip = await header.evaluate((node) => {
        const submitting = node.querySelector('[data-testid="clarification-submitting-status"]');
        const headerSkip = node.querySelector('[data-testid="clarification-skip"]');
        return Boolean(
          submitting &&
          headerSkip &&
          submitting.compareDocumentPosition(headerSkip) & Node.DOCUMENT_POSITION_FOLLOWING,
        );
      });
      expect(statusPrecedesSkip).toBe(true);
      const [pendingSubmitBox, pendingSkipBox, pendingCollapseBox] = await Promise.all([
        submit.boundingBox(),
        skip.boundingBox(),
        collapse.boundingBox(),
      ]);
      if (!pendingSubmitBox || !pendingSkipBox || !pendingCollapseBox) {
        throw new Error("expected pending mobile clarification controls to have bounding boxes");
      }
      await expectCompactPhoneAction(submit);
      await expectCompactPhoneAction(skip);
      await expectCompactPhoneAction(collapse);
      expect(pendingSkipBox.height).toBeGreaterThanOrEqual(44);
      expect(pendingSkipBox.width).toBeGreaterThanOrEqual(44);
      expect(pendingCollapseBox.height).toBeGreaterThanOrEqual(44);
      expect(pendingCollapseBox.width).toBeGreaterThanOrEqual(44);
      await expect(
        testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).resolves.toBe(true);

      expect(idleSubmitBox.height).toBeGreaterThanOrEqual(44);
      expect(pendingSubmitBox.height).toBeGreaterThanOrEqual(44);
      expect(Math.abs(pendingSubmitBox.height - idleSubmitBox.height)).toBeLessThanOrEqual(1);
    } finally {
      releaseResponse();
    }
    await expect(session.clarificationOverlay()).not.toBeVisible({ timeout: 30_000 });
  });

  test("expands within the phone host and keeps phone and desktop sizes separate with a draft", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 393, height: 852 });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Clarification Resize",
      { scenario: "clarification-context-paragraphs" },
    );

    const container = session.clarificationBar();
    const input = session.clarificationInput();
    await expect(container).toBeVisible({ timeout: 30_000 });
    await input.fill("Phone draft remains here.");
    const sizeToggle = container.getByTestId("clarification-panel-size-toggle");
    await expect(sizeToggle).toHaveCount(1);
    await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");
    const phoneBox = await sizeToggle.boundingBox();
    if (!phoneBox) throw new Error("mobile size control is not measurable");
    expect(phoneBox.height).toBeGreaterThanOrEqual(44);
    expect(phoneBox.width).toBeGreaterThanOrEqual(44);
    await expect(sizeToggle).toBeEnabled();
    await sizeToggle.tap();
    await expect.poll(() => panelFillsCurrentHost(container)).toBe(true);
    await expect(sizeToggle).toHaveAttribute("aria-label", "Restore");

    await testPage.setViewportSize({ width: 900, height: 900 });
    await expect.poll(() => container.evaluate((el) => (el as HTMLElement).style.height)).toBe("");
    await expect(input).toHaveValue("Phone draft remains here.");
    await input.fill("Desktop draft remains here.");
    await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");
    await expect(sizeToggle).toBeEnabled();
    await sizeToggle.click();
    await expect.poll(() => panelFillsCurrentHost(container)).toBe(true);
    await expect(sizeToggle).toHaveAttribute("aria-label", "Restore");

    await testPage.setViewportSize({ width: 393, height: 852 });
    await expect.poll(() => panelFillsCurrentHost(container)).toBe(true);
    await expect(input).toHaveValue("Desktop draft remains here.");
    await expect(sizeToggle).toHaveAttribute("aria-label", "Restore");
    await sizeToggle.tap();
    await expect.poll(() => container.evaluate((el) => (el as HTMLElement).style.height)).toBe("");
    await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");

    await testPage.setViewportSize({ width: 900, height: 900 });
    await expect.poll(() => panelFillsCurrentHost(container)).toBe(true);
    await expect(input).toHaveValue("Desktop draft remains here.");
    await testPage.setViewportSize({ width: 393, height: 500 });
    await expect(sizeToggle).toBeVisible();
    await expect(sizeToggle).toHaveAttribute("aria-label", "Expand");
    await expect(sizeToggle).toHaveAttribute("aria-disabled", "true");
    const constrainedBox = await sizeToggle.boundingBox();
    expect(constrainedBox).not.toBeNull();
    expect(constrainedBox!.height).toBeGreaterThanOrEqual(44);
    expect(constrainedBox!.width).toBeGreaterThanOrEqual(44);
    await expect(sizeToggle).toHaveCount(1);
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);
  });
});

test.describe("Mobile superseded detached clarification stays history", () => {
  for (const status of ["answered", "rejected"] as SupersededClarificationStatus[]) {
    test(`does not reactivate the older detached question after the current question is ${status}`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(60_000);
      const fixture = await seedSupersededClarification(
        apiClient,
        seedData,
        `Mobile superseded detached clarification - ${status}`,
        status,
      );
      await expectCleanSupersededProjection(apiClient, fixture.sessionId);

      let responseAttempts = 0;
      await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
        responseAttempts += 1;
        await route.abort();
      });

      const firstWatcher = watchWs(testPage);
      const firstMessages = firstWatcher.waitForResponse("message.list");
      await testPage.goto(`/t/${fixture.taskId}`);
      await firstMessages;

      const firstLoad = await expectNoActiveSupersededQuestion(testPage, fixture);
      const answerAction = firstLoad.historical.getByTestId("clarification-answer-as-new-message");
      await expect(answerAction).toBeVisible();
      await answerAction.tap();
      const lateClose = firstLoad.historical.getByTestId("clarification-late-close");
      await expect(lateClose).toBeVisible();
      await expect(firstLoad.session.clarificationBar()).toBeHidden();
      await lateClose.tap();
      await expect(lateClose).toBeHidden();
      expect(responseAttempts).toBe(0);

      await expectCleanSupersededProjection(apiClient, fixture.sessionId);

      const reloadWatcher = watchWs(testPage);
      const reloadMessages = reloadWatcher.waitForResponse("message.list");
      await testPage.reload();
      await reloadMessages;

      const reloaded = await expectNoActiveSupersededQuestion(testPage, fixture);
      await expect(
        reloaded.historical.getByTestId("clarification-answer-as-new-message"),
      ).toBeVisible();
      expect(responseAttempts).toBe(0);
      await expectCleanSupersededProjection(apiClient, fixture.sessionId);
    });
  }
});

test.describe("question draft navigation", () => {
  test.describe.configure({ retries: 1, timeout: 180_000 });

  async function createPendingClarificationTask(
    apiClient: ApiClient,
    seedData: SeedData,
    title: string,
  ) {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      title,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification-multi",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("clarification task has no session");
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification task should block on its questions",
      timeout: 60_000,
    });
    return { ...task, sessionId: task.session_id };
  }

  async function openTaskFromPicker(testPage: Page, taskId: string) {
    await openPhoneTaskSwitcher(testPage);
    const sheet = testPage.getByRole("dialog", { name: "Tasks", exact: true });
    await expect(sheet).toBeVisible();
    await sheet.locator(`[data-task-row-id="${taskId}"]`).tap();
    await expect(testPage).toHaveURL(new RegExp(`/t/${taskId}(?:\\?|$)`));
  }

  test("retains and submits phone answers across task-picker navigation", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const first = await createPendingClarificationTask(
      apiClient,
      seedData,
      "Mobile Draft Navigation First",
    );
    const second = await createPendingClarificationTask(
      apiClient,
      seedData,
      "Mobile Draft Navigation Second",
    );

    await testPage.goto(`/t/${first.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const overlay = session.clarificationOverlay();
    await expect(overlay).toBeVisible({ timeout: 30_000 });

    await session.clarificationOption("PostgreSQL").tap();
    await expect(session.clarificationStep(1)).toHaveAttribute("data-active", "true");
    await session.clarificationInput().fill("Use Go and TypeScript");
    await expect(session.clarificationInput()).toHaveValue("Use Go and TypeScript");

    let respondRequests = 0;
    testPage.on("request", (request) => {
      if (request.method() !== "POST") return;
      if (/^\/api\/v1\/clarification\/[^/]+\/respond$/.test(new URL(request.url()).pathname)) {
        respondRequests += 1;
      }
    });

    await openTaskFromPicker(testPage, second.id);
    await expect(session.clarificationOverlay()).toBeVisible();
    await openTaskFromPicker(testPage, first.id);

    await expect(session.clarificationOverlay()).toBeVisible();
    await expect(session.clarificationStep(1)).toHaveAttribute("data-active", "true");
    await expect(session.clarificationInput()).toHaveValue("Use Go and TypeScript");
    expect(respondRequests).toBe(0);
    await session.clarificationStep(0).tap();
    await expect(session.clarificationOption("PostgreSQL")).toHaveAttribute(
      "data-selected",
      "true",
    );
    await session.clarificationStep(1).tap();
    await session.clarificationStep(2).tap();
    await session.clarificationOption("Docker").tap();
    await expect(session.clarificationSubmit()).toBeEnabled();
    await expect(
      testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).resolves.toBe(true);

    const responded = waitForHttp(testPage, "POST", /^\/api\/v1\/clarification\/[^/]+\/respond$/);
    await session.clarificationSubmit().tap();
    await responded;
    await expect(session.idleInput()).toBeVisible();

    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(first.sessionId);
        return messages
          .filter((message) => message.type === "clarification_request")
          .map((message) => message.metadata?.status);
      })
      .toEqual(["answered", "answered", "answered"]);
    const { messages } = await apiClient.listSessionMessages(first.sessionId);
    expect(
      messages.find(
        (message) =>
          message.type === "clarification_request" && message.metadata?.question_id === "language",
      )?.metadata?.response,
    ).toMatchObject({ custom_text: "Use Go and TypeScript" });

    await openTaskFromPicker(testPage, second.id);
    await openTaskFromPicker(testPage, first.id);
    await expect(session.idleInput()).toBeVisible();
    await expect(session.clarificationOverlay()).toHaveCount(0);
  });
});
