import { type Locator, type Page } from "@playwright/test";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import {
  expandComposerViewport,
  expectReachableComposerOption,
  offsetComposerViewport,
  setComposerKeyboardOverlay,
} from "../../helpers/composer-visual-viewport";

const PROMPT_NAME = "mobile-prompt-mention-viewport";
const PROMPT_CONTENT = "Mobile custom prompt content";

async function openReadyTask(page: Page, apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Mobile Prompt Mention Viewport",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return { session, sessionId: task.session_id };
}

async function composerGeometry(shell: Locator) {
  return shell.evaluate((element) => {
    const viewport = window.visualViewport!;
    const bounds = element.getBoundingClientRect();
    const send = element.querySelector('[data-testid="submit-message-button"]')!;
    const sendBounds = send.getBoundingClientRect();
    const viewportBottom = viewport.offsetTop + viewport.height;
    const sendCenter = document.elementFromPoint(
      sendBounds.left + sendBounds.width / 2,
      sendBounds.top + sendBounds.height / 2,
    );
    return {
      layoutHeight: window.innerHeight,
      viewportBottom,
      composerBottom: bounds.bottom,
      bottomInset: Math.round(viewportBottom - bounds.bottom),
      composerFits: bounds.top >= viewport.offsetTop - 1 && bounds.bottom <= viewportBottom + 1,
      sendReachable: sendBounds.bottom <= viewportBottom + 1 && send.contains(sendCenter),
    };
  });
}

// @covers AC-UI-PHONE-COMPOSER-001.8
test("keeps the task composer above an overlay keyboard", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { session, sessionId } = await openReadyTask(testPage, apiClient, seedData);
  const editor = await session.composerReady();
  const shell = session.activeChat().getByTestId("chat-input-editor-shell");
  const send = shell.getByTestId("submit-message-button");
  const draft = "Keep this phone draft above the keyboard.";
  await editor.tap();
  await editor.fill(draft);
  await expect(send).toBeEnabled();

  const { layoutHeight, bottomInset } = await composerGeometry(shell);
  const states = [
    { name: "overlay-keyboard", occlusion: 300, offsetTop: 0 },
    { name: "panned-keyboard", occlusion: 200, offsetTop: 100 },
    { name: "keyboard-dismissed", occlusion: 0, offsetTop: 0 },
    { name: "keyboard-reopened", occlusion: 300, offsetTop: 0 },
  ];
  for (const { name, occlusion, offsetTop } of states) {
    await setComposerKeyboardOverlay(testPage, occlusion, offsetTop);
    await expect
      .poll(() => composerGeometry(shell), { message: name })
      .toMatchObject({
        layoutHeight,
        viewportBottom: layoutHeight - occlusion,
        bottomInset,
        composerFits: true,
        sendReachable: true,
      });
    await expect(editor).toHaveText(draft);
    await expect(editor).toBeFocused();
    if (name !== "keyboard-reopened") await prCapture.screenshot(name);
  }

  await send.tap();
  await session.waitForChatIdle({ timeout: 30_000 });
  const { messages } = await apiClient.listSessionMessages(sessionId);
  expect(
    messages.filter((message) => message.author_type === "user" && message.content === draft),
  ).toHaveLength(1);
});

