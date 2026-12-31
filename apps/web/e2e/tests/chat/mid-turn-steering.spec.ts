import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import { registerSeparateQueueRows } from "../../helpers/message-queue-settings";
import {
  seedRunningGeneratingSession,
  type SeedRunningGeneratingSessionOptions,
} from "../../helpers/generating-session";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

registerSeparateQueueRows(test);

let sessionToStopAfterTest: { taskId: string; sessionId: string } | undefined;

async function seedSteeringSession(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  options: SeedRunningGeneratingSessionOptions = {},
) {
  return seedRunningGeneratingSession(testPage, apiClient, seedData, title, {
    ...options,
    onSessionCreated: (identity) => {
      sessionToStopAfterTest = identity;
    },
  });
}

test.afterEach(async ({ apiClient }) => {
  const identity = sessionToStopAfterTest;
  sessionToStopAfterTest = undefined;
  if (!identity) return;

  const readState = async () => {
    const { sessions } = await apiClient.listTaskSessions(identity.taskId);
    return sessions.find((session) => session.id === identity.sessionId)?.state ?? "MISSING";
  };
  const terminalStates = /^(CANCELLED|COMPLETED|FAILED|WAITING_FOR_INPUT|MISSING)$/;
  if (terminalStates.test(await readState())) return;

  await apiClient
    .stopSession({
      session_id: identity.sessionId,
      reason: "mid-turn-steering e2e cleanup",
      force: true,
    })
    .catch(() => undefined);
  await expect
    .poll(readState, {
      timeout: 20_000,
      message: "The mid-turn steering session should stop before the next test",
    })
    .toMatch(terminalStates);
});

// End-to-end coverage for the mid-turn steering composer contract
// (docs/specs/platform/requirements/mid-turn-steering.md). CONTRIBUTING.md requires Playwright
// coverage for UI changes; this exercises the flag-gated decision and the real
// steer dispatch path through the mock agent, which advertises promptQueueing.
//
// The observable contract is delivered-vs-queued, not the placeholder text: the
// tiptap placeholder is a cursor-anchored decoration and only renders under
// focus, so asserting message delivery is the robust signal.

