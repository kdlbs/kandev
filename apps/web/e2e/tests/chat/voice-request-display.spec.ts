import { test, expect } from "../../fixtures/test-base";
import { waitForSessionDone } from "../../helpers/session";

test("voice request IDs stay out of chat and recalled drafts", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Review the task sidebar",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("Missing session");
  await waitForSessionDone(apiClient, task.id, task.session_id, "Initial prompt should finish");
  const prompt = "Review the changes to the task sidebar and run the tests.";
  const marker = "[voice request 30cb5579-0c28-49b4-8b90-f40d08561b05]";
  await apiClient.seedSessionMessage(task.session_id, {
    type: "message",
    authorType: "user",
    content: prompt + "\n\n" + marker,
    metadata: { source: "plugin:kandev-plugin-voice" },
    newTurn: true,
  });
  await testPage.goto(`/t/${task.id}`);
  const chat = testPage.locator('[data-testid="session-chat"]:visible').first();
  await expect(chat.getByText(prompt, { exact: true })).toBeVisible({ timeout: 30000 });
  await expect(chat).not.toContainText(marker);
  const editor = chat.locator('.tiptap.ProseMirror[contenteditable="true"]').first();
  await editor.click();
  await editor.press("ArrowUp");
  await expect(editor).toHaveText(prompt);
});
