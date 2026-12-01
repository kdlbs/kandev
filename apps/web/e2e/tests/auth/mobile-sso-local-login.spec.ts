import { devices, test } from "@playwright/test";
import { proveLocalLoginPolicy } from "./sso-local-login-helpers";

test("restricts password sign-in and preserves a blocked invite on phone", async ({ browser }) => {
  await proveLocalLoginPolicy(browser, devices["Pixel 5"]);
});
