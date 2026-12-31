import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";

async function addCandidate(
  page: Page,
  candidateId: string,
  activation: "click" | "tap",
): Promise<void> {
  const picker = page.getByTestId("add-dynamic-candidate");
  await picker[activation]();
  const dropdown = page.getByTestId("add-dynamic-candidate-dropdown");
  await expect(dropdown).toBeVisible();
  const option = dropdown.locator(`[data-value="${candidateId}"]`);
  await expect(option).toBeVisible({ timeout: 15_000 });
  await option[activation]();
}

test.describe("Dynamic agent profile editor", () => {
  test("creates, edits, reorders and reloads a dynamic profile", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    const profileIds: string[] = [];
    try {
      const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
      const first = await apiClient.createAgentProfile(seed.agentId, "Candidate first", {
        model: seed.model,
      });
      const second = await apiClient.createAgentProfile(seed.agentId, "Candidate second", {
        model: "mock-smart",
      });
      profileIds.unshift(first.id, second.id);

      const name = `Editable routing ${Date.now().toString(36)}`;
      await testPage.goto("/settings/agents");
      const createProfile = testPage.getByTestId("new-dynamic-profile");
      await expect(createProfile).toBeVisible({ timeout: 15_000 });
      await createProfile.click();
      await expect(testPage).toHaveURL(/\/settings\/agents\/dynamic\?mode=create$/);
      await expect(testPage.getByTestId("dynamic-profile-name")).toBeVisible({ timeout: 15_000 });
      await testPage.getByTestId("dynamic-profile-name").fill(name);
      await addCandidate(testPage, first.id, "click");

      const createdResponse = waitForHttp(testPage, "POST", /\/api\/v1\/agents\/[^/]+\/profiles$/, {
        predicate: (response) => response.ok(),
      });
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      const created = (await (await createdResponse).json()) as { id: string };
      profileIds.unshift(created.id);
      await expect(testPage).toHaveURL(/\/settings\/agents(?:\/dynamic)?$/);

      await testPage.goto(`/settings/agents/dynamic/profiles/${created.id}`);
      const rows = testPage.getByTestId("dynamic-profile-candidates").locator("li");
      await expect(rows).toHaveCount(1);
      await addCandidate(testPage, second.id, "click");
      await expect(rows).toHaveCount(2);
      await expect(rows.nth(0)).toContainText("Candidate first");
      await rows.nth(0).getByRole("button", { name: "Move candidate down" }).click();
      await expect(rows.nth(0)).toContainText("Candidate second");

      const editedName = `${name} edited`;
      await testPage.getByTestId("dynamic-profile-name").fill(editedName);
      const saved = testPage.waitForResponse(
        (response) =>
          response.request().method() === "PATCH" &&
          new URL(response.url()).pathname === `/api/v1/agent-profiles/${created.id}`,
      );
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      expect((await saved).ok()).toBe(true);
      await testPage.reload();
      await expect(testPage.getByTestId("dynamic-profile-name")).toHaveValue(editedName);
      await expect(rows.nth(0)).toContainText("Candidate second");
      const stored = await apiClient.getAgentProfile(created.id);
      expect(stored.name).toBe(editedName);
      expect(stored.dynamic?.candidates.map((candidate) => candidate.executionProfileId)).toEqual([
        second.id,
        first.id,
      ]);
    } finally {
      for (const id of profileIds)
        await apiClient.deleteAgentProfile(id, true).catch(() => undefined);
      await releaseFeature();
    }
  });
});
