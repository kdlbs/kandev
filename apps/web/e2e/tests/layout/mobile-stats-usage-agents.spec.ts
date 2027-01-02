import { expect, test } from "../../fixtures/test-base";
import { installFixturePlugin, uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { expectUsageCopy, seedAgentsUsage } from "../../helpers/usage-history";

test.describe("Phone token usage agents exploration", () => {
  test.describe.configure({ retries: 0 });

  test("opens the details sheet by touch, scrolls inside it, and returns focus", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    await installFixturePlugin(testPage);
    try {
      const fixture = await seedAgentsUsage(testPage, apiClient, seedData);
      await testPage.setViewportSize({ width: 393, height: 620 });
      await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=all`);

      const breakdown = testPage.getByTestId("token-usage-breakdown");
      await breakdown.getByRole("combobox", { name: "View", exact: true }).tap();
      await testPage.getByRole("option", { name: "Agents", exact: true }).tap();
      const rows = breakdown.getByTestId("token-usage-mobile-row");
      await expect(rows).toHaveCount(2);
      const claudeRow = rows.filter({ hasText: "Claude" });
      await claudeRow.tap();
      const details = testPage.getByTestId("token-usage-details-sheet");
      await expect(details).toBeVisible();
      const tasks = details.getByRole("region", { name: "Most expensive tasks" });
      const models = details.getByRole("region", { name: "Models used" });
      await expect(tasks.getByRole("link", { name: fixture.claudeTaskTitle })).toBeVisible();
      await expect(models).toContainText("claude-sonnet-5 · anthropic");
      await expect(
        testPage.getByTestId("token-usage-trend").locator('ul[aria-label="Agents"]'),
      ).toContainText(/Claude/i);
      await expect(details).toContainText("Cost share");
      await expect(details).toContainText("Token share");
      await expect(details).toContainText("Reasoning");
      await prCapture.screenshot("stats-usage-agents-phone-details", {
        caption: "Token usage Agent details in the phone sheet",
      });

      const bodyScrollY = await testPage.evaluate(() => window.scrollY);
      await details.getByText("Sources and coverage", { exact: true }).tap();
      const scrollArea = details.getByTestId("token-usage-details-scroll");
      const dimensions = await scrollArea.evaluate((element) => ({
        scrollHeight: element.scrollHeight,
        clientHeight: element.clientHeight,
      }));
      expect(dimensions.scrollHeight).toBeGreaterThan(dimensions.clientHeight);
      await scrollArea.evaluate((element) => element.scrollTo(0, element.scrollHeight));
      await expect
        .poll(() => scrollArea.evaluate((element) => element.scrollTop))
        .toBeGreaterThan(0);
      expect(await testPage.evaluate(() => window.scrollY)).toBe(bodyScrollY);
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
      await testPage.screenshot({ path: testInfo.outputPath("phone-agents-details.png") });

      await testPage.keyboard.press("Escape");
      await expect(details).toBeHidden();
      await expect(claudeRow).toBeFocused();

      await breakdown.getByRole("combobox", { name: "Agent", exact: true }).tap();
      await testPage.getByRole("option", { name: /Codex/i }).tap();
      await breakdown.getByRole("combobox", { name: "Provider", exact: true }).tap();
      await testPage.getByRole("option", { name: "openai", exact: true }).tap();
      await expect(testPage.getByTestId("token-usage-summary")).toContainText("300");
      await expect(rows).toHaveCount(1);
      const codexRow = rows.filter({ hasText: "Codex" });
      await codexRow.tap();
      const codexDetails = testPage.getByTestId("token-usage-details-sheet");
      await expect(
        codexDetails.getByRole("region", { name: "Most expensive tasks" }),
      ).toContainText("Deleted task");
      const codexModels = codexDetails.getByRole("region", { name: "Models used" });
      await expect(codexModels).toContainText("gpt-5.3-codex");
      await expect(codexModels).toContainText("gpt-5.2-codex");
      await testPage.keyboard.press("Escape");
      await expect(codexDetails).toBeHidden();
      await expect(codexRow).toBeFocused();
      await expectUsageCopy(testPage, "300", true);
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
    } finally {
      await uninstallFixturePlugin(apiClient);
    }
  });
});
