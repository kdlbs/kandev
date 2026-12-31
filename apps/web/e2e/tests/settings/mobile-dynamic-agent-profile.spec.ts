import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  assertNoDocumentHorizontalOverflow,
  assertPhoneSettingsScrollSurface,
} from "../../helpers/layout-assertions";

async function addCandidate(page: Page, candidateId: string): Promise<void> {
  await page.getByTestId("add-dynamic-candidate").tap();
  const dropdown = page.getByTestId("add-dynamic-candidate-dropdown");
  await expect(dropdown).toBeVisible();
  const option = dropdown.locator(`[data-value="${candidateId}"]`);
  await expect(option).toBeVisible({ timeout: 15_000 });
  await option.tap();
}

test.describe("Mobile dynamic agent profile editor", () => {
  test("creates, edits, reorders and reloads with one scroll owner and safe-area clearance", async ({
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
      const first = await apiClient.createAgentProfile(seed.agentId, "Phone first", {
        model: seed.model,
      });
      const second = await apiClient.createAgentProfile(seed.agentId, "Phone second", {
        model: "mock-smart",
      });
      profileIds.unshift(first.id, second.id);

      const name = `Phone routing ${Date.now().toString(36)}`;
      await testPage.goto("/settings/agents");
      const createProfile = testPage.getByTestId("new-dynamic-profile");
      await expect(createProfile).toBeVisible({ timeout: 15_000 });
      await createProfile.tap();
      await expect(testPage).toHaveURL(/\/settings\/agents\/dynamic\?mode=create$/);
      await expect(testPage.getByTestId("dynamic-profile-name")).toBeVisible({ timeout: 15_000 });
      await testPage.getByTestId("dynamic-profile-name").fill(name);
      await addCandidate(testPage, first.id);

      const createdResponse = waitForHttp(testPage, "POST", /\/api\/v1\/agents\/[^/]+\/profiles$/, {
        predicate: (response) => response.ok(),
      });
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .tap();
      const created = (await (await createdResponse).json()) as { id: string };
      profileIds.unshift(created.id);
      await expect(testPage).toHaveURL(/\/settings\/agents(?:\/dynamic)?$/);

      await testPage.goto(`/settings/agents/dynamic/profiles/${created.id}`);
      const rows = testPage.getByTestId("dynamic-profile-candidates").locator("li");
      await expect(rows).toHaveCount(1);
      await addCandidate(testPage, second.id);
      await expect(rows).toHaveCount(2);

      const moveDown = rows.nth(0).getByRole("button", { name: "Move candidate down" });
      await expect(moveDown).toBeVisible();
      const box = await moveDown.boundingBox();
      expect(box).not.toBeNull();
      expect(Math.min(box!.width, box!.height)).toBeGreaterThanOrEqual(44);
      await moveDown.tap();
      await expect(rows.nth(0)).toContainText("Phone second");

      await assertNoDocumentHorizontalOverflow(testPage, "phone dynamic profile editor");
      await assertPhoneSettingsScrollSurface(testPage, "phone dynamic profile editor");
      const scrollContainer = testPage.getByTestId("settings-scroll-container");
      await scrollContainer.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await expect
        .poll(async () => scrollContainer.evaluate((element) => element.scrollTop))
        .toBeGreaterThan(0);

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
        .tap();
      expect((await saved).ok()).toBe(true);
      await testPage.reload();
      await expect(rows.nth(0)).toContainText("Phone second");
      await expect(testPage.getByTestId("dynamic-profile-name")).toHaveValue(editedName);
      await assertNoDocumentHorizontalOverflow(testPage, "phone dynamic profile reload");
      await assertPhoneSettingsScrollSurface(testPage, "phone dynamic profile reload");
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
