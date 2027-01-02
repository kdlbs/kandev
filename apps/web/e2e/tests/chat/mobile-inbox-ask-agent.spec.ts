// @covers AC-UI-INBOX-TRIAGE-004.2, AC-UI-INBOX-TRIAGE-004.3
import { expect, test } from "../../fixtures/test-base";
import { routeMainWebSocketWithMessageAddResponseDrop } from "../../helpers/ws-drop";
import { expectPhoneInboxRowLayout } from "./inbox-triage.helpers";
import { seedFixableInboxPRAttention } from "./inbox-ask-agent.helpers";

test("shows and sends the PR repair request on phone after a dropped response", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const wsDrop = await routeMainWebSocketWithMessageAddResponseDrop(testPage);
  const { task } = await seedFixableInboxPRAttention(apiClient, seedData);
  if (!task.session_id) throw new Error("fixable PR fixture has no task session");

  await testPage.goto("/needs-you-inbox");
  const row = testPage
    .locator('[data-kind="pull_request"]')
    .filter({ hasText: "Inbox PR review task" });
  await expect(row).toHaveCount(1, { timeout: 30_000 });
  await expect(row).toContainText("Merge conflict");
  await expect(row).toContainText("Checks failed");
  await expectPhoneInboxRowLayout(testPage.getByTestId("inbox-item-list"));
  const ask = row.getByTestId("inbox-ask-agent");
  await expect(ask).toBeVisible();
  await prCapture.screenshot("phone-ask-agent-to-fix", {
    caption: "Phone Inbox PR row keeps Ask agent to fix visible",
  });

  wsDrop.dropNextMessageAddResponse();
  await ask.tap();
  await expect
    .poll(wsDrop.droppedCount, {
      message: "expected the test proxy to drop the correlated phone message.add response",
      timeout: 20_000,
    })
    .toBeGreaterThan(0);
  await expect(row.getByTestId("inbox-agent-asked")).toBeVisible({ timeout: 30_000 });

  await expect
    .poll(async () => {
      const messages = await apiClient.listSessionMessages(task.session_id!);
      return messages.messages.filter(
        (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
      ).length;
    })
    .toBe(1);
  await prCapture.screenshot("phone-ask-agent-asked", {
    caption: "Phone Inbox PR row shows the repair request was sent",
  });
  const stored = await apiClient.listSessionMessages(task.session_id);
  const prompt = stored.messages.find(
    (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
  );
  expect(prompt?.content).toContain("#21: Merge conflict");
  expect(prompt?.content).toContain("#22: Checks failed");
  prCapture.flush();
});
