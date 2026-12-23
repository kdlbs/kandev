import { test, expect } from "../../fixtures/test-base";
import { SETTINGS_TAKEOVER_TESTID, setSettingsMenuMode } from "../../helpers/settings-menu";

// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33
test("does not call the Dynamic agent uninstalled in the settings menu", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  const releaseFeature = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true" });
  let profileId: string | undefined;

  try {
    const profile = await apiClient.createDynamicAgentProfile("Menu badge route", [
      {
        executionProfileId: seedData.agentProfileId,
        enabled: true,
        unclassifiedEnabled: false,
        consecutiveFailureThreshold: 0,
      },
    ]);
    profileId = profile.id;

    await setSettingsMenuMode(testPage, "accordion");
    // Report every CLI as undetected, so the concrete agent proves the badge has rendered.
    await testPage.route("**/api/v1/agents/discovery", async (route) => {
      const response = await route.fetch();
      const body = (await response.json()) as { agents: Array<{ available: boolean }> };
      const agents = body.agents.map((agent) => ({ ...agent, available: false }));
      await route.fulfill({ response, json: { ...body, agents } });
    });
    await testPage.goto("/settings/agents");

    const menu = testPage.getByTestId(SETTINGS_TAKEOVER_TESTID);
    await expect(menu.getByRole("button", { name: "Mock Not installed" })).toBeVisible({
      timeout: 15_000,
    });
    const dynamicRow = menu.getByRole("button", { name: /^Dynamic/ });
    await expect(dynamicRow).toBeVisible();
    await expect(dynamicRow).not.toContainText("Not installed");
    await prCapture.screenshot("settings-menu-dynamic-agent", {
      caption: "Dynamic is listed in the settings menu without a Not installed badge",
    });
  } finally {
    if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    await releaseFeature();
  }
});
