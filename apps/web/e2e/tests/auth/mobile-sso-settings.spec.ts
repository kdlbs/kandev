import { devices, test } from "@playwright/test";
import { proveSsoSettings } from "./sso-bound-browser-helpers";

test("approves and explicitly replaces provider pins on a phone", async ({ browser }) => {
  await proveSsoSettings(browser, devices["Pixel 5"]);
});
