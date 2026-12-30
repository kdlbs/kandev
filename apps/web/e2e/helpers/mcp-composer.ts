import { expect, type Page } from "@playwright/test";

export async function openComposerMCP(page: Page) {
  const more = page.getByTestId("phone-composer-more");
  const trigger = page.getByTestId("mcp-status-trigger");
  await expect(more.or(trigger).first()).toBeVisible({ timeout: 15_000 });
  if ((await more.isVisible()) && (await more.getAttribute("aria-expanded")) !== "true") {
    if (await page.evaluate(() => navigator.maxTouchPoints > 0)) await more.tap();
    else await more.click();
  }
  await trigger.click();
}
export async function openMCPComposerCustomization(page: Page) {
  await openComposerMCP(page);
  const explorer = page.getByTestId("mcp-server-explorer");
  await expect(explorer).toBeVisible();
  await explorer.getByTestId("mcp-customize-tab").click();
  return explorer;
}
