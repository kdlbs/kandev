import { expect, test } from "../../fixtures/test-base";

test.describe("Token usage stats navigation", () => {
  test("switches between overview and token usage routes", async ({ testPage, seedData }) => {
    await testPage.goto(`/stats?workspaceId=${seedData.workspaceId}`);
    await expect(testPage.getByRole("button", { name: "Copy Stats", exact: true })).toBeVisible();
    const navigationPositions: number[] = [];
    const recordNavigationPosition = async (topbarTestId: string) => {
      const topbar = testPage.getByTestId(topbarTestId);
      const titleBox = await topbar.getByText("Statistics", { exact: true }).boundingBox();
      const navigationBox = await topbar.getByRole("tablist").boundingBox();
      if (!titleBox || !navigationBox) throw new Error("Stats header geometry is unavailable");
      navigationPositions.push(navigationBox.x);
      expect(navigationBox.x - titleBox.x - titleBox.width).toBeGreaterThanOrEqual(0);
      expect(navigationBox.x - titleBox.x - titleBox.width).toBeLessThan(80);
    };
    await recordNavigationPosition("stats-topbar");

    await testPage.getByRole("tab", { name: "Token Usage", exact: true }).click();
    await expect(testPage).toHaveURL(/\/stats\/token-usage\?workspaceId=/);
    await expect(testPage.getByTestId("token-usage-topbar")).toBeVisible();
    await recordNavigationPosition("token-usage-topbar");

    await testPage.getByRole("tab", { name: "Workflows", exact: true }).click();
    await expect(testPage).toHaveURL(/\/stats\/workflows\?workspaceId=/);
    await recordNavigationPosition("stats-topbar");

    await testPage.getByRole("tab", { name: "Overview", exact: true }).click();
    await expect(testPage).toHaveURL(/\/stats\?workspaceId=/);
    await expect(testPage.getByRole("button", { name: "Copy Stats", exact: true })).toBeVisible();
    await recordNavigationPosition("stats-topbar");
    expect(Math.max(...navigationPositions) - Math.min(...navigationPositions)).toBeLessThan(2);
  });
});
