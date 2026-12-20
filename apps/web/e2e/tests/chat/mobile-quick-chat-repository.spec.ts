import { environmentScenarios } from "./quick-chat-environment-flow";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  addQuickChatRepository,
  openQuickChatSetup,
  startQuickChatFromSetup,
} from "./quick-chat-helpers";
import { assertDirtyQuickChatDeletion } from "./quick-chat-dirty-delete-helpers";

test.describe("Quick Chat repository context on mobile", () => {
  // @covers AC-UI-TASK-CLEANUP-CONFIRMATION-001.12 AC-UI-TASK-CLEANUP-CONFIRMATION-001.14
  test("deletes dirty repository quick chat with consent", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await assertDirtyQuickChatDeletion(testPage, apiClient, seedData.repositoryId, true, prCapture);
  });

  test("selects an agent and repository branch without hidden actions", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const { workspaces } = await apiClient.listWorkspaces();
    const workspace = workspaces.find((candidate) => candidate.id === seedData.workspaceId);
    expect(workspace).toBeTruthy();
    const { executors } = await apiClient.listExecutors();
    const localExecutor = executors.find((executor) => executor.type === "local");
    expect(localExecutor).toBeTruthy();
    const originalExecutorId = workspace?.default_executor_id ?? "";
    await apiClient.updateWorkspace(seedData.workspaceId, {
      default_executor_id: localExecutor!.id,
    });
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    let dialog: Awaited<ReturnType<typeof openQuickChatSetup>>;
    try {
      dialog = await openQuickChatSetup(testPage);
      await expect(dialog.getByTestId("quick-chat-resize-left")).not.toBeVisible();
      await expect(dialog.getByTestId("quick-chat-resize-right")).not.toBeVisible();
      await expect(
        dialog.getByText("Chat with an agent about an idea, question, or codebase."),
      ).toBeVisible();

      const agentSelector = dialog.getByTestId("agent-profile-selector");
      const selectedAgentLabel = agentSelector.locator("#quick-chat-agent-selected-value");
      await expect(selectedAgentLabel).toHaveCSS("white-space", "nowrap");
      await expect(selectedAgentLabel).toHaveCSS("text-overflow", "ellipsis");
      await prCapture.screenshot("agent-profile-picker-phone", {
        caption: "The phone agent picker truncates its trigger label with an ellipsis.",
      });
      if (await agentSelector.getByText("Select agent", { exact: false }).isVisible()) {
        await agentSelector.click();
        await testPage.getByRole("option").first().click();
      }
      await expect(dialog.getByTestId("quick-chat-environment")).toContainText("Local");
      await addQuickChatRepository(dialog, testPage, seedData.repositoryId, true);
      await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
        "A repository was added, so this chat will use an isolated Worktree.",
      );
      await expect(dialog.getByTestId("quick-chat-environment-hint")).toContainText(
        "A git worktree will be created from the base branch.",
      );
    } finally {
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: originalExecutorId,
      });
    }
    await prCapture.screenshot("repository-help-phone", {
      caption: "Quick Chat repository isolation guidance on phone",
    });
    await expect(dialog.getByTestId("branch-chip-trigger")).toContainText("main", {
      timeout: 10_000,
    });
    await assertNoDocumentHorizontalOverflow(testPage);

    await startQuickChatFromSetup(dialog, testPage);
    await expect(dialog.locator(".tiptap.ProseMirror")).toBeVisible({ timeout: 30_000 });
    await assertNoDocumentHorizontalOverflow(testPage);

    await dialog.getByTestId("quick-chat-add-menu-trigger").click();
    await testPage.getByTestId("quick-chat-new-agent").click();
    await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible({ timeout: 5_000 });
    const secondAgentSelector = dialog.getByTestId("agent-profile-selector");
    if (await secondAgentSelector.getByText("Select agent", { exact: false }).isVisible()) {
      await secondAgentSelector.click();
      await testPage.getByRole("option").first().click();
    }
    await startQuickChatFromSetup(dialog, testPage);
    await expect(dialog.locator(".tiptap.ProseMirror")).toBeVisible({ timeout: 30_000 });

    const originalTabs = dialog.getByTestId("quick-chat-tab");
    await expect(originalTabs).toHaveCount(2);
    const readTabNames = (tabs: typeof originalTabs) =>
      tabs
        .locator("button")
        .evaluateAll((buttons) =>
          buttons.map((button) => button.textContent?.trim() ?? "").filter(Boolean),
        );
    const originalNames = await readTabNames(originalTabs);

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    await testPage.keyboard.press(`${modifier}+Shift+q`);

    const restoredDialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    const restoredTabs = restoredDialog.getByTestId("quick-chat-tab");
    await expect(restoredTabs).toHaveCount(2);
    await expect
      .poll(async () => (await readTabNames(restoredTabs)).toSorted())
      .toEqual(originalNames.toSorted());
    await expect(restoredDialog.getByTestId("quick-chat-setup")).not.toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});
environmentScenarios(true);
