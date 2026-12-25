import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { createMockFastSessionWithUnavailableEffort } from "./unavailable-launch-setting-helpers";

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

    await session.sendMessage("resume with the saved effort");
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
    await session.resetContextConfirm().click();
    await expect(session.contextResetDivider()).toBeVisible({ timeout: 45_000 });
    await session.waitForChatIdle({ timeout: 45_000 });
    await expect(
      session.activeChat().getByText(unavailableEffortNotice, { exact: true }),
    ).toHaveCount(1);

    await session.sendMessage("continue after context reset");
    await session.waitForChatIdle({ timeout: 45_000 });
    await expect(
      session.activeChat().getByText("continue after context reset", { exact: true }),
    ).toBeVisible();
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
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const reset = await session.showResetContextButton();
    await reset.click();
    await session.resetContextConfirm().click();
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
