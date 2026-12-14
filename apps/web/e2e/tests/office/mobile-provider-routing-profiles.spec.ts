import { test, expect } from "../../fixtures/office-fixture";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { balancedExecutionProfileRouting } from "../../helpers/office-routing";
import { waitForFiniteAnimations } from "../../helpers/animations";

test.describe("Office execution profile routing on mobile", () => {
  test("chooses a default tier from the phone's inset picker when fallback is off", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    const configured = await balancedExecutionProfileRouting(
      apiClient,
      officeApi,
      officeSeed.workspaceId,
      ["claude-acp"],
    );
    const profile = configured.provider_profiles["claude-acp"];
    await officeApi.updateRouting(officeSeed.workspaceId, {
      ...configured,
      enabled: false,
      provider_profiles: {
        "claude-acp": {
          tier_map: { ...profile.tier_map, economy: profile.tier_map.balanced },
          execution_profile_ids: {
            ...profile.execution_profile_ids,
            economy: profile.execution_profile_ids.balanced,
          },
        },
      },
    });

    await testPage.goto("/office/workspace/routing");
    const defaultTier = testPage.getByTestId("default-tier-mobile-trigger");
    await expect(defaultTier).toBeVisible();
    await expect(defaultTier).toContainText("Balanced");
    await defaultTier.tap();

    const picker = testPage.getByTestId("default-tier-picker");
    await expect(picker).toBeVisible();
    const pickerBox = await picker.boundingBox();
    expect(pickerBox?.height).toBeLessThan(testPage.viewportSize()?.height ?? 900);
    await picker.getByRole("radio", { name: /Economy/ }).tap();
    await expect(picker).not.toBeVisible();
    await expect(defaultTier).toContainText("Economy");
    await assertNoDocumentHorizontalOverflow(testPage, "default tier picker");

    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .tap();
    await expect(testPage.getByText("Routing settings saved", { exact: true })).toBeVisible();
    const saved = await officeApi.getRouting(officeSeed.workspaceId);
    expect(saved.config.enabled).toBe(false);
    expect(saved.config.default_tier).toBe("economy");
  });

  test("keeps the first-provider profile selector usable with routing disabled", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    const configured = await balancedExecutionProfileRouting(
      apiClient,
      officeApi,
      officeSeed.workspaceId,
      ["claude-acp"],
    );
    await officeApi.updateRouting(officeSeed.workspaceId, { ...configured, enabled: false });

    const routing = await officeApi.getRouting(officeSeed.workspaceId);
    expect(routing.config.enabled).toBe(false);

    await testPage.goto("/office/workspace/routing");
    await expect(testPage.getByText("Default tier", { exact: true })).toBeVisible();
    await expect(
      testPage.getByRole("heading", { name: "Resolved routes", exact: true }),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "provider routing editor");

    const profileSelector = testPage.locator('[data-testid^="tier-profile-"]').first();
    await expect(profileSelector).toBeVisible();
    await profileSelector.click();
    await expect(testPage.getByRole("option").first()).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "provider routing profile selector");
  });

  test("edits and saves a role tier on mobile", async ({
    backend,
    apiClient,
    officeApi,
    officeSeed,
    testPage,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    const configured = await balancedExecutionProfileRouting(
      apiClient,
      officeApi,
      officeSeed.workspaceId,
      ["claude-acp"],
    );
    await officeApi.updateRouting(officeSeed.workspaceId, { ...configured, enabled: false });

    await testPage.goto("/office/workspace/routing");
    await expect(testPage.getByText("Default tier", { exact: true })).toBeVisible();
    await expect(
      testPage.getByRole("heading", { name: "Resolved routes", exact: true }),
    ).toBeVisible();
    await testPage.getByRole("button", { name: "Open overrides", exact: true }).tap();

    const overrides = testPage.getByTestId("routing-overrides-surface");
    await expect(overrides).toBeVisible();
    await waitForFiniteAnimations(overrides);
    const surfaceBox = await overrides.boundingBox();
    expect(surfaceBox?.height).toBeGreaterThan(700);
    const scrollRegion = testPage.getByTestId("routing-overrides-scroll");
    await expect(scrollRegion).toBeVisible();
    expect(await scrollRegion.evaluate((element) => getComputedStyle(element).overflowY)).toBe(
      "auto",
    );

    const roleTier = overrides.getByRole("combobox", { name: "CEO", exact: true });
    await expect(roleTier).toBeVisible();
    const roleTierBox = await roleTier.boundingBox();
    expect(roleTierBox?.width).toBeGreaterThanOrEqual(44);
    expect(roleTierBox?.height).toBeGreaterThanOrEqual(44);

    const infoButton = testPage.getByRole("button", { name: "More info about CEO", exact: true });
    const infoButtonBox = await infoButton.boundingBox();
    expect(infoButtonBox?.width).toBeGreaterThanOrEqual(44);
    expect(infoButtonBox?.height).toBeGreaterThanOrEqual(44);

    await roleTier.click();
    await testPage.getByRole("option", { name: /Balanced/ }).click();
    await expect(
      overrides.getByRole("button", { name: "Save changes", exact: true }),
    ).toBeEnabled();

    await overrides.getByRole("button", { name: "Close", exact: true }).tap();
    const saveBar = testPage.getByTestId("settings-floating-save");
    await expect(saveBar).toBeVisible();
    await testPage.getByRole("button", { name: "Open overrides", exact: true }).tap();
    await expect(
      testPage
        .getByTestId("routing-overrides-surface")
        .getByRole("combobox", { name: "CEO", exact: true }),
    ).toContainText("Balanced");
    await testPage
      .getByTestId("routing-overrides-surface")
      .getByRole("button", { name: "Close", exact: true })
      .tap();

    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .tap();
    await expect(testPage.getByText("Routing settings saved", { exact: true })).toBeVisible();

    const saved = await officeApi.getRouting(officeSeed.workspaceId);
    expect(saved.config.role_tiers?.ceo).toBe("balanced");

    await testPage.reload();
    await testPage.getByRole("button", { name: "Open overrides", exact: true }).tap();
    await expect(overrides.getByRole("combobox", { name: "CEO", exact: true })).toContainText(
      "Balanced",
    );
    await assertNoDocumentHorizontalOverflow(testPage, "role tier editor");
  });
});
