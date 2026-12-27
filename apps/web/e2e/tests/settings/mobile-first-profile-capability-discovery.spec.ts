import { test, expect } from "../../fixtures/test-base";
import {
  chooseAdvertisedModel,
  cleanupFirstProfile,
  enableAmpMockProvider,
  expectAmpAvailableWithoutSavedRow,
  expectAmpBaselineAbsent,
  expectFirstDraftRequestEvidence,
  expectPersistedFirstProfile,
  expectReadyDiscovery,
  observeProfileDiscoveryRequests,
  openFirstProfileDraft,
  removeBootstrappedAmpProfile,
} from "../../helpers/first-profile-capability-discovery";

/**
 * Phone parity for issue #5023: the same first-profile flow through one column,
 * touch-sized refresh/save targets, and no horizontal document overflow.
 */
test.describe("Mobile first profile capability discovery", () => {
  test("creates the first profile from a phone without a persisted parent", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    test.setTimeout(180_000);
    const requests = observeProfileDiscoveryRequests(testPage);

    await expectAmpBaselineAbsent(apiClient);
    await enableAmpMockProvider(backend);
    try {
      await removeBootstrappedAmpProfile(apiClient);
      await expectAmpAvailableWithoutSavedRow(apiClient);

      await openFirstProfileDraft(testPage);

      const refresh = testPage.getByTestId("profile-refresh-capabilities");
      await refresh.scrollIntoViewIfNeeded();
      expect((await refresh.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expectReadyDiscovery(testPage);
      const heading = testPage.getByRole("heading", { level: 2 }).first();
      const form = testPage.locator('[id^="profile-card-"]').first();
      const headerBox = await heading.locator("..").boundingBox();
      const formBox = await form.boundingBox();
      expect(headerBox).not.toBeNull();
      expect(formBox).not.toBeNull();
      expect(formBox!.y - (headerBox!.y + headerBox!.height)).toBeLessThanOrEqual(32);
      await testPage.screenshot({
        path: test.info().outputPath("profile-creation.png"),
        fullPage: true,
      });

      const chosenModel = await chooseAdvertisedModel(testPage);
      expect(chosenModel).not.toBe("");

      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);

      const { agents: agentsDuringDraft } = await apiClient.listAgents();
      expect(agentsDuringDraft.some((agent) => agent.name === "amp-acp")).toBe(false);

      await testPage.getByTestId("profile-name-input").fill("Mobile Amp profile");
      const save = testPage.getByRole("button", { name: /^Save( changes)?$/i }).first();
      await expect(save).toBeEnabled({ timeout: 20_000 });
      expect((await save.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await save.tap();

      const persisted = await expectPersistedFirstProfile(
        apiClient,
        "Mobile Amp profile",
        chosenModel,
      );
      expect(persisted.model).not.toBe("");
      await testPage.goto(`/settings/agents/amp-acp/profiles/${persisted.profileId}`);
      await expect(testPage.getByTestId("profile-name-input")).toHaveValue("Mobile Amp profile", {
        timeout: 20_000,
      });

      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);

      expectFirstDraftRequestEvidence(requests.requests);
    } finally {
      requests.dispose();
      await cleanupFirstProfile(apiClient, backend);
    }
  });
});
