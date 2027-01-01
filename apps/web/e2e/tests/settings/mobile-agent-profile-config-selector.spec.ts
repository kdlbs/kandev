import { test, expect } from "../../fixtures/test-base";
import { dwell, injectLatency } from "../../helpers/causal-waits";

test.describe("Mobile agent profile config selector", () => {
  test("changes a dynamic profile config option", async ({ testPage, apiClient, backend }) => {
    test.setTimeout(60_000);

    await expect
      .poll(
        async () => {
          const resp = await testPage.request.get(`${backend.baseUrl}/api/v1/agents/available`);
          if (!resp.ok()) return false;
          const data = (await resp.json()) as {
            agents?: {
              name: string;
              model_config?: { config_options?: { id: string }[] };
            }[];
          };
          const mock = data.agents?.find((a) => a.name === "mock-agent");
          return Boolean(
            mock?.model_config?.config_options?.some((option) => option.id === "effort"),
          );
        },
        { timeout: 20_000, intervals: [250, 500, 1000] },
      )
      .toBe(true);

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile Config Option Profile", {
      model: "mock-fast",
      config_options: { effort: "medium" },
    });

    try {
      let resolveRequestCount = 0;
      await testPage.route("**/api/v1/agent-models/mock-agent/resolve", async (route) => {
        resolveRequestCount += 1;
        const request = route.request().postDataJSON() as { model?: string };
        if (request.model === "mock-smart") {
          await injectLatency(
            750,
            "keeps the mobile profile model-option loading state visible during resolution",
          );
        }
        await route.fallback();
      });
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
      const selector = testPage.getByTestId("model-config-trigger");
      await expect(selector).toBeVisible({ timeout: 15_000 });
      const selectorBox = await selector.boundingBox();
      expect(selectorBox?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expect(testPage.getByTestId("model-config-resolution-loading")).toBeHidden({
        timeout: 15_000,
      });
      await expect(testPage.getByTestId("profile-refresh-capabilities")).toBeEnabled({
        timeout: 15_000,
      });
      await dwell(
        testPage,
        500,
        "negative-assertion",
        "initial mobile profile resolve must settle",
      );
      const initialResolveCount = resolveRequestCount;
      await selector.tap();
      await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
      await expect(testPage.getByTestId("model-config-options-loading")).toBeVisible();
      await expect(selector).toHaveAttribute("aria-busy", "true");
      await expect(selector).toHaveAttribute("data-loading", "true");
      const inlineLoading = selector.getByTestId("model-config-resolution-loading");
      await expect(inlineLoading).toBeVisible();
      await expect(inlineLoading.locator("svg.tabler-icon-loader")).toBeVisible();
      await expect(inlineLoading.getByText("Loading options…", { exact: true })).toBeHidden();
      const selectedModelRow = testPage.getByTestId("model-config-selected-row");
      await expect(selectedModelRow.locator("svg.tabler-icon-loader")).toBeVisible();
      await expect(selectedModelRow.locator("svg.tabler-icon-check.absolute")).toHaveCount(0);
      await expect(testPage.getByTestId("config-option-trigger-effort")).toHaveCount(0);
      await expect(selector).toHaveAttribute("aria-expanded", "true");
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
      await expect(testPage.getByTestId("model-config-resolution-loading")).toBeHidden({
        timeout: 15_000,
      });
      expect(await selector.getAttribute("aria-busy")).toBeNull();
      expect(await selector.getAttribute("data-loading")).toBeNull();
      await expect(testPage.getByTestId("model-config-options-loading")).toHaveCount(0);
      await expect(selectedModelRow.locator("svg.tabler-icon-loader")).toHaveCount(0);
      await expect(selectedModelRow.locator("svg.tabler-icon-check.absolute")).toBeVisible();
      await expect(selector).toContainText("Mock Smart", { timeout: 10_000 });
      await dwell(testPage, 500, "negative-assertion", "mobile model switch resolve must settle");
      const smartResolveCount = resolveRequestCount;
      expect(smartResolveCount).toBeGreaterThan(initialResolveCount);

      // Cached returns must not issue another resolve request.
      await testPage.getByRole("option", { name: /Mock Fast/ }).tap();
      await expect(selector).toContainText("Mock Fast", { timeout: 10_000 });
      await expect(testPage.getByTestId("model-config-resolution-loading")).toBeHidden();
      await dwell(testPage, 500, "negative-assertion", "cached Fast return must not probe again");
      expect(resolveRequestCount).toBe(smartResolveCount);
      await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
      await expect(selector).toContainText("Mock Smart", { timeout: 10_000 });
      await expect(testPage.getByTestId("model-config-resolution-loading")).toBeHidden();
      await dwell(testPage, 500, "negative-assertion", "cached Smart return must not probe again");
      expect(resolveRequestCount).toBe(smartResolveCount);

      const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
      await expect(effortTrigger).toBeVisible();
      await effortTrigger.tap();
      await expect(testPage.getByRole("button", { name: "Max", exact: true })).toBeVisible({
        timeout: 10_000,
      });
      await testPage.getByRole("button", { name: "Max", exact: true }).tap();
      await expect(selector).toHaveText("Mock Smart / Max");
      await dwell(testPage, 500, "negative-assertion", "mobile option edits must not probe again");
      expect(resolveRequestCount).toBe(smartResolveCount);
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });

  test("sets and saves a command prefix on the agent profile page", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(90_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile Command Prefix Profile", {
      model: "mock-fast",
    });

    try {
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

      const prefixInput = testPage.getByTestId("command-prefix-input");
      const advancedTrigger = testPage.getByTestId("profile-advanced-options-trigger");
      await expect(advancedTrigger).toBeVisible({ timeout: 15_000 });
      await expect(prefixInput).toBeHidden();
      await advancedTrigger.tap();
      await expect(prefixInput).toBeVisible({ timeout: 15_000 });
      await prefixInput.fill("greywall --");

      const saveButton = testPage.getByRole("button", { name: /^Save( changes)?$/i }).first();
      await expect(saveButton).toBeEnabled({ timeout: 10_000 });
      await saveButton.click();
      await expect(testPage.getByText(/unsaved changes/i)).toBeHidden({ timeout: 15_000 });

      // Reload — the saved prefix must still be there.
      await testPage.reload();
      const prefixInputAfterReload = testPage.getByTestId("command-prefix-input");
      await expect(testPage.getByTestId("profile-advanced-options-trigger")).toBeVisible({
        timeout: 15_000,
      });
      await expect(prefixInputAfterReload).toBeHidden();
      await testPage.getByTestId("profile-advanced-options-trigger").tap();
      await expect(prefixInputAfterReload).toHaveValue("greywall --", {
        timeout: 15_000,
      });

      // API-path verification confirms the normalized persisted value.
      const stored = await apiClient.getAgentProfile(profile.id);
      expect(stored.commandPrefix).toBe("greywall --");

      // Clearing a previously-saved prefix must persist an empty value.
      await prefixInputAfterReload.fill("");
      const saveButtonAfterClear = testPage
        .getByRole("button", { name: /^Save( changes)?$/i })
        .first();
      await expect(saveButtonAfterClear).toBeEnabled({ timeout: 10_000 });
      await saveButtonAfterClear.click();
      await expect(testPage.getByText(/unsaved changes/i)).toBeHidden({ timeout: 15_000 });

      await testPage.reload();
      const prefixInputAfterClear = testPage.getByTestId("command-prefix-input");
      await expect(testPage.getByTestId("profile-advanced-options-trigger")).toBeVisible({
        timeout: 15_000,
      });
      await testPage.getByTestId("profile-advanced-options-trigger").tap();
      await expect(prefixInputAfterClear).toHaveValue("", {
        timeout: 15_000,
      });
      const storedAfterClear = await apiClient.getAgentProfile(profile.id);
      expect(storedAfterClear.commandPrefix).toBeUndefined();
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });
});
