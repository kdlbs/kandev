import { expect, type Locator, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

export type WorkspaceSourcePickerOptions = { mobile?: boolean };

async function activate(locator: Locator, mobile: boolean): Promise<void> {
  if (mobile) {
    await waitForFiniteAnimations(locator);
    await locator.dispatchEvent("click");
  } else await locator.click();
}

/** Opens the shared repository picker from the "Add workspace sources" surface. */
export async function openWorkspaceSourceRepositoryPicker(
  page: Page,
  surface: Locator,
  { mobile = false }: WorkspaceSourcePickerOptions = {},
): Promise<Locator> {
  const trigger = surface.getByTestId("add-repository");
  if (mobile) await trigger.tap();
  else await trigger.click();
  const picker = page.getByTestId("task-repository-picker");
  await expect(picker).toBeVisible();
  return picker;
}

/** Adds a saved or discovered local repository by name through the picker's Local tab. */
export async function addWorkspaceSourceLocalRepository(
  page: Page,
  surface: Locator,
  name: string,
  options: WorkspaceSourcePickerOptions = {},
): Promise<void> {
  const picker = await openWorkspaceSourceRepositoryPicker(page, surface, options);
  const option = picker.getByTestId("task-repository-local-option").filter({ hasText: name });
  await expect(option.first()).toBeVisible({ timeout: 15_000 });
  await activate(option.first(), options.mobile ?? false);
  await expect(picker).toBeHidden();
}

/** Adds a pasted remote repository URL through the picker. */
export async function pasteWorkspaceSourceRepositoryURL(
  page: Page,
  surface: Locator,
  url: string,
  options: WorkspaceSourcePickerOptions = {},
): Promise<void> {
  const picker = await openWorkspaceSourceRepositoryPicker(page, surface, options);
  const input = picker.getByTestId("task-repository-picker-input");
  await input.fill(url);
  await input.press("Enter");
  await expect(picker).toBeHidden();
}
