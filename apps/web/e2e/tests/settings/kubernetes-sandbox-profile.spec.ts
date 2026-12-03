import { backendFixture as test } from "../../fixtures/backend";
import { verifySandboxProfile } from "./kubernetes-sandbox-profile-scenario";

test("configures a Sandbox profile and distinguishes paused compute from missing compute", async ({
  browser,
  backend,
}) => {
  await verifySandboxProfile(browser, backend, false);
});
