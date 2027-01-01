import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

type RetryFields = {
  failed_route_auto_retry_enabled?: boolean;
  failed_route_auto_retry_max?: number;
};

async function backendSupportsRetry(apiClient: ApiClient, profileId: string): Promise<boolean> {
  const response = await apiClient.rawRequest("GET", "/api/v1/agents");
  expect(response.ok).toBe(true);
  const { agents } = (await response.json()) as {
    agents: { profiles: { id: string; dynamic?: RetryFields }[] }[];
  };
  const dynamic = agents
    .flatMap((agent) => agent.profiles)
    .find(({ id }) => id === profileId)?.dynamic;
  expect(dynamic).toBeDefined();
  // The client normalizer supplies defaults even when the backend omits both fields.
  if (
    dynamic?.failed_route_auto_retry_enabled === undefined &&
    dynamic?.failed_route_auto_retry_max === undefined
  ) {
    return false;
  }
  expect(dynamic).toMatchObject({
    failed_route_auto_retry_enabled: false,
    failed_route_auto_retry_max: 1,
  });
  return true;
}

test.describe("Dynamic profile automatic failed-route retry setting", () => {
  test("submits valid retry settings and reloads the backend profile", async ({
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
      const supportsRetry = await backendSupportsRetry(apiClient, dynamic.id);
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
      const floatingSave = testPage.getByTestId("settings-floating-save");
      const save = floatingSave.getByRole("button", { name: "Save changes", exact: true });
      await limit.fill("4");
      await expect(
        testPage.getByTestId("dynamic-profile-failed-route-auto-retry-max-error"),
      ).toBeVisible();
      await expect(save).toBeDisabled();
      await limit.fill("2");
      const [response] = await Promise.all([
        testPage.waitForResponse(
          (response) =>
            response.request().method() === "PATCH" &&
            new URL(response.url()).pathname === `/api/v1/agent-profiles/${dynamic.id}`,
        ),
        save.click(),
      ]);
      expect(response.request().postDataJSON()).toMatchObject({
        dynamic: {
          failed_route_auto_retry_enabled: true,
          failed_route_auto_retry_max: 2,
          midturn_failover_enabled: false,
        },
      });
      expect(response.ok(), await response.text()).toBe(true);
      await expect(floatingSave).not.toBeVisible();
      // Older backends accept the profile update but omit the retry fields.
      const expectedLimit = supportsRetry ? 2 : 1;
      const saved = (await apiClient.getAgentProfile(dynamic.id)).dynamic;
      expect(saved?.failedRouteAutoRetryEnabled).toBe(supportsRetry);
      expect(saved?.failedRouteAutoRetryMax).toBe(expectedLimit);
      expect(saved?.midTurnFailoverEnabled).toBe(false);

      await testPage.reload();
      await expect(
        testPage.getByTestId("dynamic-profile-failed-route-auto-retry-switch"),
      ).toHaveAttribute("aria-checked", String(supportsRetry), { timeout: 15_000 });
      await expect(testPage.getByTestId("dynamic-profile-failed-route-auto-retry-max")).toHaveValue(
        String(expectedLimit),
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
