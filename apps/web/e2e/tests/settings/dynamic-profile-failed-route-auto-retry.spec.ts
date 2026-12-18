import { test, expect } from "../../fixtures/test-base";

test.describe("Dynamic profile automatic failed-route retry setting", () => {
  test("defaults off and saves the opt-in and its limit", async ({
    testPage,
    backend,
    apiClient,
  }) => {
    test.setTimeout(90_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    const created: string[] = [];
    try {
      const { agents } = await apiClient.listAgents();
      const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
      const candidate = await apiClient.createAgentProfile(agent.id, "Retry candidate", {
        model: agent.profiles[0].model,
      });
      created.push(candidate.id);
      const dynamic = await apiClient.createDynamicAgentProfile("Retry selector", [
        {
          executionProfileId: candidate.id,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ]);
      created.unshift(dynamic.id);
      expect(dynamic.dynamic?.failedRouteAutoRetryEnabled).toBe(false);
      expect(dynamic.dynamic?.failedRouteAutoRetryMax).toBe(1);

      await testPage.goto(`/settings/agents/dynamic/profiles/${dynamic.id}`);
      const toggle = testPage.getByTestId("dynamic-profile-failed-route-auto-retry-switch");
      const limit = testPage.getByTestId("dynamic-profile-failed-route-auto-retry-max");
      await expect(toggle).toBeVisible({ timeout: 15_000 });
      await expect(toggle).toHaveAttribute("aria-checked", "false");
      await expect(limit).toBeDisabled();

      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-checked", "true");
      await limit.fill("4");
      await expect(
        testPage.getByTestId("dynamic-profile-failed-route-auto-retry-max-error"),
      ).toBeVisible();
      await limit.fill("2");
      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      await expect(floatingSave).not.toBeVisible();
      const saved = (await apiClient.getAgentProfile(dynamic.id)).dynamic;
      expect(saved?.failedRouteAutoRetryEnabled).toBe(true);
      expect(saved?.failedRouteAutoRetryMax).toBe(2);
      expect(saved?.midTurnFailoverEnabled).toBe(false);

      await testPage.reload();
      await expect(
        testPage.getByTestId("dynamic-profile-failed-route-auto-retry-switch"),
      ).toHaveAttribute("aria-checked", "true", { timeout: 15_000 });
      await expect(testPage.getByTestId("dynamic-profile-failed-route-auto-retry-max")).toHaveValue(
        "2",
      );
      await expect(testPage.getByTestId("dynamic-profile-midturn-failover-switch")).toHaveAttribute(
        "aria-checked",
        "false",
      );
    } finally {
      for (const profileId of created) {
        await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
      }
      await releaseFeature();
    }
  });
});
