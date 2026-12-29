import { expectPreviewFooter } from "./workflow-move-preview-assertions";
import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { movePreviewRequestPredicate } from "./workflow-move-preview-stability-helpers";
import {
  COMPOSER_HISTORY_PROMPT,
  expectComposerActionKeyboardOrder,
  expectComposerActionLayout,
  prepareComposerCapture,
  revealTranscriptControls,
} from "./composer-action-layout-helpers";
import {
  expectMoveInstructionsDelivered,
  expectMoveSavedPromptDelivered,
  fillMoveOverrides,
  MOVE_INSTRUCTIONS,
  seedMoveOverrideFixture,
  selectMoveSavedPrompt,
  TARGET_STEP_MESSAGE,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";

type SpecApiClient = Parameters<typeof seedMoveOverrideFixture>[1];

/**
 * Verifies phone target size and mouse activation while preserving compact desktop placement.
 * @covers AC-UI-COMPOSER-ACTION-WRAP-001.1, .3, .4, .5
 */
test("keeps the workflow action right-aligned on a phone with a mouse and on desktop", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { settings } = await apiClient.getUserSettings();
  try {
    await apiClient.saveUserSettings({
      show_transcript_auto_scroll_control: true,
      show_scroll_to_start: true,
      show_scroll_to_last_prompt: true,
    });
    const fixture = await seedMoveOverrideFixture(
      testPage,
      apiClient,
      seedData,
      "Wrapped Mouse Move",
      {
        targetStepName: "Open pull request for review",
        sourcePrompt: COMPOSER_HISTORY_PROMPT,
      },
    );
    for (const { width, wrapped } of [
      { width: 360, wrapped: true },
      { width: 393, wrapped: true },
      { width: 767 },
      { width: 768 },
      { width: 1440, wrapped: false },
    ]) {
      const label = width < 767 ? "Open pull request for review" : "Open PR";
      await apiClient.updateWorkflowStep(fixture.targetStepId, { name: label });
      await testPage.setViewportSize({ width, height: 900 });
      const chat = fixture.session.activeChat();
      await expect(chat.getByTestId("proceed-next-step")).toHaveText(label);
      await revealTranscriptControls(chat);
      await expectComposerActionLayout(chat, {
        wrapped,
        touch: width < 768,
      });
      await expectComposerActionKeyboardOrder(chat);
      if (width === 360 || width === 1440) {
        if (prCapture.capturing) await prepareComposerCapture(chat);
        await prCapture.screenshot(
          width === 360 ? "workflow-action-mouse-phone" : "workflow-action-desktop",
          {
            caption:
              width === 360
                ? "Phone workflow action above utilities with a fine pointer"
                : "Desktop retains compact inline composer actions",
          },
        );
      }
    }
    await apiClient.saveUserSettings({
      show_transcript_auto_scroll_control: false,
      show_scroll_to_start: false,
      show_scroll_to_last_prompt: false,
    });
    await apiClient.updateWorkflowStep(fixture.targetStepId, { name: "Open PR" });
    await testPage.setViewportSize({ width: 393, height: 900 });
    const sparseChat = fixture.session.activeChat();
    await expect(sparseChat.getByTestId("proceed-next-step")).toHaveText("Open PR");
    await expect(sparseChat.getByTestId("auto-scroll-toggle-button")).toBeHidden();
    await expectComposerActionLayout(sparseChat, { touch: true });
    await apiClient.saveUserSettings({
      show_transcript_auto_scroll_control: true,
      show_scroll_to_start: true,
      show_scroll_to_last_prompt: true,
    });
    await apiClient.updateWorkflowStep(fixture.targetStepId, {
      name: "Open pull request for review",
    });
    await testPage.setViewportSize({ width: 360, height: 900 });
    const chat = fixture.session.activeChat();
    await expect(chat.getByTestId("proceed-next-step")).toHaveText("Open pull request for review");
    await revealTranscriptControls(chat);
    await expectComposerActionLayout(chat, { wrapped: true, touch: true });
    const request = waitForMoveRequest(testPage, fixture.taskId);
    await chat.getByTestId("proceed-next-step").click();
    expect((await request).postDataJSON().workflow_step_id).toBe(fixture.targetStepId);
    await waitForStepCommitted(apiClient, fixture.taskId, fixture.targetStepId);
  } finally {
    await apiClient.saveUserSettings({
      show_transcript_auto_scroll_control: settings.show_transcript_auto_scroll_control ?? false,
      show_scroll_to_start: settings.show_scroll_to_start === true,
      show_scroll_to_last_prompt: settings.show_scroll_to_last_prompt === true,
    });
  }
});

/**
 * Count messages the session received as input (author_type "user") whose
 * content includes the given needle. Filtering to user-authored messages counts
 * what the backend actually delivered and excludes the mock agent's reply, which
 * echoes a plain-text prompt back and would otherwise double the count.
 */
