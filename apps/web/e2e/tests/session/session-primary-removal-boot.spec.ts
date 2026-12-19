import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";
import { registerRemovalSettingsHooks } from "../../helpers/session-removal";
import { observeReadTraffic, sessionReadState } from "../../helpers/unread-divider";
import { expectBootConversationRoute } from "../../helpers/session-route-boot";

registerRemovalSettingsHooks(test);

test.describe("owned removal transcript visibility", () => {
  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.12
  test("opens a hidden explicit conversation through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const closeBehavior = (await apiClient.getUserSettings()).settings.agent_tab_close_behavior;
    try {
      await apiClient.saveUserSettings({ agent_tab_close_behavior: "hide_panel" });
      const opened = await expectBootConversationRoute(testPage, apiClient, seedData);
      await testPage.screenshot({ path: test.info().outputPath("boot-explicit-conversation.png") });
      const session = new SessionPage(testPage);
      await session.addPanelButton().click();
      await testPage.getByRole("menuitem", { name: "Plan", exact: true }).click();
      await expect(session.activeChat()).toHaveCount(0);
      const traffic = observeReadTraffic(testPage);
      const later = await apiClient.seedSessionMessage(opened.requestedId, {
        type: "message",
        content: "Plan must survive consumed boot focus",
      });
      await dwell(testPage, 500, "negative-assertion", "Consumed boot focus must not steal Plan");
      await expect(session.activeChat()).toHaveCount(0);
      expect((await sessionReadState(apiClient, opened.requestedId)).cursor).toBe(
        opened.requestedTail,
      );
      expect(traffic.markReads.filter((row) => row.messageId === later.messageId)).toEqual([]);
    } finally {
      await apiClient.saveUserSettings({ agent_tab_close_behavior: closeBehavior });
    }
  });

  test("opens an inactive maximized conversation through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await expectBootConversationRoute(testPage, apiClient, seedData, true);
    await testPage.screenshot({ path: test.info().outputPath("boot-maximized-conversation.png") });
  });

  test("opens a parked split conversation through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await expectBootConversationRoute(testPage, apiClient, seedData, "parked");
    await testPage.screenshot({ path: test.info().outputPath("boot-parked-conversation.png") });
  });

  test("opens a hidden never-snapshotted conversation through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const closeBehavior = (await apiClient.getUserSettings()).settings.agent_tab_close_behavior;
    try {
      await apiClient.saveUserSettings({ agent_tab_close_behavior: "hide_panel" });
      await expectBootConversationRoute(testPage, apiClient, seedData, "hidden");
      await testPage.screenshot({ path: test.info().outputPath("boot-hidden-maximized.png") });
    } finally {
      await apiClient.saveUserSettings({ agent_tab_close_behavior: closeBehavior });
    }
  });

  test("restores a vertically split conversation through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await expectBootConversationRoute(testPage, apiClient, seedData, "tree");
    await testPage.screenshot({ path: test.info().outputPath("boot-tree-restore.png") });
  });

  test("restores a legacy maximize selection through real Go boot", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await expectBootConversationRoute(testPage, apiClient, seedData, "legacy");
    await testPage.screenshot({ path: test.info().outputPath("boot-legacy-restore.png") });
  });
});
