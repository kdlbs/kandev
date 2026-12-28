import { revealTurnRow } from "../../helpers/chat-activity";
import { type Locator, type Page, type Response } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { WsWatcher } from "../../helpers/causal-waits";
import type { BackendContext } from "../../fixtures/backend";

/**
 * Shared Quick Chat drivers. Kept out of the spec files so several specs
 * (single-client behaviour and cross-device sync) can drive the same surface
 * without duplicating its eager-init timing workarounds.
 */

const SETTLED_SESSION_STATES = new Set([
  "IDLE",
  "WAITING_FOR_INPUT",
  "COMPLETED",
  "FAILED",
  "CANCELLED",
]);
const ACTIVE_SESSION_STATES = new Set(["STARTING", "RUNNING"]);

export function quickChatTabReferences(dialog: Locator): Promise<string[]> {
  return dialog
    .getByTestId("quick-chat-sortable-tab")
    .evaluateAll((tabs) =>
      tabs
        .map((tab) => tab.getAttribute("data-tab-reference"))
        .filter((reference): reference is string => Boolean(reference)),
    );
}

/**
 * A Quick Chat baseline requires a settled session and a completed opening turn.
 */
export async function waitForSessionSettledBaseline(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const [{ sessions }, { turns }] = await Promise.all([
          apiClient.listTaskSessions(taskId),
          apiClient.listSessionTurns(sessionId),
        ]);
        const session = sessions.find((candidate) => candidate.id === sessionId);
        return (
          !!session &&
          SETTLED_SESSION_STATES.has(session.state) &&
          turns.some((turn) => turn.metadata?.lifecycle_only !== true && !!turn.completed_at)
        );
      },
      {
        timeout: 30_000,
        message: `session ${sessionId} did not reach a settled baseline`,
      },
    )
    .toBe(true);
}

/**
 * Wait for the settle transition caused by the next turn. Requiring an active
 * old state prevents a queued startup/previous-turn notification from being
 * mistaken for the response to the message under test.
 */
export function waitForSessionSettled(ws: WsWatcher, sessionId: string) {
  return ws.waitForEvent("session.state_changed", {
    where: (payload) => {
      const oldState = payload.old_state;
      const newState = payload.new_state;
      return (
        payload.session_id === sessionId &&
        typeof oldState === "string" &&
        ACTIVE_SESSION_STATES.has(oldState) &&
        typeof newState === "string" &&
        SETTLED_SESSION_STATES.has(newState)
      );
    },
  });
}

export async function openQuickChatSetup(page: Page, navigateHome = true): Promise<Locator> {
  if (navigateHome) {
    await page.goto("/");
    await page.waitForLoadState("networkidle");
  }

  if (navigateHome) {
    // Open Quick Chat via keyboard shortcut (Cmd+Shift+Q / Ctrl+Shift+Q).
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await page.keyboard.press(`${modifier}+Shift+q`);
  } else {
    await page.getByTestId("sidebar-quick-chat-shortcut").click();
  }

  // Wait for Quick Chat dialog.
  const dialog = page.getByRole("dialog", { name: "Quick Chat" });
  await expect(dialog).toBeVisible({ timeout: 10_000 });

  // If a stale session tab is showing, click "+" to start a fresh setup form.
  const setup = dialog.getByTestId("quick-chat-setup");
  if (!(await setup.isVisible({ timeout: 1_000 }).catch(() => false))) {
    await openNewQuickChatSetup(dialog, page);
  }
  await expect(setup).toBeVisible({ timeout: 5_000 });
  return dialog;
}

/** Finish the owned menu's exit and focus return before opening a setup picker. */
export async function openNewQuickChatSetup(dialog: Locator, page: Page): Promise<void> {
  const trigger = dialog.getByTestId("quick-chat-add-menu-trigger");
  await trigger.click();
  const menu = page.getByTestId("quick-chat-add-menu-content");
  await menu.getByTestId("quick-chat-new-agent").click();
  await expect(menu).toHaveCount(0, { timeout: 5_000 });
  await expect(trigger).toBeFocused({ timeout: 5_000 });
  await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible({ timeout: 5_000 });
}

