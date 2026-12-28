import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

const SEEDED_MESSAGE = "Mobile favorite touch target fixture message";

test.describe("Mobile chat message favorite toggle", () => {
  test("matches sibling action icon size and toggles a message by touch", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Mobile Message Favorite", {
      description: "mobile favorite touch target fixture",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "IDLE",
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: SEEDED_MESSAGE,
    });

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    const chat = session.activeChat();
    const messageBody = chat
      .locator("[data-agent-message-body][data-message-id]")
      .filter({ hasText: SEEDED_MESSAGE });
    await messageBody.tap();
    const actionsRow = messageBody.locator("xpath=..");
    const star = actionsRow.getByRole("button", { name: "Mark message as favorite" });
    const copy = actionsRow.getByRole("button", { name: "Copy message to clipboard" });
    await expect(star).toBeVisible();
    await expect(copy).toBeVisible();

    // The star must render at the same size as the sibling action icons on
    // the phone viewport instead of the oversized 44px target.
    const starBox = await star.boundingBox();
    const copyBox = await copy.boundingBox();
    expect(starBox).not.toBeNull();
    expect(copyBox).not.toBeNull();
    expect(Math.abs(starBox!.width - copyBox!.width)).toBeLessThanOrEqual(2);
    expect(Math.abs(starBox!.height - copyBox!.height)).toBeLessThanOrEqual(2);

    await star.tap();
    await expect(
      actionsRow.getByRole("button", { name: "Remove message from favorites" }),
    ).toBeVisible();
  });

  test("reveals message actions by keyboard and dismisses them from the composer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Mobile Message Actions", {
      description: "mobile message keyboard disclosure fixture",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "IDLE",
    });
    const { messageId } = await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "Keyboard action disclosure fixture",
    });

    await testPage.setViewportSize({ width: 390, height: 844 });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    const disclosure = testPage.getByTestId(`message-action-disclosure-${messageId}`);
    const actions = testPage.getByTestId(`message-action-row-${messageId}`);
    const copy = actions.getByRole("button", { name: "Copy message to clipboard" });
    await expect(disclosure).toHaveAttribute("aria-expanded", "false");
    await expect(copy).toBeHidden();

    await testPage.getByTestId("mobile-task-picker-trigger").focus();
    for (let attempt = 0; attempt < 80; attempt += 1) {
      await testPage.keyboard.press("Tab");
      if (await disclosure.evaluate((element) => element === document.activeElement)) break;
    }
    await expect(disclosure).toBeFocused();
    await expect(disclosure).toHaveAccessibleName("More actions");
    await testPage.keyboard.press("Enter");
    await expect(disclosure).toHaveAttribute("aria-expanded", "true");
    await expect(copy).toBeVisible();

    const composer = session
      .activeChat()
      .locator('.tiptap.ProseMirror[contenteditable="true"]')
      .first();
    await composer.tap();
    await expect(copy).toBeHidden();
  });
});
