import { devices, test } from "@playwright/test";
import { proveFirstAdminSSOSetup } from "./sso-setup-helpers";

test("completes staged first-admin SSO and recovers missing delivery on desktop", async ({
  browser,
}) => {
  await proveFirstAdminSSOSetup(browser, devices["Desktop Chrome"]);
});
