import { expect, type Locator, type Page } from "@playwright/test";

export type TaskListingToolbarPanel = "filter" | "display";

export async function openTaskListingPanel(
  page: Page,
  panel: TaskListingToolbarPanel,
): Promise<Locator> {
  const trigger = page.getByTestId(`task-listing-${panel}-button`);
  const content = page.getByTestId(`task-listing-${panel}-content`);
  if (!(await content.isVisible())) await trigger.click();
  await expect(content).toBeVisible();
  return content;
}

export async function closeTaskListingPanel(
  page: Page,
  panel: TaskListingToolbarPanel,
): Promise<void> {
  const trigger = page.getByTestId(`task-listing-${panel}-button`);
  const content = page.getByTestId(`task-listing-${panel}-content`);
  if (await content.isVisible()) await trigger.click({ force: true });
  await expect(content).toHaveCount(0);
}