// @covers AC-UI-COMPOSER-OVERLAY-001.1
// @covers AC-UI-COMPOSER-OVERLAY-001.3
// @covers AC-UI-COMPOSER-OVERLAY-001.4
// @covers AC-UI-COMPOSER-OVERLAY-001.5
test("keeps custom prompts directly above a keyboard-resized mobile composer", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const prompt = await apiClient.createPrompt(PROMPT_NAME, PROMPT_CONTENT);
  try {
    const { session } = await openReadyTask(testPage, apiClient, seedData);
    const editor = await session.composerReady();
    await editor.tap();
    await editor.fill("");
    const viewport = testPage.viewportSize();
    expect(viewport).not.toBeNull();
    // Playwright cannot open an OS keyboard. Resize the page itself so the
    // mobile layout and focused composer reflow into the reduced visible area.
    // Overriding visualViewport alone would describe the composer as occluded.
    await testPage.setViewportSize({ width: viewport!.width, height: 420 });
    await editor.pressSequentially("@mobile-prompt");

    const menu = testPage.getByRole("listbox", { name: /Mention tasks, files, prompts/i });
    const surface = testPage.getByTestId("mention-menu");
    const option = menu.getByRole("option").filter({ hasText: PROMPT_NAME });
    await expect(menu).toBeVisible();
    await expect(option).toBeVisible();

    const [menuBox, composerBox] = await Promise.all([
      surface.boundingBox(),
      session.activeChat().getByTestId("chat-input-editor-shell").boundingBox(),
    ]);
    expect(menuBox).not.toBeNull();
    expect(composerBox).not.toBeNull();
    expect(Math.abs(menuBox!.y + menuBox!.height - composerBox!.y)).toBeLessThanOrEqual(8);

    const geometry = await surface.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return {
        top: rect.top,
        bottom: rect.bottom,
        viewportTop: window.visualViewport?.offsetTop ?? 0,
        viewportBottom: window.visualViewport
          ? window.visualViewport.offsetTop + window.visualViewport.height
          : window.innerHeight,
        rowHeight: element.querySelector<HTMLElement>("[role='option']")?.getBoundingClientRect()
          .height,
        hasHorizontalOverflow:
          document.documentElement.scrollWidth > document.documentElement.clientWidth,
      };
    });
    expect(geometry.top).toBeGreaterThanOrEqual(geometry.viewportTop);
    expect(geometry.bottom).toBeLessThanOrEqual(geometry.viewportBottom + 1);
    expect(geometry.rowHeight).toBeGreaterThanOrEqual(44);
    expect(geometry.hasHorizontalOverflow).toBe(false);

    await prCapture.screenshot("mobile-composer-prompt-menu", {
      caption:
        "Saved-prompt suggestions stay attached directly above the keyboard-resized composer",
    });

    await option.tap();
    await expect(menu).toHaveCount(0);
    await expect(editor).toContainText(PROMPT_NAME);
    await expect(editor).toBeFocused();
  } finally {
    await apiClient.deletePrompt(prompt.id).catch(() => undefined);
  }
});

// @covers AC-UI-COMPOSER-OVERLAY-001.1
// @covers AC-UI-COMPOSER-OVERLAY-001.2
// @covers AC-UI-COMPOSER-OVERLAY-001.4
test("keeps custom prompts reachable with the caret above an offset visual viewport", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const prompt = await apiClient.createPrompt(PROMPT_NAME, PROMPT_CONTENT);
  try {
    const { session, sessionId } = await openReadyTask(testPage, apiClient, seedData);
    const editor = await session.composerReady();
    await editor.tap();
    await editor.fill("");
    const initialMessages = (await apiClient.listSessionMessages(sessionId)).messages;
    await offsetComposerViewport(testPage);
    await editor.pressSequentially("@mobile-prompt");

    const menu = testPage.getByRole("listbox", { name: /Mention tasks, files, prompts/i });
    const surface = testPage.getByTestId("mention-menu");
    const option = menu.getByRole("option").filter({ hasText: PROMPT_NAME });
    await expectReachableComposerOption(surface, option);
    await expandComposerViewport(testPage);
    await expectReachableComposerOption(surface, option);
    await option.tap();
    await expect(menu).toHaveCount(0);
    await expect(editor).toContainText(PROMPT_NAME);
    await expect(editor).toBeFocused();
    expect((await apiClient.listSessionMessages(sessionId)).messages).toHaveLength(
      initialMessages.length,
    );
  } finally {
    await apiClient.deletePrompt(prompt.id).catch(() => undefined);
  }
});
