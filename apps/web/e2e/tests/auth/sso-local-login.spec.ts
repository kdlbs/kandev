import { test } from "@playwright/test";
import { proveLocalLoginPolicy } from "./sso-local-login-helpers";

test("restricts password sign-in and preserves a blocked invite on desktop", async ({
  browser,
}) => {
  await proveLocalLoginPolicy(browser, {});
});
