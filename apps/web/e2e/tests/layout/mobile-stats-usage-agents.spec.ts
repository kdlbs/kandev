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
      await breakdown.getByTestId("token-usage-tab-agents").tap();
      const rows = breakdown.getByTestId("token-usage-mobile-row");
      await expect(rows).toHaveCount(2);
      const claudeRow = breakdown.locator(
        '[data-testid="token-usage-mobile-row"][data-agent-id="claude"]',
      );
      await claudeRow.tap();
      const details = testPage.getByTestId("token-usage-details-sheet");
      await expect(details).toBeVisible();
      const tasks = details.getByTestId("token-usage-details-tasks");
      const models = details.getByTestId("token-usage-details-models");
      await expect(tasks.getByTestId("token-usage-details-task-row").first()).toContainText(
        fixture.claudeTaskTitle,
      );
      await expect(models.getByTestId("token-usage-details-model-row").first()).toContainText(
        /claude-sonnet-5\s*anthropic/,
      );
      await expect(testPage.getByTestId("token-usage-trend-agent-claude")).toBeVisible();
      await expect(details.getByTestId("token-usage-details-entry-shares")).toContainText(
        "50% of cost, 50% of tokens",
      );
      await prCapture.screenshot("stats-usage-agents-phone-details", {
        caption: "Token usage Agent details in the phone sheet",
      });

      const bodyScrollY = await testPage.evaluate(() => window.scrollY);
      await details.getByTestId("token-usage-details-breakdown-toggle").tap();
      await expect(details.getByTestId("token-usage-details-field-reasoning_tokens")).toBeVisible();
      await details.getByTestId("token-usage-details-coverage-toggle").tap();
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

      await breakdown.getByTestId("token-usage-agent-filter").tap();
      await testPage.getByTestId("token-usage-agent-option-codex").tap();
      await breakdown.getByTestId("token-usage-provider-filter").tap();
      await testPage.getByTestId("token-usage-provider-option-openai").tap();
      await expect(testPage.getByTestId("token-usage-summary")).toContainText("300");
      await expect(rows).toHaveCount(1);
      const codexRow = breakdown.locator(
        '[data-testid="token-usage-mobile-row"][data-agent-id="codex"]',
      );
      await codexRow.tap();
      const codexDetails = testPage.getByTestId("token-usage-details-sheet");
      await expect(codexDetails.getByTestId("token-usage-details-tasks")).toContainText(
        "Deleted task",
      );
      const codexModels = codexDetails.getByTestId("token-usage-details-models");
      await expect(codexModels.getByTestId("token-usage-details-model-row")).toHaveCount(2);
      await expect(codexModels).toContainText("gpt-5.3-codex");
      await expect(codexModels).toContainText("gpt-5.2-codex");
      await testPage.keyboard.press("Escape");
      await expect(codexDetails).toBeHidden();
      await expect(codexRow).toBeFocused();
      await expectUsageCopy(testPage, "300", true);
      const copiedText = await testPage.evaluate(
        () => (window as Window & { usageCopy?: string }).usageCopy ?? "",
      );
      expect(copiedText).toContain("Agent: Codex");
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
