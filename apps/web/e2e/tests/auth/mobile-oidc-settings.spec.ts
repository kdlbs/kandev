import { test } from "../../fixtures/test-base";
import { runOidcSettingsBrowserJourney } from "../../helpers/oidc-settings-browser-fixture";

test("@sso06-settings OpenID Connect installation and coverage screens", async ({
  testPage,
}, testInfo) => {
  test.setTimeout(180_000);
  await runOidcSettingsBrowserJourney(testPage, testInfo);
});
