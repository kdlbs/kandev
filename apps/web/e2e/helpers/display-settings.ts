import { openTaskListingPanel } from "./task-listing-toolbar";
import { expect, type Page } from "@playwright/test";

export type DisplaySettingsGroup = "filters" | "sort" | "preview" | "list-rows";

export async function expandDisplaySettingsGroup(
  page: Page,
  group: DisplaySettingsGroup,
  surface: "desktop" | "mobile" = "desktop",
): Promise<void> {
  const prefix = surface === "mobile" ? "mobile-display-settings" : "display-settings";
  const toggle = page.getByTestId(`${prefix}-${group}-toggle`);
  await expect(toggle).toBeVisible();
  if ((await toggle.getAttribute("aria-expanded")) !== "true") {
    if (surface === "mobile") {
      await toggle.tap();
    } else {
      await toggle.click();
    }
  }
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
}

/**
 * Selects exactly one option of a multi-select filter section, or clears the
 * selection when `option` is "All". The section lists `<testId>-all` and one
 * labelled checkbox per option.
 */
export async function selectOnlyFilterOption(
  page: Page,
  testId: string,
  option: string | "All",
): Promise<void> {
  const section = page.getByTestId(testId);
  const all = page.getByTestId(`${testId}-all`);
  if ((await all.getAttribute("aria-checked")) !== "true") {
    await all.click();
  }
  await expect(all).toBeChecked();
  if (option === "All") return;
  const row = section.getByRole("checkbox", { name: option, exact: true });
  await row.click();
  await expect(row).toBeChecked();
  await expect(all).not.toBeChecked();
}

/** Same as `selectOnlyFilterOption` for the Tasks list popover filters. */
export async function selectOnlyListFilterOption(
  page: Page,
  testId: string,
  option: string,
): Promise<void> {
  const filters = await openTaskListingPanel(page, "filter");
  await filters.getByTestId(testId).click();
  await selectOnlyFilterOption(page, `${testId}-menu`, /^All/.test(option) ? "All" : option);
  await page.keyboard.press("Escape");
  await expect(page.getByTestId(`${testId}-menu`)).toHaveCount(0);
}
