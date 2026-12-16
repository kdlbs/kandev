import { expect, type Page } from "@playwright/test";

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
