/**
 * Pixel 5 coverage for `PluginComposerCapability`
 * (docs/specs/plugins/requirements/voice-extraction-host.md, "Mobile Design Contract").
 *
 * Capability parity, not layout parity: the same action, the same insertion
 * and the same native submit have to work by touch, from the shipped mobile
 * More actions sheet and the full-height dialogs.
 *
 * Filename matches /mobile-.*\.spec\.ts/ so the `mobile-chrome` project picks
 * it up.
 */
import { expect, test } from "../../fixtures/test-base";
import { installFixturePlugin, PLUGIN_ID } from "../../helpers/plugin-fixture";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";
import type { ApiClient } from "../../helpers/api-client";
import type { Locator, Page } from "@playwright/test";
import { selectAgentIfNeeded } from "../chat/quick-chat-helpers";

const DICTATED = "DICTATED";

async function uninstallViaApi(apiClient: ApiClient): Promise<void> {
  await apiClient.rawRequest("DELETE", `/api/plugins/${PLUGIN_ID}`).catch(() => undefined);
}

function action(scope: Page | Locator): Locator {
  return scope.getByTestId("e2e-composer-action").first();
}

/**
 * What the host owes a plugin action on a phone: a place in the shipped
 * composer toolbar whose hit box is fully on screen and not covered by a
 * native control. The button's own size is the plugin's business — the Voice
 * plugin, for instance, grows its control to 40px on a coarse pointer — and
 * this fixture keeps its buttons deliberately tiny so five of them fit where
 * a real plugin puts one.
 */
async function expectTouchReachable(page: Page, button: Locator): Promise<void> {
  await expect(button).toBeVisible();
  const box = await button.boundingBox();
  expect(box, "the action must have a hit box").not.toBeNull();
  expect(box!.width).toBeGreaterThan(0);
  expect(box!.height).toBeGreaterThan(0);

  const viewport = page.viewportSize();
  expect(viewport).not.toBeNull();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width);

  // Nothing native may sit on top of it: a tap has to land on the action.
  const hit = await page.evaluate(
    ({ x, y }) => {
      const el = document.elementFromPoint(x, y);
      return el?.closest("[data-testid='e2e-composer-action']") !== null;
    },
    { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 },
  );
  expect(hit, "a native control is intercepting taps on the plugin action").toBe(true);
}

/**
 * Walks left from the end rather than using Control+Home, which is a no-op
 * under Android emulation and silently leaves the caret at the end. The
 * insertion then appends and the selection-honouring assertion passes for the
 * wrong reason.
 */
async function caretBackFromEnd(target: Locator, steps: number): Promise<void> {
  await target.click();
  for (let i = 0; i < steps; i++) await target.press("ArrowLeft");
}

async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await page.evaluate(() => document.documentElement.clientWidth),
  );
}

