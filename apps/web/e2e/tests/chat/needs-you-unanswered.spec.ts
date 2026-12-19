import { expect, test } from "../../fixtures/test-base";
import { seedSupersededClarification } from "../../helpers/clarification";

test("closes an unanswered question from the Inbox", async ({ testPage, apiClient, seedData }) => {
  const title = "Inbox unanswered question";
  const fixture = await seedSupersededClarification(apiClient, seedData, title, "answered");
  try {
    await testPage.goto("/needs-you-inbox");
    const row = testPage.getByTestId("needs-you-unanswered-row").filter({ hasText: title });
    await expect(row).toBeVisible();
    await row.getByTestId("needs-you-unanswered-row-toggle").click();
    await expect(row).toContainText(fixture.oldQuestionPrompt);
    await row.getByTestId("needs-you-unanswered-close").click();
    await expect(row).toHaveCount(0);
    await testPage.reload();
    await expect(row).toHaveCount(0);
  } finally {
    await apiClient.deleteTask(fixture.taskId);
  }
});
