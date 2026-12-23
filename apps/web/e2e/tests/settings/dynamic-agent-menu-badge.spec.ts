import { waitForHttp } from "../../helpers/causal-waits";
import { SETTINGS_TAKEOVER_TESTID, setSettingsMenuMode } from "../../helpers/settings-menu";
import { expectOnlyCliInstallBadge, test, expect } from "./dynamic-agent-menu-badge-fixture";

// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33
test("does not call the Dynamic agent uninstalled in the settings menu", async ({
  testPage,
  prCapture,
}) => {
  await setSettingsMenuMode(testPage, "accordion");

  const [discovery] = await Promise.all([
    waitForHttp(testPage, "GET", /\/api\/v1\/agents\/discovery$/),
    testPage.goto("/settings/agents"),
  ]);
  expect(discovery.ok()).toBe(true);

  await expectOnlyCliInstallBadge(testPage.getByTestId(SETTINGS_TAKEOVER_TESTID));
  await prCapture.screenshot("settings-menu-dynamic-agent", {
    caption: "Dynamic is listed in the settings menu without a Not installed badge",
  });
});
