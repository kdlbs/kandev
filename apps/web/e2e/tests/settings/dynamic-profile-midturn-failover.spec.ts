import { test, expect } from "../../fixtures/test-base";

test.describe("Dynamic profile mid-turn provider failover setting", () => {
  test("defaults off and saves the profile opt-in", async ({ testPage, backend, apiClient }) => {
    test.setTimeout(90_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    const created: string[] = [];
    try {
      const { agents } = await apiClient.listAgents();
      const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
      const candidate = await apiClient.createAgentProfile(agent.id, "Failover candidate", {
        model: agent.profiles[0].model,
      });
      created.push(candidate.id);
      const dynamic = await apiClient.createDynamicAgentProfile("Failover selector", [
        {
          executionProfileId: candidate.id,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ]);
      created.unshift(dynamic.id);
      expect(dynamic.dynamic?.midTurnFailoverEnabled).toBe(false);

      await testPage.goto(`/settings/agents/dynamic/profiles/${dynamic.id}`);
      const toggle = testPage.getByTestId("dynamic-profile-midturn-failover-switch");
      await expect(toggle).toBeVisible({ timeout: 15_000 });
      await expect(toggle).toHaveAttribute("aria-checked", "false");

      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-checked", "true");
      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      await expect(floatingSave).not.toBeVisible();
      expect((await apiClient.getAgentProfile(dynamic.id)).dynamic?.midTurnFailoverEnabled).toBe(
        true,
      );

      await testPage.reload();
      await expect(testPage.getByTestId("dynamic-profile-midturn-failover-switch")).toHaveAttribute(
        "aria-checked",
        "true",
        { timeout: 15_000 },
      );
    } finally {
      for (const profileId of created) {
        await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
      }
      await releaseFeature();
    }
  });
});
