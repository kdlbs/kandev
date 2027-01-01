import type { Route } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import {
  holdConfigurationCompletions,
  seedAndOpenChat,
} from "./session-configuration-feedback-helpers";

test.describe("Picker feedback on phone", () => {
  test.describe.configure({ retries: 1, timeout: 90_000 });

  test("keeps standalone mode in More once the phone session is ready", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const ws = watchWs(testPage);
    const task = await apiClient.seedTask(seedData.workspaceId, "Phone composer startup", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      state: "IN_PROGRESS",
    });
    const metadata = {
      acp_model_state: { settings_policy: "provider_restored", current_mode_id: "full-access" },
    };
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.task_id, {
      state: "STARTING",
      metadata,
    });

    await testPage.goto(`/t/${task.task_id}`);
    const toolbar = testPage.getByTestId("mobile-chat-input-toolbar");
    const rowMode = toolbar.getByTestId("session-mode-selector");
    const more = toolbar.getByTestId("phone-composer-more");
    const sheet = testPage.getByRole("dialog", { name: "More actions" });
    const mode = sheet.getByTestId("session-mode-selector");
    const preparing = testPage.getByText("Preparing environment...", { exact: true });
    await expect(preparing).toBeVisible();
    await expect(toolbar.getByTestId("chat-attachments-button")).toBeVisible();
    await expect(rowMode).toHaveCount(0);
    await more.tap();
    await expect(sheet).toBeVisible();
    await expect(mode).toHaveCount(0);

    const ready = ws.waitForEvent("session.state_changed", {
      where: (payload) =>
        payload.session_id === sessionId && payload.new_state === "WAITING_FOR_INPUT",
    });
    await apiClient.seedTaskSession(task.task_id, {
      sessionId,
      state: "WAITING_FOR_INPUT",
      metadata,
    });
    await ready;
    await expect(preparing).toHaveCount(0);
    await expect(rowMode).toHaveCount(0);
    await expect(mode).toBeVisible();
  });

  test("hides mode in the open phone model settings sheet during startup", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const ws = watchWs(testPage);
    const { taskId, sessionId } = await seedAndOpenChat(
      testPage,
      apiClient,
      seedData,
      "Phone model settings during startup",
    );

    const setSessionState = async (state: "STARTING" | "WAITING_FOR_INPUT") => {
      const changed = ws.waitForEvent("session.state_changed", {
        where: (payload) => payload.session_id === sessionId && payload.new_state === state,
      });
      await apiClient.seedTaskSession(taskId, { sessionId, state });
      await changed;
    };

    await testPage
      .getByTestId("mobile-chat-input-toolbar")
      .getByTestId("model-config-trigger")
      .tap();
    const sheet = testPage.getByTestId("model-config-sheet-scroll");
    const mode = sheet.getByTestId("session-mode-selector");
    await expect(mode).toBeVisible();

    await setSessionState("STARTING");
    await expect(mode).toHaveCount(0);
    await expect(sheet).toBeVisible();

    await setSessionState("WAITING_FOR_INPUT");
    await expect(mode).toBeVisible();
    await testPage.getByTestId("model-config-sheet-close").tap();
    await expect(sheet).toHaveCount(0);
    const toolbar = testPage.getByTestId("mobile-chat-input-toolbar");
    await expect(toolbar.getByTestId("session-mode-selector")).toHaveCount(0);
    await toolbar.getByTestId("phone-composer-more").tap();
    const more = testPage.getByRole("dialog", { name: "More actions" });
    await expect(more).toBeVisible();
    await expect(more.getByTestId("session-mode-selector")).toHaveCount(0);
  });

  test("keeps draft and reading position, and provides a touch-sized dismiss action", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { session, taskId } = await seedAndOpenChat(
      testPage,
      apiClient,
      seedData,
      "Phone Picker Configuration Feedback",
    );
    await session.sendMessageViaButton("/e2e:bulk:20");
    await expect(session.chat.getByText(/Done\. Emitted 20 messages/)).toBeVisible({
      timeout: 30_000,
    });
    await session.waitForChatIdle();
    const trigger = testPage
      .getByTestId("mobile-chat-toolbar-left-actions")
      .getByTestId("model-config-trigger");
    const transcript = session.activeChat().locator(".chat-message-list");
    const composer = await session.fillMessage("keep this phone draft");
    expect((await trigger.boundingBox())?.height).toBeGreaterThanOrEqual(44);

    // The shorter viewport represents the phone keyboard. Focusing the composer
    // can scroll the transcript to keep it visible, so capture the baseline
    // after that viewport change and before opening the picker.
    await testPage.setViewportSize({ width: 390, height: 420 });
    await composer.focus();
    await expect(composer).toBeFocused();
    await expect
      .poll(() => transcript.evaluate((element) => element.scrollHeight > element.clientHeight))
      .toBe(true);
    const transcriptBounds = await transcript.boundingBox();
    expect(transcriptBounds).not.toBeNull();
    await testPage.mouse.move(
      transcriptBounds!.x + transcriptBounds!.width / 2,
      transcriptBounds!.y + transcriptBounds!.height / 2,
    );
    const beforeReadingScroll = await transcript.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, -160);
    await expect
      .poll(() => transcript.evaluate((element) => element.scrollTop))
      .toBeLessThan(beforeReadingScroll);
    const keyboardScrollTop = await transcript.evaluate((element) => element.scrollTop);

    await trigger.tap();
    await testPage.getByTestId("session-mode-selector").tap();
    const modeResponse = waitForHttp(testPage, "POST", /\/set-mode$/);
    await testPage.getByTestId("session-mode-option-plan-mock").tap();
    await modeResponse;
    const feedback = transcript.getByTestId("session-configuration-feedback");
    await expect(feedback).toContainText("Plan Mock");

    await trigger.tap();
    const applied = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/task-sessions\/[^/]+\/set-(?:config-option|model|mode)$/,
    );
    await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
    await applied;
    await expect(feedback).toHaveCount(1);
    await expect(feedback).toHaveClass(/text-muted-foreground/);
    await expect(feedback).toHaveText("Changed mode Plan Mock, model Mock Smart.");
    await expect(feedback.locator("code")).toHaveText(["Plan Mock", "Mock Smart"]);

    await testPage.route("**/set-config-option", (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({
          error: "Agent reply timed out. " + "Provider detail remains available. ".repeat(30),
          configuration_result: {
            status: "unconfirmed",
            config_id: "model",
            requested: "mock-fast",
            confirmed: false,
          },
        }),
      }),
    );
    const unconfirmedResponse = waitForHttp(testPage, "POST", /\/set-config-option$/, {
      predicate: (response) => response.status() === 500,
    });
    await testPage.getByRole("option", { name: /Mock Fast/ }).tap();
    await unconfirmedResponse;
    await expect(feedback).toHaveCount(1);
    await expect(feedback).toContainText("Changed mode Plan Mock.");
    await expect(feedback).not.toHaveClass(/text-destructive/);
    await expect(feedback.locator(".text-destructive")).toContainText(
      "Could not confirm model Mock Fast. Agent reply timed out.",
    );
    await expect(feedback.locator("code")).toHaveText(["Plan Mock", "Mock Fast"]);
    await testPage.getByTestId("model-config-sheet-close").tap();
    await expect(testPage.getByTestId("model-config-sheet-close")).toHaveCount(0);

    await expect(composer).toContainText("keep this phone draft");
    expect(await transcript.evaluate((element) => element.scrollTop)).toBe(keyboardScrollTop);

    const hasHorizontalOverflow = await feedback.evaluate(
      (element) => element.scrollWidth > element.clientWidth,
    );
    expect(hasHorizontalOverflow).toBe(false);
    const dismiss = transcript.getByTestId("session-configuration-feedback-dismiss");
    await dismiss.scrollIntoViewIfNeeded();
    const bounds = await dismiss.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.y).toBeGreaterThanOrEqual(0);
    expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(420);
    expect(bounds?.width).toBeGreaterThanOrEqual(44);
    expect(bounds?.height).toBeGreaterThanOrEqual(44);
    await dismiss.tap();
    await expect(feedback).toBeHidden();
    await expect(testPage.getByTestId("toast-message")).toHaveCount(0);

    await testPage.unroute("**/set-config-option");
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(taskId);
        const metadata = sessions[0]?.metadata;
        return (metadata?.runtime_config as { model?: string } | undefined)?.model;
      })
      .toBe("mock-smart");
    await testPage.reload();
    await session.waitForLoad();
    await expect(trigger).toContainText("Mock Smart");
  });

  test("shows silent command feedback without replacing the draft or reading position", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const ws = watchWs(testPage);
    const completionHold = await holdConfigurationCompletions(testPage);
    let sessionSubscriptionsReady: Promise<unknown[]> | undefined;
    const { session, sessionId } = await seedAndOpenChat(
      testPage,
      apiClient,
      seedData,
      "Phone Picker Command Feedback",
      (nextSessionId) => {
        sessionSubscriptionsReady = Promise.all([
          ws.waitForResponse("session.subscribe", {
            requestWhere: (payload) => payload.session_id === nextSessionId,
          }),
          ws.waitForResponse("session.conversation.subscribe", {
            requestWhere: (payload) => payload.session_id === nextSessionId,
          }),
        ]);
      },
    );
    if (!sessionSubscriptionsReady) throw new Error("Session subscription waits were not armed");
    await sessionSubscriptionsReady;
    await session.sendMessageViaButton("/e2e:bulk:20");
    await expect(session.chat.getByText(/Done\. Emitted 20 messages/)).toBeVisible({
      timeout: 30_000,
    });
    await session.waitForChatIdle();
    await testPage.setViewportSize({ width: 390, height: 420 });

    const transcript = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(() => transcript.evaluate((element) => element.scrollHeight > element.clientHeight))
      .toBe(true);
    const composer = await session.composerReady();
    await testPage.clock.install();
    completionHold.arm(sessionId);
    const completion = ws.waitForEvent("session.turn.completed", {
      where: (payload) => payload.session_id === sessionId,
    });
    await session.sendMessageViaButton("/model mock-smart");
    const command = session.chat.getByText("/model mock-smart", { exact: true });
    await expect(command).toBeVisible();
    await composer.fill("keep this phone draft");
    const autoScroll = session.chat.getByTestId("auto-scroll-toggle-button");
    await expect(async () => {
      if ((await autoScroll.getAttribute("aria-pressed")) === "true") {
        await autoScroll.tap({ timeout: 2_000 });
      }
      expect(await autoScroll.getAttribute("aria-pressed")).toBe("false");
    }).toPass({ timeout: 5_000 });
    const transcriptBounds = await transcript.boundingBox();
    expect(transcriptBounds).not.toBeNull();
    await testPage.mouse.move(
      transcriptBounds!.x + transcriptBounds!.width / 2,
      transcriptBounds!.y + transcriptBounds!.height / 2,
    );
    const beforeReadingScroll = await transcript.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, -160);
    await expect
      .poll(() => transcript.evaluate((element) => element.scrollTop))
      .toBeLessThan(beforeReadingScroll);
    await composer.fill("keep this phone draft");
    const scrollTopBeforeReceipt = await transcript.evaluate((element) => element.scrollTop);
    expect(scrollTopBeforeReceipt).toBeGreaterThan(0);
    await expect.poll(() => completionHold.pendingCount()).toBeGreaterThan(0);
    completionHold.release();
    const completedTurn = await completion;
    expect(completedTurn.payload.had_output).toBe(false);
    expect(completedTurn.payload.configuration_result).toMatchObject({
      status: "applied",
      requested: "Mock Smart",
      effective: "Mock Smart",
      confirmed: true,
    });
    await expect(command).toBeVisible();

    const receipt = session.chat
      .getByRole("status")
      .filter({ hasText: "The agent applied Mock Smart." });
    await expect(receipt).toHaveCount(1);
    await expect(receipt).toHaveClass(/text-muted-foreground/);
    await expect(receipt).toContainText("The agent applied Mock Smart.");
    const unexpectedNotice =
      /finished without a reply|content filter blocked the response|without the leading slash/i;
    await expect(session.chat).not.toContainText(unexpectedNotice);
    const followsCommand = await receipt.evaluate((status, commandText) => {
      const commandMessage = Array.from(
        document.querySelectorAll('[data-testid="user-message-bubble"]'),
      ).find((message) => message.textContent?.trim() === commandText);
      return (
        commandMessage !== undefined &&
        Boolean(commandMessage.compareDocumentPosition(status) & Node.DOCUMENT_POSITION_FOLLOWING)
      );
    }, "/model mock-smart");
    expect(followsCommand).toBe(true);
    await expect(composer).toBeFocused();
    await expect(composer).toContainText("keep this phone draft");
    expect(await transcript.evaluate((element) => element.scrollTop)).toBe(scrollTopBeforeReceipt);
    await testPage.clock.runFor(5_000);
    await expect(receipt).toHaveCount(0);
    await expect(session.chat).not.toContainText(unexpectedNotice);
  });
});