async function countSessionMessages(
  apiClient: SpecApiClient,
  sessionId: string,
  needle: string,
): Promise<number> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) => message.author_type === "user" && message.content.includes(needle),
  ).length;
}

async function sessionState(
  apiClient: SpecApiClient,
  taskId: string,
  sessionId: string,
): Promise<string> {
  const { sessions } = await apiClient.listTaskSessions(taskId);
  return sessions.find((session) => session.id === sessionId)?.state ?? "";
}

/** Poll until the task has committed to the given workflow step. */
async function waitForStepCommitted(
  apiClient: SpecApiClient,
  taskId: string,
  stepId: string,
): Promise<void> {
  await expect
    .poll(async () => (await apiClient.getTask(taskId)).workflow_step_id, {
      timeout: 20_000,
      message: `waiting for task ${taskId} to commit to step ${stepId}`,
    })
    .toBe(stepId);
}

/**
 * Open the compact anchored move-options surface from the desktop stepper.
 * Fine-pointer hover reveals it; the one-shot fields are opt-in.
 */
async function openStepperMoveOptions(testPage: Parameters<typeof waitForMoveRequest>[0]) {
  await testPage.getByTestId("workflow-step-Verify").hover();
  await expect(testPage.getByTestId("workflow-step-popover")).toBeVisible();
  await testPage.getByTestId("workflow-step-move-options-trigger").click();
  await expect(testPage.getByTestId("workflow-move-instructions")).toBeVisible();
}

test("moves with Ctrl+Enter and one-shot options from the desktop stepper", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Desktop Move Override",
  );
  const defaultsBefore = (await apiClient.listWorkflowSteps(fixture.workflowId)).steps.find(
    (step) => step.id === fixture.targetStepId,
  );
  expect(defaultsBefore).toBeDefined();

  await openStepperMoveOptions(testPage);
  await fillMoveOverrides(testPage);
  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-instructions").press("Control+Enter");

  expect((await moveRequest).postDataJSON()).toEqual({
    workflow_id: expect.any(String),
    workflow_step_id: fixture.targetStepId,
    position: 0,
    entry_options: {
      reset_context: true,
      instructions: MOVE_INSTRUCTIONS,
    },
  });
  await expect(fixture.session.stepperStep("Verify")).toHaveAttribute("aria-current", "step", {
    timeout: 15_000,
  });
  await expectMoveInstructionsDelivered(fixture.session);

  // The move applies in place: the task keeps its single primary session.
  expect((await apiClient.getTask(fixture.taskId)).primary_session_id).toBe(
    fixture.primarySessionId,
  );
  await expect
    .poll(() => countSessionMessages(apiClient, fixture.primarySessionId, MOVE_INSTRUCTIONS), {
      timeout: 30_000,
      message: "instructions were not delivered exactly once to the primary session",
    })
    .toBe(1);

  // The overlay is one-shot: the target step's durable configuration is untouched.
  const defaultsAfter = (await apiClient.listWorkflowSteps(fixture.workflowId)).steps.find(
    (step) => step.id === fixture.targetStepId,
  );
  expect(defaultsAfter).toEqual(defaultsBefore);
});

test("uses the desktop next-step anchored form for the same one-shot move contract", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Desktop Sidecar Move Override",
  );
  const nextStepButton = testPage.getByTestId("proceed-next-step");
  await expect(nextStepButton).toBeVisible();
  await nextStepButton.hover();
  const options = testPage.getByTestId("proceed-next-step-options");
  await expect(options).toBeVisible();
  const isMovePreview = movePreviewRequestPredicate(fixture.taskId, fixture.targetStepId);
  // The first non-empty instructions refresh the preview and change the form height.
  await Promise.all([
    testPage.waitForEvent("requestfinished", {
      predicate: async (request) =>
        isMovePreview(request) &&
        request.postDataJSON()?.entry_options?.instructions === MOVE_INSTRUCTIONS &&
        (await request.response())?.ok() === true,
    }),
    fillMoveOverrides(testPage),
  ]);
  await expectPreviewFooter(options, "workflow-move-submit");
  const savedPrompt = await selectMoveSavedPrompt(testPage, apiClient, "keyboard");
  try {
    const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
    await testPage.getByTestId("workflow-move-submit").click();

    expect((await moveRequest).postDataJSON()).toMatchObject({
      workflow_step_id: fixture.targetStepId,
      entry_options: {
        reset_context: true,
        instructions: savedPrompt.instructions,
      },
    });
    await expect(fixture.session.stepperStep("Verify")).toHaveAttribute("aria-current", "step", {
      timeout: 15_000,
    });
    expect((await apiClient.getTask(fixture.taskId)).primary_session_id).toBe(
      fixture.primarySessionId,
    );
    await expect
      .poll(() => countSessionMessages(apiClient, fixture.primarySessionId, MOVE_INSTRUCTIONS), {
        timeout: 30_000,
        message: "instructions were not delivered exactly once to the primary session",
      })
      .toBe(1);
    await expectMoveSavedPromptDelivered(apiClient, fixture.primarySessionId);
  } finally {
    await apiClient.deletePrompt(savedPrompt.id);
  }
});

