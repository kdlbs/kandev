import { devices, test } from "@playwright/test";
import { proveNativePluginSettings, proveSsoSettings } from "./sso-bound-browser-helpers";

test("approves and explicitly replaces provider pins on desktop", async ({ browser }) => {
  await proveSsoSettings(browser, devices["Desktop Chrome"]);
});

test("reviews quarantined native packages and sources on desktop", async ({ browser }) => {
  await proveNativePluginSettings(browser, devices["Desktop Chrome"]);
});
