import type { Locator } from "@playwright/test";
import type { ListAgentDiscoveryResponse } from "@/lib/types/http";
import { test as base, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";

export { expect };

export const test = base.extend<{ dynamicAgentWithMissingCli: void }>({
  dynamicAgentWithMissingCli: [
    async ({ testPage, backend, apiClient, seedData }, use) => {
      const releaseFeature = await backend.useEnv({
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
      });
      try {
        const profile = await apiClient.createDynamicAgentProfile("Menu badge route", [
          {
            executionProfileId: seedData.agentProfileId,
            enabled: true,
            unclassifiedEnabled: false,
            consecutiveFailureThreshold: 0,
          },
        ]);
        try {
          watchWs(testPage);
          await testPage.route("**/api/v1/agents/discovery", async (route) => {
            const response = await route.fetch();
            if (!response.ok()) {
              await route.fulfill({ response });
              return;
            }
            const body: ListAgentDiscoveryResponse = await response.json();
            const agents = body.agents.map((agent) => ({ ...agent, available: false }));
            await route.fulfill({ response, json: { ...body, agents } });
          });
          await use();
        } finally {
          await apiClient.deleteAgentProfile(profile.id, true);
        }
      } finally {
        await releaseFeature();
      }
    },
    { auto: true, timeout: 60_000 },
  ],
});

export async function expectOnlyCliInstallBadge(menu: Locator): Promise<void> {
  await expect(menu.getByRole("button", { name: "Mock Not installed", exact: true })).toBeVisible();
  const dynamicRow = menu.getByRole("button", { name: /^Dynamic\b/ });
  await expect(dynamicRow).toBeVisible();
  await expect(dynamicRow).not.toContainText("Not installed");
}
