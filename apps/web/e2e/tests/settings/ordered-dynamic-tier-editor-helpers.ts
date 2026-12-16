import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { DatabaseSync } from "../../helpers/node-sqlite";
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
  const profileIds: string[] = [];
  try {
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
    await verifyDormantAndUnknownActivation(
      { testPage, backend, apiClient, prCapture },
      dynamic.id,
      rows,
      touch,
    );
  } finally {
    try {
      for (const id of profileIds) await apiClient.deleteAgentProfile(id, true);
    } finally {
      await releaseRouting();
    }
  }
}

async function activate(touch: boolean, target: Locator) {
  if (touch) await target.tap();
  else await target.click();
}

async function saveProfile(page: Page, profileId: string, touch: boolean, expectedOk = true) {
  const floatingSave = page.getByTestId("settings-floating-save");
  const save = floatingSave.getByRole("button", { name: "Save changes" });
  await expect(save).toBeVisible();
  const saved = waitForProfileSave(page, profileId);
  await activate(touch, save);
  const response = await saved;
  if (expectedOk) {
    expect(response.ok(), await response.text()).toBe(true);
    await expect(floatingSave).not.toBeVisible();
  } else {
    expect(response.status()).toBe(400);
  }
  return response;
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
  await saveProfile(page, profileId, touch);
}

function setTierActivation(tmpDir: string, profileId: string, activation: string | null) {
  const db = new DatabaseSync(path.join(tmpDir, "kandev.db"));
  try {
    db.exec("PRAGMA busy_timeout=5000; BEGIN IMMEDIATE");
    db.prepare("UPDATE dynamic_agent_profiles SET tiers_activation = ? WHERE profile_id = ?").run(
      activation,
      profileId,
    );
    db.exec("COMMIT");
  } finally {
    db.close();
  }
}

async function verifyDormantAndUnknownActivation(
  fixtures: {
    testPage: Page;
    backend: BackendContext;
    apiClient: ApiClient;
    prCapture: PrAssetCapture;
  },
  profileId: string,
  rows: Locator,
  touch: boolean,
) {
  const { testPage, backend, apiClient, prCapture } = fixtures;
  const profileURL = `/settings/agents/dynamic/profiles/${profileId}`;

  // Simulate an upgrade row with saved tier metadata and unknown activation.
  // Clearing the column makes startup migration classify it from the retired
  // tiers setting (off in e2e) as dormant.
  setTierActivation(backend.tmpDir, profileId, null);
  await backend.restart();
  await testPage.goto(profileURL);
  await expect(rows).toHaveCount(3);
  await expect(testPage.getByTestId("dynamic-profile-dormant-tiers-alert")).toBeVisible();
  const activateButton = testPage.getByTestId("activate-saved-tiers");
  await expect(activateButton).toBeVisible();
  await expect(rows.getByRole("button", { name: joinLabel })).toHaveCount(0);
  await expect(rows.nth(0).getByLabel("Tier selection", { exact: true })).toHaveCount(0);
  if (prCapture.capturing) {
    await testPage.getByTestId("dynamic-profile-dormant-tiers-alert").scrollIntoViewIfNeeded();
  }
  await prCapture.screenshot(touch ? "tier-dormant-phone" : "tier-dormant-desktop", {
    caption: "Dormant saved tier policy protected until explicit activation",
  });
  const dormant = await apiClient.getAgentProfile(profileId);
  expect(dormant.dynamic?.tiersActivation).toBe("dormant");

  // Dormant protection: moving a joined row changes its saved tier
  // membership and must be rejected until explicit activation.
  await rows.nth(1).getByRole("button", { name: "Move candidate down" }).click();
  await saveProfile(testPage, profileId, touch, false);
  await testPage.reload();
  await expect(rows).toHaveCount(3);
  expect(await apiClient.getAgentProfile(profileId)).toEqual(dormant);

  // Explicit activation persists the decision and allows tier selection edits.
  await activate(touch, testPage.getByTestId("activate-saved-tiers"));
  await expect(testPage.getByTestId("dynamic-profile-dormant-tiers-alert")).toHaveCount(0);
  const mode = rows.nth(0).getByLabel("Tier selection", { exact: true });
  await expect(mode).toBeVisible();
  await mode.selectOption("round_robin");
  await saveProfile(testPage, profileId, touch);
  await testPage.reload();
  await expect(testPage.getByTestId("dynamic-profile-dormant-tiers-alert")).toHaveCount(0);
  await expect(rows.nth(0).getByLabel("Tier selection", { exact: true })).toHaveValue(
    "round_robin",
  );
  await expect(rows.nth(1).getByRole("button", { name: joinLabel })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  const active = await apiClient.getAgentProfile(profileId);
  expect(active.dynamic?.tiersActivation).toBe("active");

  // The activation decision survives a backend restart independently of the
  // retired setting.
  await backend.restart();
  await testPage.goto(profileURL);
  await expect(testPage.getByTestId("dynamic-profile-dormant-tiers-alert")).toHaveCount(0);
  await expect(rows.nth(0).getByLabel("Tier selection", { exact: true })).toHaveValue(
    "round_robin",
  );

  // Unknown prior state keeps the flat path and surfaces a review prompt; the
  // review action explicitly activates the saved policy.
  setTierActivation(backend.tmpDir, profileId, "unknown");
  await backend.restart();
  await testPage.goto(profileURL);
  await expect(testPage.getByTestId("dynamic-profile-review-tiers-alert")).toBeVisible();
  await expect(testPage.getByTestId("activate-saved-tiers")).toHaveCount(0);
  await expect(rows.getByRole("button", { name: joinLabel })).toHaveCount(0);
  const unknown = await apiClient.getAgentProfile(profileId);
  expect(unknown.dynamic?.tiersActivation).toBe("unknown");
  await activate(touch, testPage.getByTestId("review-saved-tiers"));
  await expect(testPage.getByTestId("dynamic-profile-review-tiers-alert")).toHaveCount(0);
  await expect(rows.nth(0).getByLabel("Tier selection", { exact: true })).toBeVisible();
  await saveProfile(testPage, profileId, touch);
  await backend.restart();
  await testPage.goto(profileURL);
  await expect(testPage.getByTestId("dynamic-profile-review-tiers-alert")).toHaveCount(0);
  await expect(rows.nth(0).getByLabel("Tier selection", { exact: true })).toHaveValue(
    "round_robin",
  );
  expect((await apiClient.getAgentProfile(profileId)).dynamic?.tiersActivation).toBe("active");
}

function waitForProfileSave(page: Page, profileId: string) {
  return page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === `/api/v1/agent-profiles/${profileId}`,
  );
}
