import { devices } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { proveBoundSSOBoot } from "./sso-bound-browser-helpers";
import { proveStaleCallbackKeepsSession } from "./sso-outcome-helpers";

test("a retired SSO callback shows feedback without replacing the phone session", async ({
  browser,
  backend,
}) => {
  await proveStaleCallbackKeepsSession(browser, backend, devices["Pixel 5"]);
});

test("blocks protected phone boot when the saved SSO binding no longer matches", async ({
  browser,
}) => {
  await proveBoundSSOBoot(browser, devices["Pixel 5"], false);
});
