import { devices } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { proveBoundSSOBoot, proveHeldSSODelivery } from "./sso-bound-browser-helpers";
import { proveStaleCallbackKeepsSession } from "./sso-outcome-helpers";

test("a retired SSO callback shows feedback without replacing the desktop session", async ({
  browser,
  backend,
}) => {
  await proveStaleCallbackKeepsSession(browser, backend, devices["Desktop Chrome"]);
});

test("isolates bound SSO sessions on two HTTPS ports before protected desktop boot", async ({
  browser,
}) => {
  await proveBoundSSOBoot(browser, devices["Desktop Chrome"], true);
});

test("a held SSO cookie arrives after server expiry without being adopted on desktop", async ({
  browser,
}) => {
  await proveHeldSSODelivery(browser, devices["Desktop Chrome"]);
});
