import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  createMockFastSessionWithUnavailableEffort,
  expectPromptTurnAnswered,
} from "./unavailable-launch-setting-helpers";

const unavailableEffortNotice = "Effort changed from max to Medium. max is no longer available.";

test("continues after resume and reset when a saved option is no longer offered", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);

  const fixture = await createMockFastSessionWithUnavailableEffort(
    apiClient,
    seedData,
    `Unavailable effort desktop ${Date.now()}`,
  );
  try {
    const gateway = watchWs(testPage);
    let session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await expect(
      session.activeChat().getByText("simple mock response", { exact: false }),
    ).toBeVisible({
      timeout: 30_000,
    });
    await session.waitForChatIdle({ timeout: 30_000 });

    await apiClient.stopSession({ session_id: fixture.sessionId, force: true });
    await expect
      .poll(async () => (await apiClient.getTaskSession(fixture.sessionId)).session.state, {
        timeout: 30_000,
        message: "session did not stop before the unavailable setting was replayed",
      })
      .toBe("CANCELLED");

    const resumePrompt = "resume with the saved effort";
    const beforeResumeMessageIds = new Set(
      (await apiClient.listSessionMessages(fixture.sessionId)).messages.map(
        (message) => message.id,
      ),
    );
    await session.sendMessage(resumePrompt);
    await expectPromptTurnAnswered(
      apiClient,
      fixture.sessionId,
      resumePrompt,
      beforeResumeMessageIds,
    );
    await session.waitForChatIdle({ timeout: 60_000 });
    const notice = session.activeChat().getByText(unavailableEffortNotice, { exact: true });
    await expect(notice).toHaveCount(1);
    await expect(
      session.activeChat().getByText("resume with the saved effort", { exact: true }),
    ).toBeVisible();
    await testPage.reload();
    session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(
      session.activeChat().getByText(unavailableEffortNotice, { exact: true }),
    ).toHaveCount(1);

    const reset = await session.showResetContextButton();
    await reset.click();
    const resetResponse = gateway.waitForResponse("session.reset_context", {
      requestWhere: (payload) => payload.session_id === fixture.sessionId,
      where: (payload) => (payload as { success?: unknown }).success === true,
    });
    await session.resetContextConfirm().click();
    await resetResponse;
    await expect(session.contextResetDivider()).toBeVisible({ timeout: 45_000 });
    await session.waitForChatIdle({ timeout: 45_000 });
    await expect(
      session.activeChat().getByText(unavailableEffortNotice, { exact: true }),
    ).toHaveCount(1);

    const resetPrompt = "continue after context reset";
    const beforeResetMessageIds = new Set(
      (await apiClient.listSessionMessages(fixture.sessionId)).messages.map(
        (message) => message.id,
      ),
    );
    await session.sendMessage(resetPrompt);
    await expectPromptTurnAnswered(
      apiClient,
      fixture.sessionId,
      resetPrompt,
      beforeResetMessageIds,
    );
    await session.waitForChatIdle({ timeout: 45_000 });
    await expect(session.activeChat().getByText(resetPrompt, { exact: true })).toBeVisible();
  } finally {
    await apiClient.deleteAgentProfile(fixture.profileId, true).catch(() => undefined);
  }
});

test("a live session drops an unavailable override and shows the current selector value", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(150_000);

  const fixture = await createMockFastSessionWithUnavailableEffort(
    apiClient,
    seedData,
    `Unavailable effort reset ${Date.now()}`,
  );
  try {
    const gateway = watchWs(testPage);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const reset = await session.showResetContextButton();
    await reset.click();
    const resetResponse = gateway.waitForResponse("session.reset_context", {
      requestWhere: (payload) => payload.session_id === fixture.sessionId,
      where: (payload) => (payload as { success?: unknown }).success === true,
    });
    await session.resetContextConfirm().click();
    await resetResponse;
    await expect(session.contextResetDivider()).toBeVisible({ timeout: 45_000 });
    await session.waitForChatIdle({ timeout: 45_000 });
    await expect(
      session.activeChat().getByText(unavailableEffortNotice, { exact: true }),
    ).toHaveCount(1);

    const modelSelector = session.activeChat().getByTestId("model-config-trigger");
    await expect(modelSelector).toHaveCount(1);
    await expect(modelSelector).toContainText("Medium");
    await prCapture.screenshot("desktop-reset-unavailable-effort", {
      caption: "After context reset, the selector shows the available effort value.",
    });
    await modelSelector.click();
    await expect(modelSelector).toHaveAttribute("aria-expanded", "true");
  } finally {
    await apiClient.deleteAgentProfile(fixture.profileId, true).catch(() => undefined);
  }
});
