import { test, expect } from "../../fixtures/test-base";
import { startQuickChatFromSetup, waitForSessionSettledBaseline } from "../chat/quick-chat-helpers";
import { waitForFiniteAnimations } from "../../helpers/animations";

test("Quick Chat hosts context reset without losing its draft or dialog", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await testPage.goto("/");
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("mobile-quick-chat-button").tap();
  const chat = testPage.getByRole("dialog", { name: "Quick Chat" });
  const started = await startQuickChatFromSetup(chat, testPage);
  await waitForSessionSettledBaseline(apiClient, started.task_id, started.session_id);
  const more = chat.getByTestId("phone-composer-more");
  const editor = chat.locator(".tiptap.ProseMirror");
  await editor.fill("Keep this unsent mobile draft");
  await more.tap();
  const sheet = testPage.getByRole("dialog", { name: "More actions" });
  const reset = sheet.getByTestId("reset-context-button");
  await expect(reset).toBeVisible({ timeout: 30000 });
  const dialogId = await sheet.getAttribute("id");
  await reset.tap();
  const step = testPage.getByRole("dialog", { name: "Reset agent context?" });
  await expect(step).toHaveAttribute("id", dialogId!);
  await expect(testPage.locator('[data-slot="dialog-content"]')).toHaveCount(1);
  await expect(testPage.locator('[data-slot="drawer-content"]')).toHaveCount(1);
  await expect(step.getByRole("button", { name: "Cancel" })).toBeFocused();
  await waitForFiniteAnimations(step);
  await expect(testPage.getByRole("tooltip")).toHaveCount(0);
  await prCapture.screenshot("quick-chat-context-reset-step", {
    caption: "The More sheet hosts reset confirmation while Quick Chat retains the draft",
  });
  await step.getByRole("button", { name: "Back" }).tap();
  await expect(reset).toBeFocused();
  await testPage.keyboard.press("Escape");
  await expect(more).toBeFocused();
  await expect(chat).toBeVisible();
  await expect(editor).toHaveText("Keep this unsent mobile draft");
});
