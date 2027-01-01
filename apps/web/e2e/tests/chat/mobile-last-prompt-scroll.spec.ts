// Mobile always shows both scroll buttons (scroll-to-last-prompt and
// scroll-to-start); the anchored bar is a desktop-only affordance and never
// renders on mobile, even when "Show anchored prompt bar" is enabled.
import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import {
  FIRST_PROMPT_MARKER,
  LAST_PROMPT_MARKER,
  expectPromptAlignedAtStart,
  persistedLastPromptId,
  seedScrolledPastLastPrompt,
} from "./last-prompt-scroll-helpers";
import { watchWs } from "../../helpers/causal-waits";
import {
  multilineHeldPrompt,
  promptRowGeometry,
  seedPreparedHistoryTask,
  stabilizeTranscriptLayout,
  waitForAgentReply,
  waitForChatMessageAdded,
  waitForTranscriptEnd,
} from "./reading-stability-helpers";

test.afterEach(async ({ apiClient }) => {
  await apiClient.saveUserSettings({
    show_anchored_prompt_bar: false,
    show_scroll_to_last_prompt: true,
    show_scroll_to_start: false,
    show_transcript_auto_scroll_control: true,
  });
});

test("mobile falls back to the scroll buttons even with the anchored bar configured", async ({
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
    "mobile-last-prompt-scroll",
    { sendViaButton: true },
  );
  const chat = session.activeChat();
  const lastMarker = chat.getByText(LAST_PROMPT_MARKER, { exact: false }).first();
  const firstMarker = chat.getByText(FIRST_PROMPT_MARKER, { exact: false }).first();
  await expect(lastMarker).not.toBeInViewport();
  await expect(firstMarker).not.toBeInViewport();

  // No anchored bar on mobile regardless of the configured preference.
  await expect(chat.getByTestId("anchored-last-prompt-bar")).toHaveCount(0);

  const lastPromptButton = chat.getByTestId("scroll-to-last-prompt-button");
  await expect(lastPromptButton).toBeVisible();
  await lastPromptButton.click();
  await expect(lastMarker).toBeInViewport({ timeout: 10_000 });

  const startButton = chat.getByTestId("scroll-to-start-button");
  await expect(startButton).toBeVisible();
  await startButton.click();
  await expect(firstMarker).toBeInViewport({ timeout: 10_000 });
});

// @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22
test("send-lines: phone multiline prompt stays visible and follows a delayed reply", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  const ws = watchWs(testPage);
  const { session, chat, list } = await seedPreparedHistoryTask(
    testPage,
    apiClient,
    seedData,
    "Mobile last prompt send lines",
  );
  const sessionId = await chat.getAttribute("data-session-id");
  if (!sessionId) throw new Error("active chat is missing data-session-id");
  await waitForTranscriptEnd(list, 10);
  const marker = "MOBILE-LAST-SEND-LINES";
  const releaseFile = path.join(backend.tmpDir, `mobile-last-send-lines-${randomUUID()}.release`);
  const promptAdded = waitForChatMessageAdded(ws, sessionId, "user", marker);
  await session.sendMessageViaButton(multilineHeldPrompt(releaseFile, 9, marker));
  await promptAdded;
  const lastLine = `${marker.toLowerCase()}-last-line`;
  await expect(chat.locator("[id^='msg-']").filter({ hasText: lastLine })).toBeVisible({
    timeout: 15_000,
  });
  await stabilizeTranscriptLayout(testPage, list);
  const geometry = await promptRowGeometry(list, marker, lastLine);
  expect(geometry.lastLineTop).not.toBeNull();
  expect(geometry.lastLineBottom).not.toBeNull();
  expect(geometry.lastLineTop!).toBeGreaterThanOrEqual(geometry.listTop - 1);
  expect(geometry.lastLineBottom!).toBeLessThanOrEqual(geometry.listBottom + 1);
  const replyAdded = waitForChatMessageAdded(ws, sessionId, "agent", marker, true);
  await writeFile(releaseFile, "release");
  await replyAdded;
  await waitForAgentReply(chat, marker, 15_000);
  await session.waitForChatIdle({ timeout: 30_000 });
  await waitForTranscriptEnd(list);
});

test("phone reaches an unloaded last prompt without rendering the desktop bar", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(150_000);
  await apiClient.saveUserSettings({ show_anchored_prompt_bar: true });
  let sessionId = "";
  const session = await seedScrolledPastLastPrompt(
    testPage,
    apiClient,
    seedData,
    "unloaded-last-prompt-phone",
    {
      sendViaButton: true,
      trailingFillerCount: 120,
      reloadAfterSeeding: true,
      onSessionId: (id) => {
        sessionId = id;
      },
    },
  );
  const promptId = await persistedLastPromptId(apiClient, sessionId);

  const chat = session.activeChat();
  const row = chat.locator(`#msg-${promptId}`);
  await expect(chat.getByTestId("anchored-last-prompt-bar")).toHaveCount(0);
  await expect(row).toHaveCount(0);
  const control = chat.getByTestId("scroll-to-last-prompt-button");
  await expect(control).toBeVisible({ timeout: 15_000 });
  await control.click();
  await expect(row).toHaveCount(1);
  await expectPromptAlignedAtStart(row);
});
