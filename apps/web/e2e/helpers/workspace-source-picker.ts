import { expect, type Locator, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

export type WorkspaceSourcePickerOptions = { mobile?: boolean };

/** Verifies that a repository picker surface escapes overflow-clipping ancestors. */
export async function assertRepositoryPickerSurfaceUnclipped(
  page: Page,
  popover: Locator,
): Promise<void> {
  await expect(popover).toBeVisible();
  await waitForFiniteAnimations(page.locator("html"));
  const layout = await popover.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const clippedBy: string[] = [];
    for (let ancestor = element.parentElement; ancestor; ancestor = ancestor.parentElement) {
      const style = window.getComputedStyle(ancestor);
      const clipsX = style.overflowX !== "visible";
      const clipsY = style.overflowY !== "visible";
      if (!clipsX && !clipsY) continue;
      const bounds = ancestor.getBoundingClientRect();
      const left = bounds.left + ancestor.clientLeft;
      const top = bounds.top + ancestor.clientTop;
      const right = left + ancestor.clientWidth;
      const bottom = top + ancestor.clientHeight;
      if (
        (clipsX && (rect.left < left || rect.right > right)) ||
        (clipsY && (rect.top < top || rect.bottom > bottom))
      ) {
        clippedBy.push(
          ancestor.dataset.testid || ancestor.className.toString() || ancestor.tagName,
        );
      }
    }
    return { x: rect.x, y: rect.y, right: rect.right, bottom: rect.bottom, clippedBy };
  });
  const viewport = await page.evaluate(() => ({ width: innerWidth, height: innerHeight }));
  expect(layout.clippedBy, `popover clipped by ${layout.clippedBy.join(", ")}`).toEqual([]);
  expect(layout.x).toBeGreaterThanOrEqual(0);
  expect(layout.y).toBeGreaterThanOrEqual(0);
  expect(layout.right).toBeLessThanOrEqual(viewport.width);
  expect(layout.bottom).toBeLessThanOrEqual(viewport.height);
}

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