test.describe("Mobile plugin composer actions", () => {
  test.describe.configure({ retries: 1, timeout: 120_000 });

  test.afterEach(async ({ apiClient }) => {
    await uninstallViaApi(apiClient);
  });

  async function checkContextFocus(page: Page, tools: Locator, editor: Locator) {
    const more = page.getByTestId("phone-composer-more");
    const focus = await tools.getByTestId("e2e-composer-focus").elementHandle();
    await tools.getByTestId("chat-context-button").tap();
    const context = page.getByRole("dialog", { name: "Session context" });
    await expect(context).toBeVisible();
    // A live plugin can finish its work while its controls are detached.
    await focus.evaluate((button) => (button as HTMLButtonElement).click());
    await expect(context).toBeVisible();
    await expect(editor).not.toBeFocused();
    await context.getByRole("button", { name: "Close", exact: true }).tap();
    await expect(more).toBeFocused();
    await more.tap();
    await expect(action(tools)).toHaveAttribute("data-status", "unavailable");
  }

  test("task chat: the action is touch-reachable and native submit sends the dictated draft", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await installFixturePlugin(testPage);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile composer capability",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const editor = await session.composerReady();

    await editor.fill("head tail");
    await caretBackFromEnd(editor, " tail".length);
    await session.activeChat().getByTestId("phone-composer-more").tap();
    const tools = testPage.getByRole("dialog", { name: "More actions" });
    const composerAction = action(tools);
    await expect(composerAction).toHaveAttribute("data-surface", "task-chat");
    await expect(composerAction).toHaveAttribute("data-presentation", "mobile");
    await expectTouchReachable(testPage, composerAction.getByTestId("e2e-composer-insert"));

    await composerAction.getByTestId("e2e-composer-insert").tap();
    await expect(editor).toHaveText(`head ${DICTATED} tail`);

    await checkContextFocus(testPage, tools, editor);
    await composerAction.getByTestId("e2e-composer-focus").tap();
    await expect(tools).toBeHidden();
    await expect(editor).toBeFocused();
    await session.activeChat().getByTestId("phone-composer-more").tap();
    await composerAction.getByTestId("e2e-composer-submit").tap();
    await expect(composerAction).toHaveAttribute("data-status", "submitted");
    await tools.getByRole("button", { name: "Close", exact: true }).tap();
    await session.expectChatResponseVisible(`head ${DICTATED} tail`);
    await prCapture.screenshot("transcript");

    await expectNoHorizontalOverflow(testPage);
  });

  test("task creation: the action rides the prompt toolbar in the responsive dialog", async ({
    testPage,
  }) => {
    await installFixturePlugin(testPage);

    // The shipped mobile entry point: the global rail is hidden on a phone,
    // so task creation starts from the board's floating action button.
    const kanban = new MobileKanbanPage(testPage);
    await kanban.goto();
    await kanban.mobileFab.tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();

    const description = dialog.getByTestId("task-description-input");
    await expect(description).toBeVisible();

    const composerAction = action(dialog);
    await expect(composerAction).toHaveAttribute("data-surface", "task-create");
    await expect(composerAction).toHaveAttribute("data-presentation", "mobile");
    await expectTouchReachable(testPage, composerAction.getByTestId("e2e-composer-insert"));

    await description.fill("head tail");
    await caretBackFromEnd(description, " tail".length);

    await composerAction.getByTestId("e2e-composer-insert").tap();
    await expectTaskDescription(description, `head ${DICTATED} tail`);

    // The dialog still owns its own scrolling and the page does not pan.
    await expectNoHorizontalOverflow(testPage);
  });

  test.describe("new-session native launch", () => {
    test.describe.configure({ retries: 0 });

    test("new session: the action is reachable inside the full-height dialog and launches a session", async ({
      testPage,
      apiClient,
      seedData,
      prCapture,
    }) => {
      const ws = watchWs(testPage);
      await installFixturePlugin(testPage);

      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Mobile new session composer",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();

      const before = (await apiClient.listTaskSessions(task.id)).sessions;

      await session.activeChat().getByTestId("phone-composer-more").tap();
      const originalTools = testPage.getByRole("dialog", { name: "More actions" });
      await originalTools.getByTestId("e2e-standard-composer-action").tap();
      await originalTools.getByRole("button", { name: "Close", exact: true }).tap();
      await session.openMobileNewSessionDialog();
      const dialog = session.newSessionDialog();
      await expect(dialog).toBeVisible();

      const description = dialog.getByTestId("task-description-input");
      await expect(description).toBeVisible();

      const composerAction = action(dialog);
      await expect(composerAction).toHaveAttribute("data-surface", "new-session");
      await expect(composerAction).toHaveAttribute("data-presentation", "mobile");
      await expectTouchReachable(testPage, composerAction.getByTestId("e2e-composer-insert"));

      await description.fill("head tail");
      await caretBackFromEnd(description, " tail".length);

      await composerAction.getByTestId("e2e-composer-insert").tap();
      await expectTaskDescription(description, `head ${DICTATED} tail`);

      const launched = ws.waitForResponse("session.launch");
      await composerAction.getByTestId("e2e-composer-submit").tap();
      const response = await launched;
      expect(response.payload).toMatchObject({
        success: true,
        task_id: task.id,
        session_id: expect.any(String),
      });
      const sessionId = String(response.payload.session_id);
      expect(before.some((existing) => existing.id === sessionId)).toBe(false);
      await expect(dialog).not.toBeVisible();

      await expect
        .poll(
          async () => {
            const [{ sessions }, { messages }] = await Promise.all([
              apiClient.listTaskSessions(task.id),
              apiClient.listSessionMessages(sessionId),
            ]);
            return {
              sessions: sessions.filter(
                (candidate) => !before.some((prior) => prior.id === candidate.id),
              ),
              promptCount: messages.filter(
                (message) =>
                  message.author_type === "user" && message.content === `head ${DICTATED} tail`,
              ).length,
            };
          },
          { timeout: 60_000 },
        )
        .toEqual({
          sessions: [expect.objectContaining({ id: sessionId, task_id: task.id })],
          promptCount: 1,
        });
      await testPage.getByTestId(`mobile-session-row-${sessionId}`).tap();
      await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
      await session.activeChat().getByTestId("phone-composer-more").tap();
      const tools = testPage.getByRole("dialog", { name: "More actions" });
      await expect(tools.getByTestId("e2e-standard-composer-action")).toHaveAttribute(
        "aria-pressed",
        "false",
      );
      await prCapture.screenshot("session-switch");
      await expectNoHorizontalOverflow(testPage);
    });
  });

  test("Quick Chat: touch action inserts and sends the opening prompt", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await installFixturePlugin(testPage);
    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-quick-chat-button").tap();

    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible();
    await selectAgentIfNeeded(dialog, testPage);
    const editor = dialog.getByTestId("task-description-input");
    const composerAction = action(dialog);
    await expect(composerAction).toHaveAttribute("data-surface", "quick-chat");
    await expect(composerAction).toHaveAttribute("data-presentation", "mobile");
    await expectTouchReachable(testPage, composerAction.getByTestId("e2e-composer-insert"));

    await editor.fill("head tail");
    await caretBackFromEnd(editor, " tail".length);
    await composerAction.getByTestId("e2e-composer-insert").tap();
    await expect(editor).toHaveText(`head ${DICTATED} tail`);

    const startResponse = testPage.waitForResponse(
      (response) =>
        response.url().includes("/quick-chat") &&
        response.request().method() === "POST" &&
        response.ok(),
    );
    await composerAction.getByTestId("e2e-composer-submit").tap();
    const started = (await (await startResponse).json()) as { session_id: string };
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(started.session_id);
        return messages.filter(
          (message) =>
            message.author_type === "user" && message.content === `head ${DICTATED} tail`,
        ).length;
      })
      .toBe(1);
    await dialog.getByTestId("phone-composer-more").tap();
    const tools = testPage.getByRole("dialog", { name: "More actions" });
    await expect(action(tools)).toHaveAttribute("data-session-id", started.session_id);
    await prCapture.screenshot("quick-chat");
    await expectNoHorizontalOverflow(testPage);
  });
});
