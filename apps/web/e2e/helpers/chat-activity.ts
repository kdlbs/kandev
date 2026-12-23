import { expect, type Locator } from "@playwright/test";

export async function revealTurnRow(chat: Locator, target: Locator, mobile: boolean) {
  await expect(target).toBeAttached({ timeout: 45_000 });
  const row = target.locator("xpath=ancestor-or-self::*[@data-completed-turn-row][1]");
  const id = await row.evaluateAll((rows) => rows[0]?.id);
  if (id) {
    const toggle = chat.locator(`[aria-controls~="${id}"]`);
    if ((await toggle.getAttribute("aria-expanded")) === "false") {
      if (mobile) await toggle.tap();
      else await toggle.click();
    }
  }
  await expect(target).toBeVisible();
}

export async function expandLastActivity(chat: Locator, mobile: boolean) {
  const activity = chat.getByTestId("activity-toggle").last();
  await revealTurnRow(chat, activity, mobile);
  if ((await activity.getAttribute("aria-expanded")) === "true") return;
  if (mobile) await activity.tap();
  else await activity.click();
}