// @covers AC-TASKS-SAVED-PROMPT-DELIVERY-001.15, AC-TASKS-SAVED-PROMPT-DELIVERY-001.16
test("selects a saved prompt from the sidebar task Move menu", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const name = "Context Menu Saved Prompt";
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, name);
  await fixture.session.openSidebarTaskContextMenu(`${name} Task`);
  await testPage.getByTestId("task-context-move-to").hover();
  await testPage.getByTestId("task-context-move-step").hover();
  await testPage.getByTestId(`task-context-step-${fixture.targetStepId}`).hover();

  const savedPrompt = await selectMoveSavedPrompt(testPage, apiClient, "mouse");
  try {
    const move = waitForMoveRequest(testPage, fixture.taskId);
    await testPage.getByTestId("workflow-move-submit").click();
    expect((await move).postDataJSON()).toMatchObject({
      workflow_step_id: fixture.targetStepId,
      entry_options: { instructions: savedPrompt.instructions },
    });
    await expectMoveSavedPromptDelivered(apiClient, fixture.primarySessionId);
  } finally {
    await apiClient.deletePrompt(savedPrompt.id);
  }
});

test("keeps the desktop next-step form open when clicking a checkbox label", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await seedMoveOverrideFixture(testPage, apiClient, seedData, "Desktop Label Focus");

  const nextStepButton = testPage.getByTestId("proceed-next-step");
  await nextStepButton.hover();
  const form = testPage.getByTestId("proceed-next-step-options");
  await expect(form).toBeVisible();

  await form.hover();
  await form.getByTestId("workflow-move-more-options").click();
  const skipCheckbox = form.getByTestId("workflow-move-skip-step-prompt");
  // The hover popover remains open while a field has focus. Focus the custom
  // checkbox before activating its label so the interaction is stable even
  // when the pointer crosses the popover boundary during the click.
  await skipCheckbox.focus();
  await form.getByText("Skip the step prompt", { exact: true }).click();

  await expect(skipCheckbox).toBeChecked();
  await expect(form).toBeVisible();
});

test("skip step prompt with instructions delivers only the instructions", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Desktop Skip With Instructions",
  );

  await openStepperMoveOptions(testPage);
  await fillMoveOverrides(testPage, { resetContext: false, skipStepPrompt: true });
  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-step-move-here").click();

  expect((await moveRequest).postDataJSON()).toEqual({
    workflow_id: expect.any(String),
    workflow_step_id: fixture.targetStepId,
    position: 0,
    entry_options: {
      skip_step_prompt: true,
      instructions: MOVE_INSTRUCTIONS,
    },
  });
  await expect(fixture.session.stepperStep("Verify")).toHaveAttribute("aria-current", "step", {
    timeout: 15_000,
  });
  await expectMoveInstructionsDelivered(fixture.session);
  await expect
    .poll(() => countSessionMessages(apiClient, fixture.primarySessionId, MOVE_INSTRUCTIONS), {
      timeout: 30_000,
      message: "instructions were not delivered exactly once to the primary session",
    })
    .toBe(1);

  // The step's durable prompt (and its e2e:message) is suppressed for this entry.
  await dwell(testPage, 2_000, "negative-assertion", "target step prompt must stay suppressed");
  expect(await countSessionMessages(apiClient, fixture.primarySessionId, TARGET_STEP_MESSAGE)).toBe(
    0,
  );
});

test("skip step prompt without instructions starts no turn and parks for input", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Desktop Skip No Instructions",
  );

  await openStepperMoveOptions(testPage);
  await fillMoveOverrides(testPage, {
    resetContext: false,
    skipStepPrompt: true,
    instructions: "",
  });
  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-step-move-here").click();

  expect((await moveRequest).postDataJSON()).toEqual({
    workflow_id: expect.any(String),
    workflow_step_id: fixture.targetStepId,
    position: 0,
    entry_options: {
      skip_step_prompt: true,
    },
  });
  await waitForStepCommitted(apiClient, fixture.taskId, fixture.targetStepId);

  // No prompt and no instructions: no turn starts, the session parks for input,
  // and the target step's durable message never appears.
  await expect
    .poll(() => sessionState(apiClient, fixture.taskId, fixture.primarySessionId), {
      timeout: 30_000,
      message: "skip-with-no-instructions session did not settle",
    })
    .toBe("WAITING_FOR_INPUT");
  await dwell(testPage, 2_000, "negative-assertion", "no turn should start for a bare skip move");
  expect(await countSessionMessages(apiClient, fixture.primarySessionId, TARGET_STEP_MESSAGE)).toBe(
    0,
  );
  expect(await sessionState(apiClient, fixture.taskId, fixture.primarySessionId)).toBe(
    "WAITING_FOR_INPUT",
  );
});
