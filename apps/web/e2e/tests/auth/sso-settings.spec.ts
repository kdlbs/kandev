import { devices, test } from "@playwright/test";
import { proveSsoSettings } from "./sso-bound-browser-helpers";

test("approves and explicitly replaces provider pins on desktop", async ({ browser }) => {
  await proveSsoSettings(browser, devices["Desktop Chrome"]);
});
