import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { createMockFastSessionWithUnavailableEffort } from "./unavailable-launch-setting-helpers";

const unavailableEffortNotice = "Effort changed from max to Medium. max is no longer available.";

test("shows one unavailable setting notice on phone after context reset", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(150_000);

  const fixture = await createMockFastSessionWithUnavailableEffort(
    apiClient,
    seedData,
    `Unavailable effort phone ${Date.now()}`,
  );
  try {
    const gateway = watchWs(testPage);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const more = session.activeChat().getByTestId("phone-composer-more");
    await more.tap();
    const actions = testPage.getByRole("dialog", { name: "More actions" });
    const reset = actions.getByTestId("reset-context-button");
    await expect(reset).toBeVisible({ timeout: 30_000 });
    const resetCount = await session.contextResetDivider().count();
    await reset.tap();
    const resetResponse = gateway.waitForResponse("session.reset_context", {
      requestWhere: (payload) => payload.session_id === fixture.sessionId,
      where: (payload) => (payload as { success?: unknown }).success === true,
    });
    await session.resetContextConfirm().tap();
    await resetResponse;

    await expect(session.contextResetDivider()).toHaveCount(resetCount + 1, { timeout: 45_000 });
    await session.waitForChatIdle({ timeout: 45_000 });
    const notice = session.activeChat().getByText(unavailableEffortNotice, { exact: true });
    await expect(notice).toHaveCount(1);
    if (await actions.isVisible()) {
      await actions.getByRole("button", { name: "Close" }).tap();
      await expect(actions).not.toBeVisible();
    }
    await notice.scrollIntoViewIfNeeded();
    await prCapture.screenshot("phone-unavailable-effort", {
      caption: "Unavailable saved effort notice on a phone after context reset.",
    });

    const modelSelector = session.activeChat().getByTestId("model-config-trigger");
    await expect(modelSelector).toHaveCount(1);
    await expect(modelSelector).toContainText("Medium");
    await modelSelector.tap();
    await expect(modelSelector).toHaveAttribute("aria-expanded", "true");
  } finally {
    await apiClient.deleteAgentProfile(fixture.profileId, true).catch(() => undefined);
  }
});
