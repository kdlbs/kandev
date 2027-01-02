import { expect, test } from "../../fixtures/test-base";
import { installFixturePlugin, uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { expectUsageCopy, seedAgentsUsage } from "../../helpers/usage-history";

test.describe("Token usage agents exploration", () => {
  test.describe.configure({ retries: 0 });

  test("groups connection variants and keeps filtered charts, totals, and details aligned", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    await installFixturePlugin(testPage);
    try {
      const fixture = await seedAgentsUsage(testPage, apiClient, seedData);
      await testPage.setViewportSize({ width: 1600, height: 1000 });
      await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=all`);

      const breakdown = testPage.getByTestId("token-usage-breakdown");
      await breakdown.getByRole("tab", { name: "Agents", exact: true }).click();
      const table = testPage.getByTestId("token-usage-table");
      await expect(table.getByTestId("token-usage-row")).toHaveCount(2);
      const codexRow = table.getByTestId("token-usage-row").filter({ hasText: "Codex" });
      const claudeRow = table.getByTestId("token-usage-row").filter({ hasText: "Claude" });
      await expect(codexRow.locator("td").nth(1)).toHaveText("2");
      await expect(codexRow).toContainText("300");
      await expect(claudeRow).toContainText("300");

      const claudeTrigger = claudeRow.getByRole("button", { name: /View details for Claude/i });
      await claudeTrigger.click();
      const details = testPage.getByTestId("token-usage-details-panel");
      const tasks = details.getByRole("region", { name: "Most expensive tasks" });
      const models = details.getByRole("region", { name: "Models used" });
      await expect(tasks.getByRole("link", { name: fixture.claudeTaskTitle })).toBeVisible();
      await expect(models).toContainText("claude-sonnet-5 · anthropic");
      await expect(details).toContainText("Cost share");
      await expect(details).toContainText("Token share");
      await expect(details).toContainText("Reasoning");
      const trend = testPage.getByTestId("token-usage-trend");
      await expect(trend.getByRole("list", { name: "Agents" })).toContainText(/Claude/i);
      await expect(trend.locator('svg [fill-opacity="0.25"]')).toHaveCount(1);
      const statsPage = testPage.getByTestId("token-usage-topbar").locator("xpath=..");
      await prCapture.screenshot("stats-usage-agents-desktop", {
        caption: "Token usage Agents view with Claude details on desktop",
        locator: statsPage,
      });
      await testPage.screenshot({ path: testInfo.outputPath("desktop-agents-details.png") });

      await testPage.keyboard.press("Escape");
      await expect(details).toBeHidden();
      await expect(claudeTrigger).toBeFocused();
      const agentFilter = breakdown.getByRole("combobox", { name: "Agent", exact: true });
      await agentFilter.click();
      await testPage.getByRole("option", { name: /Codex/i }).click();
      const providerFilter = breakdown.getByRole("combobox", { name: "Provider", exact: true });
      await providerFilter.click();
      await testPage.getByRole("option", { name: "openai", exact: true }).click();

      await expect(testPage.getByTestId("token-usage-summary")).toContainText("300");
      await expect(table.getByTestId("token-usage-row")).toHaveCount(1);
      await trend.getByRole("button", { name: "Tokens", exact: true }).click();
      await expect(testPage.getByTestId("token-usage-chart-table")).toContainText(/Codex/i);
      await expect(testPage.getByTestId("token-usage-chart-table")).toContainText("300");
      await expectUsageCopy(testPage, "300", false);
      const copied = await testPage.evaluate(
        () => (window as Window & { usageCopy?: string }).usageCopy,
      );
      expect(copied).toContain("Agent: codex");
      expect(copied).toContain("Provider: openai");

      const codexTrigger = table
        .getByTestId("token-usage-row")
        .getByRole("button", { name: /View details for Codex/i });
      await codexTrigger.focus();
      await testPage.keyboard.press("Enter");
      const codexDetails = testPage.getByTestId("token-usage-details-panel");
      const codexTasks = codexDetails.getByRole("region", { name: "Most expensive tasks" });
      const codexModels = codexDetails.getByRole("region", { name: "Models used" });
      await expect(codexTasks.getByRole("link", { name: fixture.codexTaskTitle })).toBeVisible();
      await expect(codexTasks).toContainText("Deleted task");
      await expect(codexModels).toContainText("gpt-5.3-codex");
      await expect(codexModels).toContainText("gpt-5.2-codex");
      await testPage.screenshot({
        path: testInfo.outputPath("desktop-codex-filtered-details.png"),
      });
      await testPage.keyboard.press("Escape");
      await expect(codexDetails).toBeHidden();
      await expect(codexTrigger).toBeFocused();
    } finally {
      await uninstallFixturePlugin(apiClient);
    }
  });
});
