import { expect, type Locator } from "@playwright/test";

export async function tabTo(target: Locator, key: "Tab" | "Shift+Tab" = "Tab") {
  for (let count = 0; count < 60; count++) {
    if (await target.evaluate((element) => element === document.activeElement)) return;
    await target.page().keyboard.press(key);
  }
  await expect(target).toBeFocused();
}
