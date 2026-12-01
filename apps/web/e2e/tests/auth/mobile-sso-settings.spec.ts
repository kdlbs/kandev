import { devices, test } from "@playwright/test";
import { proveNativePluginSettings, proveSsoSettings } from "./sso-bound-browser-helpers";

test("approves and explicitly replaces provider pins on a phone", async ({ browser }) => {
  await proveSsoSettings(browser, devices["Pixel 5"]);
});

test("reviews quarantined native packages and sources on a phone", async ({ browser }) => {
  await proveNativePluginSettings(browser, devices["Pixel 5"]);
});
