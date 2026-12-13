import type { Locator, Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";

const joinLabel = "Join the previous tier";

type EditorFixtures = {
  testPage: Page;
  backend: BackendContext;
  apiClient: ApiClient;
  seedData: SeedData;
  prCapture: PrAssetCapture;
};

export async function verifyOrderedTierEditor(fixtures: EditorFixtures, touch: boolean) {
  const { testPage, backend, apiClient, seedData, prCapture } = fixtures;
  const releaseRouting = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true" });
  let releaseTiers: (() => Promise<void>) | undefined;
  const profileIds: string[] = [];
  try {
    releaseTiers = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS: "true" });
    const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
    const candidates = [];
    for (const name of ["Subscription A", "Subscription B", "Fallback account"]) {
      const profile = await apiClient.createAgentProfile(seed.agentId, name, { model: seed.model });
      profileIds.unshift(profile.id);
      candidates.push({
        executionProfileId: profile.id,
        enabled: true,
        unclassifiedEnabled: false,
        consecutiveFailureThreshold: 0,
      });
    }
    const dynamic = await apiClient.createDynamicAgentProfile("Ordered tier editor", candidates);
    profileIds.unshift(dynamic.id);
    await testPage.goto(`/settings/agents/dynamic/profiles/${dynamic.id}`);
    const rows = testPage.getByTestId("dynamic-profile-candidates").locator("li");
    await saveJoinedTier(testPage, rows, dynamic.id, touch);

    await testPage.reload();
    const mode = rows.nth(0).getByLabel("Tier selection", { exact: true });
    await expect(mode).toHaveValue("pace");
    await expect(rows.nth(0).getByLabel("After candidate failure")).toHaveValue("next_tier");
    await expect(rows.nth(1).getByRole("button", { name: joinLabel })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await expect(rows.nth(1).getByLabel("Tier selection", { exact: true })).toHaveCount(0);
    await expect(rows.nth(2).getByText("Tier 2", { exact: true })).toBeVisible();
    await mode.scrollIntoViewIfNeeded();
    await prCapture.screenshot(touch ? "tier-editor-phone" : "tier-editor-desktop", {
      caption: "Saved dynamic profile with a pace tier and the Next tier failure rule",
    });

    if (!touch) {
      await releaseTiers();
      await testPage.reload();
      await expect(rows).toHaveCount(3);
      await expect(rows.getByRole("button", { name: joinLabel })).toHaveCount(0);
      await verifyFlatEditKeepsSavedTier(testPage, rows, apiClient, dynamic.id);
    }
  } finally {
    try {
      for (const id of profileIds) await apiClient.deleteAgentProfile(id, true);
    } finally {
      try {
        await releaseTiers?.();
      } finally {
        await releaseRouting();
      }
    }
  }
}

async function saveJoinedTier(page: Page, rows: Locator, profileId: string, touch: boolean) {
  await expect(rows).toHaveCount(3);
  const join = rows.nth(1).getByRole("button", { name: joinLabel });
  await expect(join).toHaveAttribute("aria-pressed", "false");
  if (touch) {
    expect((await join.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await join.tap();
  } else {
    await join.click();
  }
  await expect(rows.nth(1).getByText("Tier 1", { exact: true })).toBeVisible();
  await rows.nth(0).getByLabel("Tier selection", { exact: true }).selectOption("pace");
  await rows.nth(0).getByLabel("After candidate failure").selectOption("next_tier");
  const floatingSave = page.getByTestId("settings-floating-save");
  const save = floatingSave.getByRole("button", { name: "Save changes" });
  const saved = waitForProfileSave(page, profileId);
  if (touch) await save.tap();
  else await save.click();
  const response = await saved;
  expect(response.ok(), await response.text()).toBe(true);
  await expect(floatingSave).not.toBeVisible();
}

async function verifyFlatEditKeepsSavedTier(
  page: Page,
  rows: Locator,
  apiClient: ApiClient,
  profileId: string,
) {
  const before = (await apiClient.getAgentProfile(profileId)).dynamic;
  expect(before?.candidates[1].policies.selection?.join_previous).toBe(true);
  await rows.nth(1).getByRole("button", { name: "Move candidate down" }).click();
  await expect(rows.nth(2)).toContainText("Subscription B");
  const saved = waitForProfileSave(page, profileId);
  await page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .click();
  expect((await saved).status()).toBe(400);
  expect((await apiClient.getAgentProfile(profileId)).dynamic).toEqual(before);
}

function waitForProfileSave(page: Page, profileId: string) {
  return page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === `/api/v1/agent-profiles/${profileId}`,
  );
}