export async function prepareMockCodexProfile(apiClient: ApiClient, backend: BackendContext) {
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
  const { agents } = await apiClient.listAgents();
  const codex = agents.find((agent) => agent.name === "codex-acp");
  if (!codex) throw new Error("E2E backend did not register the mock Codex ACP agent");

  const profile =
    codex.profiles.find((candidate) => candidate.enabled && candidate.model !== "") ??
    (await apiClient.createAgentProfile(codex.id, "Quick Chat rate-limit retry", {
      model: "mock-fast",
    }));
  if (!profile.enabled) throw new Error("mock Codex retry profile is disabled");
}

export async function selectAgentIfNeeded(
  dialog: Locator,
  page: Page,
  preferredAgentName?: string,
) {
  const selector = dialog.getByTestId("agent-profile-selector");
  await expect(selector).toBeVisible({ timeout: 10_000 });
  const selectedProfile = await selector.innerText();
  const normalizedPreferredAgentName = preferredAgentName?.toLowerCase();
  const shouldSelect = preferredAgentName
    ? !selectedProfile.toLowerCase().includes(normalizedPreferredAgentName ?? "")
    : selectedProfile.includes("Select agent");
  if (shouldSelect) {
    // Keep the picker open while its options render. Retrying the click can
    // toggle the popover closed before a slow profile catalog becomes usable.
    if ((await selector.getAttribute("aria-expanded")) !== "true") {
      await selector.click();
    }
    await expect(selector).toHaveAttribute("aria-expanded", "true", { timeout: 10_000 });
    const option = preferredAgentName
      ? page.getByRole("option").filter({ hasText: preferredAgentName }).first()
      : page.getByRole("option").first();
    await expect(option).toBeVisible({ timeout: 10_000 });
    await option.click();
    if (preferredAgentName) {
      await expect
        .poll(async () => (await selector.innerText()).toLowerCase(), { timeout: 10_000 })
        .toContain(preferredAgentName.toLowerCase());
    } else {
      await expect(selector).not.toContainText("Select agent", { timeout: 10_000 });
    }
    await expect(page.getByTestId("quick-chat-agent-picker-content")).toBeHidden({
      timeout: 5_000,
    });
  }
}

export async function addQuickChatRepository(
  dialog: Locator,
  page: Page,
  repositoryId: string,
  mobile: boolean,
): Promise<void> {
  const trigger = dialog.getByTestId(mobile ? "mobile-repository-manager" : "add-repository");
  await expect(trigger).toBeVisible();
  if (mobile) await trigger.tap();
  else await trigger.click();

  const sourceSurface = page.getByTestId(
    mobile ? "mobile-repository-sheet-content" : "workspace-source-menu",
  );
  await expect(sourceSurface).toBeVisible();
  if (
    mobile &&
    (await sourceSurface
      .getByTestId("mobile-repository-management")
      .isVisible()
      .catch(() => false))
  ) {
    await sourceSurface.getByTestId("mobile-repository-add").tap();
  }
  const option = sourceSurface.locator(
    `[data-testid="task-repository-local-option"][data-repository-id="${repositoryId}"]`,
  );
  await expect(option).toBeVisible();
  // Selecting is idempotent (an already-selected repository is ignored), so retrying a lost tap is safe.
  await expect(async () => {
    if (await option.isVisible()) {
      if (mobile) await option.tap();
      else await option.click();
    }
    await expect(sourceSurface).toBeHidden({ timeout: 2_000 });
  }).toPass({ timeout: 15_000 });
}

export async function addQuickChatFolder(
  dialog: Locator,
  page: Page,
  folderPath: string,
  mobile: boolean,
): Promise<void> {
  const trigger = dialog.getByTestId(mobile ? "mobile-repository-manager" : "add-repository");
  await expect(trigger).toBeVisible();
  if (mobile) await trigger.tap();
  else await trigger.click();

  const sourceSurface = page.getByTestId(
    mobile ? "mobile-repository-sheet-content" : "workspace-source-menu",
  );
  await expect(sourceSurface).toBeVisible();
  if (
    mobile &&
    (await sourceSurface
      .getByTestId("mobile-repository-management")
      .isVisible()
      .catch(() => false))
  ) {
    await sourceSurface.getByTestId("mobile-repository-add").tap();
  }
  const folderTab = sourceSurface.getByTestId("workspace-source-menu-folder");
  if (mobile) await folderTab.tap();
  else await folderTab.click();

  const input = sourceSurface.getByTestId("folder-picker-path-input");
  await expect(input).toBeVisible();
  await input.fill(folderPath);
  const go = sourceSurface.getByTestId("folder-picker-path-go");
  if (mobile) await go.tap();
  else await go.click();
  const choose = sourceSurface.getByTestId("folder-picker-choose");
  await expect(choose).toBeEnabled({ timeout: 15_000 });
  if (mobile) await choose.tap();
  else await choose.click();
  await expect(sourceSurface).toBeHidden();
}

