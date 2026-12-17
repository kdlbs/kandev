import { destinationScenarios } from "./quick-chat-destination-flow";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { startQuickChatFromSetup } from "./quick-chat-helpers";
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
    prCapture,
  }) => {
    test.setTimeout(90_000);
    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${modifier}+Shift+q`);

    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(dialog.getByTestId("quick-chat-setup")).toBeVisible({ timeout: 10_000 });
    await expect(dialog.getByTestId("quick-chat-resize-left")).not.toBeVisible();
    await expect(dialog.getByTestId("quick-chat-resize-right")).not.toBeVisible();
    await expect(
      dialog.getByText("Chat with an agent about an idea, question, or codebase."),
    ).toBeVisible();

    const agentSelector = dialog.getByTestId("agent-profile-selector");
    if (await agentSelector.getByText("Select agent", { exact: false }).isVisible()) {
      await agentSelector.click();
      await testPage.getByRole("option").first().click();
    }
    await dialog.getByTestId("add-repository").click();
    await expect(testPage.getByTestId("quick-chat-repository-context-help")).toContainText(
      "Uses the selected branch. Uncommitted changes are excluded.",
    );
    await prCapture.screenshot("repository-help-phone", {
      caption: "Quick Chat repository isolation guidance on phone",
    });
    await testPage.getByRole("option").first().click();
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
destinationScenarios();
