import { expect, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

export type TaskRepositoryPickerOptions = {
  mobile?: boolean;
  provider?: string;
};

/** Opens the shared task repository picker in the current responsive layout. */
export async function openTaskRepositoryPicker(
  page: Page,
  { mobile = false, provider }: TaskRepositoryPickerOptions = {},
): Promise<void> {
  if (mobile) {
    const sheet = page.getByTestId("mobile-repository-sheet-content");
    const openSheet = page.locator('[data-slot="drawer-content"][data-state="open"]').filter({
      has: sheet,
    });
    if (!(await openSheet.isVisible())) {
      await expect(sheet).toBeHidden();
      const manager = page.getByTestId("mobile-repository-manager");
      await expect(manager).toBeVisible({ timeout: 15_000 });
      await manager.tap();
    }
    await waitForFiniteAnimations(openSheet);
    const add = sheet.getByTestId("mobile-repository-add");
    if (await add.isVisible()) {
      await add.tap();
    }
  } else {
    await page.getByTestId("add-repository").click();
  }

  await expect(page.getByTestId("workspace-source-menu-repository")).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(page.getByTestId("task-repository-picker")).toBeVisible();
  if (provider) {
    await page
      .getByTestId("task-repository-source-filter")
      .selectOption(provider, { timeout: 15_000 });
  }
}

/** Selects a repository from the active source in the shared picker. */
export async function selectTaskRepository(
  page: Page,
  fullName: string,
  options: TaskRepositoryPickerOptions = {},
): Promise<void> {
  await openTaskRepositoryPicker(page, options);
  const option = page.getByTestId("task-repository-remote-option").filter({ hasText: fullName });
  await expect(option).toBeVisible({ timeout: 15_000 });
  if (options.mobile) await option.first().tap();
  else await option.first().click();
}

/** Adds a pasted repository URL through the shared picker. */
export async function pasteTaskRepositoryURL(
  page: Page,
  url: string,
  options: TaskRepositoryPickerOptions = {},
): Promise<void> {
  await openTaskRepositoryPicker(page, options);
  const input = page.getByTestId("task-repository-picker-input");
  await expect(input).toBeVisible();
  await input.fill(url);
  await input.press("Enter");
}