export async function addQuickChatRemoteRepository(
  dialog: Locator,
  page: Page,
  remoteUrl: string,
  mobile: boolean,
): Promise<void> {
  const trigger = dialog.getByTestId(mobile ? "mobile-repository-manager" : "add-repository");
  await expect(trigger).toBeVisible();
  if (mobile) await trigger.tap();
  else await trigger.click();

  const sourceSurface = page.getByTestId(
    mobile ? "mobile-repository-sheet-content" : "workspace-source-menu",
  );
  await expect(sourceSurface).toBeVisible();
  if (
    mobile &&
    (await sourceSurface
      .getByTestId("mobile-repository-management")
      .isVisible()
      .catch(() => false))
  ) {
    await sourceSurface.getByTestId("mobile-repository-add").tap();
  }
  const repositoryTab = sourceSurface.getByTestId("workspace-source-menu-repository");
  if (mobile) await repositoryTab.tap();
  else await repositoryTab.click();
  const input = sourceSurface
    .getByTestId("task-repository-picker")
    .getByTestId("task-repository-picker-input");
  await input.fill(remoteUrl);
  await input.press("Enter");
  await expect(sourceSurface).toBeHidden();
}

export async function waitForQuickChatComposerReady(dialog: Locator): Promise<Locator> {
  const editor = dialog.locator(".tiptap.ProseMirror:visible").first();
  await expect(editor).toBeVisible({ timeout: 15_000 });
  const send = dialog.getByTestId("submit-message-button");
  await expect(send).toBeVisible({ timeout: 30000 });
  if (await dialog.getByTestId("phone-composer-more").isVisible()) {
    // An empty phone draft disables Send even after startup finishes.
    await expect(dialog.getByTestId("chat-input-area")).toHaveAttribute(
      "data-input-mode",
      "direct",
      { timeout: 30000 },
    );
  } else {
    await expect(send).toBeEnabled({ timeout: 30000 });
  }
  await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 30_000 });
  return editor;
}

/**
 * Wait for Quick Chat to accept a direct prompt instead of queueing it behind
 * the active turn. The composer remains editable while the agent is running,
 * so checking editability alone can submit a message too early.
 */
export async function waitForQuickChatDirectInput(dialog: Locator): Promise<void> {
  await expect(dialog.getByTestId("chat-input-area")).toHaveAttribute("data-input-mode", "direct", {
    timeout: 15_000,
  });
  if (!(await dialog.getByTestId("phone-composer-more").isVisible())) {
    await expect(dialog.getByTestId("submit-message-button")).toBeEnabled({ timeout: 15_000 });
  }
  const idlePlaceholder = dialog
    .locator(
      '[data-placeholder="Continue working on the task..."]:visible, [data-placeholder="Continue working on the plan..."]:visible, [data-placeholder="Continue working on the file..."]:visible',
    )
    .first();
  const editor = dialog.locator('.tiptap.ProseMirror[contenteditable="true"]:visible').first();
  await expect(idlePlaceholder).toBeVisible({ timeout: 15_000 });
  await expect(editor).toBeEditable({ timeout: 15_000 });
}