test("reopening the model sheet keeps the newest mode feedback after a late failure", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await seedAndOpenChat(testPage, apiClient, seedData, "Phone mode request order");
  const toolbar = testPage.getByTestId("mobile-chat-input-toolbar");
  const trigger = toolbar.getByTestId("model-config-trigger");
  const sheet = testPage.getByTestId("model-config-sheet-scroll");
  const choosePlan = async () => {
    await expect(toolbar.getByTestId("session-mode-selector")).toHaveCount(0);
    await trigger.tap();
    await sheet.getByTestId("session-mode-selector").tap();
    await sheet.getByTestId("session-mode-option-plan-mock").tap();
    await expect(sheet).toHaveCount(0);
  };
  const first = Promise.withResolvers<Route>();
  await testPage.route("**/set-mode", (route) => first.resolve(route), { times: 1 });
  await choosePlan();
  const held = await first.promise;
  const applied = waitForHttp(testPage, "POST", /\/set-mode$/);
  await choosePlan();
  await applied;
  const feedback = testPage.getByTestId("session-configuration-feedback");
  await expect(feedback).toHaveText("Changed mode Plan Mock.");
  const rejected = testPage.waitForResponse((response) => response.request() === held.request());
  await held.fulfill({ status: 500, json: { error: "Earlier request timed out." } });
  await (await rejected).finished();
  await trigger.tap();
  await expect(sheet.getByTestId("session-mode-selector")).toBeVisible();
  await expect(feedback).toHaveText("Changed mode Plan Mock.");
});