test.describe.serial("Claude mid-turn steering experiment", () => {
  test.describe.configure({ retries: 0 });

  test.describe("enabled", () => {
    test.beforeAll(async ({ backend }) => {
      await backend.restart({ KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING: "true" });
      const response = await fetch(`${backend.baseUrl}/api/v1/features`);
      expect(response.ok).toBeTruthy();
      expect(await response.json()).toMatchObject({ claudeMidTurnSteering: true });
    });

    test.afterAll(async ({ backend }) => {
      await backend.restart();
    });

    test("delivers a message into a generating turn instead of queuing it", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering enabled",
      );

      // The session reports steer capability: the composer will deliver rather
      // than queue.
      await waitForActiveSessionSupportsSteering(testPage, true);

      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "steer: change course now");
      await testPage.getByTestId("submit-message-button").click();

      // A steered send is delivered, not queued: it appears as a user message
      // and must NOT produce a client-side queue chip.
      //
      // Scoped to the user bubble rather than a bare getByText: the steered text
      // also reaches the agent, so a plain text match resolves to two elements
      // (the user message and the mock's echo of the prompt) and trips strict
      // mode. Which one renders first is a race, so the bare match failed only
      // sometimes — it must assert the *user message* specifically anyway, since
      // that is what distinguishes delivery from queuing.
      await expect(
        session
          .activeChat()
          .getByTestId("user-message-bubble")
          .filter({ hasText: "steer: change course now" }),
      ).toBeVisible({ timeout: 15_000 });
      await expect(testPage.getByText("steer: change course now", { exact: false })).toHaveCount(
        2,
        { timeout: 15_000 },
      );
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible();
    });

    // @covers AC-UI-COMPOSER-SEND-NOW-001.7
    test("offers the running turn next to Send now, which replaces it", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering Send now",
      );
      await waitForActiveSessionSupportsSteering(testPage, true);
      const chat = session.activeChat();
      await typeWhileBusy(
        testPage,
        chat.locator(".tiptap.ProseMirror:visible"),
        "stop and start again",
      );

      await chat.getByTestId("submit-message-button").hover();
      const menu = testPage.getByTestId("send-options-menu");
      await expect(menu).toContainText("Add to running turn");
      await expect(menu).not.toContainText("Add to queue");
      await testPage.getByTestId("send-option-now").click();

      await expect(
        chat.getByTestId("user-message-bubble").filter({ hasText: "stop and start again" }),
      ).toBeVisible({ timeout: 30_000 });
      await session.waitForChatIdle({ timeout: 30_000 });
    });

    test("keeps a steer behind a message that was already queued", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session, taskId, sessionId } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering queue order",
        { sleepSeconds: 60 },
      );

      await waitForActiveSessionSupportsSteering(testPage, true);
      const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
      await apiClient.queueMessage(queueIdentity, "already queued");

      const chat = session.activeChat();
      await expect(chat.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });

      const editor = chat.locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "steer after queued");
      await testPage.getByTestId("submit-message-button").click();

      await expect(chat.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
      await chat.getByTestId("queue-chip").click();
      const entries = chat.getByTestId("queued-ghost-list").getByTestId("queue-entry-text");
      await expect(entries).toHaveCount(2, { timeout: 10_000 });
      await expect(entries.nth(0)).toHaveText("already queued");
      await expect(entries.nth(1)).toHaveText("steer after queued");
    });

    // The two outcomes below replay the mid-turn steering spec's "folded" vs
    // "deferred" outcome taxonomy (docs/specs/platform/requirements/mid-turn-steering.md)
    // via the dedicated mock-agent setup scenarios: steer-fold-setup never
    // answers on its own (task 08's mock-replay acceptance for "folded" —
    // pinned deterministically at the mock level by
    // TestSteerFoldSetupEmitsNoAnswerUntilCancelled), steer-defer-setup
    // answers immediately and then holds (mock-replay acceptance for
    // "deferred", pinned by TestSteerDeferSetupAnswersBeforeHolding). Both
    // outcomes are success, per spec — these E2E cases prove the full stack
    // (not just the mock) delivers a steer against each predecessor shape
    // without error. The steer's own reply text is intentionally free-form
    // (routed through the mock's default responder, which mixes in random
    // tool calls before its guaranteed final echo line) so message-count
    // assertions here would be flaky by construction — only the delivered
    // marker text is asserted, matching the "enabled" describe block's
    // existing pattern above.
    test("delivers a folded steer with no separate predecessor answer", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering folded",
        { predecessorPrompt: "/e2e:steer-fold-setup" },
      );

      await waitForActiveSessionSupportsSteering(testPage, true);
      // The predecessor is silent by construction (see the unit test above),
      // so nothing but the steer's own eventual answer should appear here.
      await expect(
        session.activeChat().getByText("Predecessor turn's own answer", { exact: false }),
      ).not.toBeVisible();

      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "steer: fold into the running turn");
      await testPage.getByTestId("submit-message-button").click();

      await expect(
        session
          .activeChat()
          .getByTestId("user-message-bubble")
          .filter({ hasText: "steer: fold into the running turn" }),
      ).toBeVisible({ timeout: 15_000 });
      await expect(
        testPage.getByText("steer: fold into the running turn", { exact: false }),
      ).toHaveCount(2, { timeout: 15_000 });
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible();
    });

    test("delivers a deferred steer whose predecessor answers first, with no error or version warning", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering deferred",
        { predecessorPrompt: "/e2e:steer-defer-setup" },
      );

      await waitForActiveSessionSupportsSteering(testPage, true);
      const predecessorAnswer = session
        .activeChat()
        .getByText("Predecessor turn's own answer, delivered before any steer arrives.");
      await expect(predecessorAnswer).toBeVisible({ timeout: 15_000 });

      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "steer: run as your own turn");
      await testPage.getByTestId("submit-message-button").click();

      await expect(
        session
          .activeChat()
          .getByTestId("user-message-bubble")
          .filter({ hasText: "steer: run as your own turn" }),
      ).toBeVisible({ timeout: 15_000 });
      await expect(testPage.getByText("steer: run as your own turn", { exact: false })).toHaveCount(
        2,
        { timeout: 15_000 },
      );
      // Deferred: the predecessor's own answer must still be there, alongside
      // the steer's own separate answer — neither turn clobbers the other.
      await expect(predecessorAnswer).toBeVisible();
      await expect(testPage.getByTestId("last-agent-error-notice")).not.toBeVisible();
      await expect(testPage.getByTestId("toast-message")).not.toBeVisible();
    });
  });

  test.describe("capability not advertised", () => {
    test.beforeAll(async ({ backend }) => {
      await backend.restart({
        KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING: "true",
        KANDEV_MOCK_AGENT_PROMPT_QUEUEING: "false",
      });
    });

    test.afterAll(async ({ backend }) => {
      await backend.restart();
    });

    test("queues input when the agent does not advertise prompt queueing", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering capability absent",
      );

      await waitForActiveSessionSupportsSteering(testPage, false);
      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "capability absent follow-up");
      await testPage.getByTestId("submit-message-button").click();
      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    });
  });

  test.describe("disabled by default", () => {
    test("queues input for a generating turn when the flag is off", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      const { session } = await seedSteeringSession(
        testPage,
        apiClient,
        seedData,
        "Mid-turn steering disabled",
      );

      // Default profile: the flag is off, so a generating session keeps today's
      // queue behavior even though the mock agent advertises prompt queueing.
      await waitForActiveSessionSupportsSteering(testPage, false);

      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "queue this follow-up");
      await testPage.getByTestId("submit-message-button").click();
      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    });
  });
});

async function waitForActiveSessionSupportsSteering(page: Page, expected: boolean): Promise<void> {
  await expect
    .poll(
      async () =>
        page.evaluate(() => {
          const store = (
            window as Window & {
              __KANDEV_E2E_STORE__?: {
                getState: () => {
                  tasks: { activeSessionId: string | null };
                  taskSessions: { items: Record<string, { supports_steering?: boolean }> };
                };
              };
            }
          ).__KANDEV_E2E_STORE__;
          // Report undefined — never false — until the session and its
          // supports_steering field actually exist. Collapsing "not loaded yet"
          // into false would let the flag-off assertion pass before the
          // capability arrives, or when a regression drops the field entirely.
          if (!store) return undefined;
          const state = store.getState();
          const sid = state.tasks.activeSessionId;
          if (!sid) return undefined;
          return state.taskSessions.items[sid]?.supports_steering;
        }),
      { timeout: 15_000 },
    )
    .toBe(expected);
}