export async function startQuickChatFromSetup(
  dialog: Locator,
  page: Page,
  openingPrompt = "Please get ready for my next question.",
  startResponse?: Promise<Response>,
) {
  await selectAgentIfNeeded(dialog, page);
  const response = page.waitForResponse(
    (candidate) =>
      candidate.request().method() === "POST" &&
      new URL(candidate.url()).pathname.endsWith("/quick-chat"),
  );
  await dialog.getByTestId("task-description-input").fill(openingPrompt);
  await expect(dialog.getByTestId("quick-chat-send")).toBeEnabled({ timeout: 10_000 });
  await dialog.getByTestId("quick-chat-send").click();
  const started = (await (await response).json()) as {
    task_id: string;
    session_id: string;
  };

  if (startResponse) await startResponse;

  // The composer is intentionally editable during STARTING, so editability
  // alone is no longer a readiness signal. Wait for the submit gate to clear
  // before callers begin a turn; this keeps tests from typing into a draft that
  // cannot yet be submitted.
  await waitForQuickChatComposerReady(dialog);
  await waitForQuickChatDirectInput(dialog);
  return started;
}

export async function openQuickChatWithAgent(
  page: Page,
  navigateHome = true,
  startResponse?: Promise<Response>,
): Promise<Locator> {
  const dialog = await openQuickChatSetup(page, navigateHome);
  await startQuickChatFromSetup(dialog, page, undefined, startResponse);
  // The composer becomes usable before the session model catalog is hydrated.
  // Wait for the model control as well so callers can immediately inspect or
  // change the session configuration without racing that second readiness gate.
  await expect(dialog.getByRole("button", { name: "Session model settings" })).toBeVisible({
    timeout: 30_000,
  });
  return dialog;
}

export async function sendQuickChatMessage(dialog: Locator, page: Page, text: string) {
  const editor = dialog.locator(".tiptap.ProseMirror");
  // Retry draft preparation across eager-init remounts. Submission is performed
  // once because the draft clears asynchronously after the acknowledgement.
  await expect(async () => {
    await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 1_000 });
    await editor.click({ timeout: 1_000 });
    await editor.fill(text, { timeout: 1_000 });
    await expect
      .poll(
        () =>
          editor.evaluate((element) => (element as HTMLElement).innerText.replace(/\n{2,}/g, "\n")),
        { timeout: 1_000 },
      )
      .toBe(text);
  }).toPass({ timeout: 30_000, intervals: [250, 500, 1_000] });
  await expect(dialog.getByTestId("submit-message-button")).toBeEnabled({ timeout: 15000 });
  await dialog.getByTestId("submit-message-button").click();
  await expect(editor).toHaveText("", { timeout: 15_000 });
}

export async function expandBulkTurn(dialog: Locator, mobile: boolean) {
  const row = dialog
    .locator("[data-completed-turn-row]")
    .filter({ hasText: "Bulk message 20 of 20" });
  await revealTurnRow(dialog, row, mobile);
}

export async function readQuickChatViewportLayout(dialog: Locator) {
  return dialog.evaluate(async (element) => {
    const animations = element.getAnimations({ subtree: true }).filter((animation) => {
      const iterations = animation.effect?.getComputedTiming().iterations;
      return typeof iterations === "number" && Number.isFinite(iterations);
    });
    await Promise.all(animations.map((animation) => animation.finished.catch(() => undefined)));

    const content = element.querySelector<HTMLElement>('[data-testid="quick-chat-content"]');
    const messages = element.querySelector<HTMLElement>('[data-testid="quick-chat-messages"]');
    const composer = element.querySelector<HTMLElement>('[data-testid="chat-input-area"]');
    const messageScroller = messages?.querySelector<HTMLElement>(
      ".session-panel-content-wrapper > div",
    );
    if (!content || !composer || !messageScroller) {
      throw new Error("Quick Chat viewport layout elements are unavailable");
    }

    const dialogBounds = element.getBoundingClientRect();
    const contentBounds = content.getBoundingClientRect();
    const composerBounds = composer.getBoundingClientRect();
    return {
      dialogTop: dialogBounds.top,
      dialogBottom: dialogBounds.bottom,
      dialogClientHeight: element.clientHeight,
      dialogScrollHeight: element.scrollHeight,
      contentTop: contentBounds.top,
      contentBottom: contentBounds.bottom,
      composerTop: composerBounds.top,
      composerBottom: composerBounds.bottom,
      messageScrollerClientHeight: messageScroller.clientHeight,
      messageScrollerScrollHeight: messageScroller.scrollHeight,
    };
  });
}
