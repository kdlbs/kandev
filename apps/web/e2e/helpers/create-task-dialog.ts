import { expect, type Locator, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

export async function openCreateTaskDialog(page: Page) {
  // The sidebar keeps a hidden new-task copy when its visible slot is unavailable.
  const button = page.getByTestId("create-task-button").filter({ visible: true }).first();
  const expand = page.getByTestId("sidebar-navigation-expand");
  await expect
    .poll(
      async () => {
        const receivesPointer = await button.evaluate((element) => {
          const bounds = element.getBoundingClientRect();
          const target = document.elementFromPoint(
            bounds.x + bounds.width / 2,
            bounds.y + bounds.height / 2,
          );
          return target !== null && element.contains(target);
        });
        if (receivesPointer) return true;
        if (
          (await expand.isVisible()) &&
          (await expand.getAttribute("aria-expanded")) === "false"
        ) {
          await expand.click();
        }
        return false;
      },
      {
        timeout: 10_000,
        message: "create-task button must receive pointer after expanding navigation",
      },
    )
    .toBe(true);
  await button.click();
}

export async function submitTaskWithoutAgent(page: Page) {
  const options = page.getByTestId("create-task-dialog").getByTestId("submit-start-agent-chevron");
  await expect(options).toBeVisible();
  await expect(options).toBeEnabled();
  await options.press("Enter");
  const create = page.getByTestId("submit-create-without-agent");
  await expect(create).toBeVisible();
  await expect(create).toBeEnabled();
  await create.press("Enter");
}

export async function phoneTaskCreationAction(
  dialog: Locator,
  mode: "create-only" | "plan" = "create-only",
  action: "tap" | "click" = "tap",
) {
  const directButton = dialog.getByTestId(
    mode === "plan" ? "mobile-plan-mode" : "mobile-create-without-agent",
  );
  if (await directButton.isVisible()) return directButton;
  await dialog.getByTestId("submit-start-agent-chevron")[action]();
  const menu = dialog.getByRole("menu");
  await expect(menu).toBeVisible();
  await waitForFiniteAnimations(menu);
  return menu.getByTestId(mode === "plan" ? "submit-plan-mode" : "submit-create-without-agent");
}

export async function openPhoneTaskCreationOptions(page: Page) {
  const form = page.getByTestId("create-task-dialog");
  await form.getByRole("button", { name: "Options", exact: true }).tap();
  const options = page.getByTestId("task-create-mobile-options");
  await expect(options).toBeVisible();
  await waitForFiniteAnimations(options);
  return options;
}

export async function closePhoneTaskCreationOptions(options: Locator) {
  await options.getByRole("button", { name: "Done", exact: true }).tap();
  await expect(options).toBeHidden();
}
