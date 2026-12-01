import { devices } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { proveStaleCallbackKeepsSession } from "./sso-outcome-helpers";

test("a retired SSO callback shows feedback without replacing the phone session", async ({
  browser,
  backend,
}) => {
  await proveStaleCallbackKeepsSession(browser, backend, devices["Pixel 5"]);
});
