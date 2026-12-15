import type { Locator, Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";

type FlowFixtures = {
  testPage: Page;
  backend: BackendContext;
  apiClient: ApiClient;
  seedData: SeedData;
  prCapture: PrAssetCapture;
};

async function activate(touch: boolean, target: Locator) {
  if (touch) await target.tap();
  else await target.click();
}

async function readFeatures(apiClient: ApiClient): Promise<Record<string, unknown>> {
  const response = await apiClient.rawRequest("GET", "/api/v1/features");
  expect(response.ok).toBe(true);
  return (await response.json()) as Record<string, unknown>;
}

async function readRuntimeFlags(apiClient: ApiClient) {
  const response = await apiClient.rawRequest("GET", "/api/v1/runtime-flags");
  expect(response.ok).toBe(true);
  return (await response.json()) as {
    flags: Array<{
      key: string;
      effective_value: boolean;
      default_value: boolean;
      override_value: boolean | null;
    }>;
    coordinator_level: {
      running: string;
      requested: string;
      env_locked: boolean;
      locking_env_vars?: string[];
      requires_restart_to_apply: boolean;
    };
  };
}

async function openSettings(page: Page): Promise<Locator> {
  await page.goto("/settings/system/feature-toggles");
  const settings = page.getByTestId("feature-toggles-settings");
  await expect(settings).toBeVisible({ timeout: 15_000 });
  return settings;
}

async function saveChanges(page: Page, touch: boolean) {
  const save = page.getByTestId("settings-floating-save").getByRole("button", {
    name: "Save changes",
    exact: true,
  });
  await expect(save).toBeVisible();
  const saved = page.waitForResponse(
    (response) =>
      response.request().method() === "PUT" &&
      new URL(response.url()).pathname === "/api/v1/runtime-flags/coordinator-level",
  );
  await activate(touch, save);
  const response = await saved;
  expect(response.ok(), await response.text()).toBe(true);
  return response;
}

export async function verifyCoordinatorLevelFlow(fixtures: FlowFixtures, touch: boolean) {
  const { testPage, backend, apiClient, seedData, prCapture } = fixtures;
  let releaseLock: (() => Promise<void>) | undefined;
  try {
    // Start from the e2e profile default (Autonomy) with no stale override.
    const reset = await apiClient.rawRequest("PUT", "/api/v1/runtime-flags/coordinator-level", {
      level: null,
    });
    expect(reset.ok).toBe(true);
    await backend.restart();

    let settings = await openSettings(testPage);
    const card = settings.getByTestId("coordinator-level-setting");
    const selector = card.getByLabel("Coordinator level", { exact: true });
    await expect(card).toBeVisible();
    await expect(selector).toHaveValue("autonomy");
    await expect(card.getByTestId("coordinator-level-running")).toContainText("Running: Autonomy");
    for (const key of [
      "features.coordinator",
      "features.coordinatorPhase2",
      "features.coordinatorPhase3",
      "features.coordinatorPhase31",
    ]) {
      await expect(settings.getByTestId(`feature-toggle-${key}`)).toHaveCount(0);
    }
    await expect(selector.locator("option")).toHaveCount(5);

    if (!touch) {
      await selector.focus();
      await selector.press("ArrowDown");
      const confirmation = testPage.getByTestId("coordinator-level-confirm-dialog");
      await expect(confirmation).toBeVisible();
      await testPage.keyboard.press("Escape");
      await expect(confirmation).toHaveCount(0);
      await expect(selector).toBeFocused();
      await expect(selector).toHaveValue("autonomy");
    }

    // Save a lower level through the real API and verify the running process
    // keeps the old level until restart.
    await selector.selectOption("control");
    const savedControl = await saveChanges(testPage, touch);
    expect(await savedControl.json()).toMatchObject({
      coordinator_level: {
        running: "autonomy",
        requested: "control",
        requires_restart_to_apply: true,
      },
    });
    await expect(card.getByTestId("coordinator-level-pending")).toContainText(
      "Pending restart: Control",
    );
    await expect(card.getByTestId("coordinator-level-running")).toContainText("Running: Autonomy");
    await expect(settings.getByText("Restart required", { exact: true })).toBeVisible();
    if (prCapture.capturing) {
      const toast = testPage.getByTestId("toast-message");
      if ((await toast.count()) > 0) {
        await toast.first().getByRole("button").click();
      }
      await expect(toast).toHaveCount(0, { timeout: 2_000 });
      await expect(testPage.getByTestId("settings-floating-save")).toHaveCount(0, {
        timeout: 3_000,
      });
    }
    await prCapture.screenshot(touch ? "coordinator-level-phone" : "coordinator-level-desktop", {
      caption: "Coordinator level selector showing running and pending restart state",
    });
    let features = await readFeatures(apiClient);
    expect(features.coordinator).toBe(true);
    expect(features.coordinatorPhase2).toBe(true);
    expect(features.coordinatorPhase3).toBe(true);
    expect(features.coordinatorPhase31).toBe(false);

    await backend.restart();
    settings = await openSettings(testPage);
    const restartedCard = settings.getByTestId("coordinator-level-setting");
    expect(await (await readRuntimeFlags(apiClient)).coordinator_level).toMatchObject({
      running: "control",
      requested: "control",
      requires_restart_to_apply: false,
    });
    await expect(restartedCard.getByLabel("Coordinator level", { exact: true })).toHaveValue(
      "control",
    );
    await expect(restartedCard.getByTestId("coordinator-level-running")).toContainText(
      "Running: Control",
    );
    await expect(restartedCard.getByTestId("coordinator-level-pending")).toHaveCount(0);
    features = await readFeatures(apiClient);
    expect(features.coordinator).toBe(true);
    expect(features.coordinatorPhase2).toBe(true);
    expect(features.coordinatorPhase3).toBe(false);
    expect(features.coordinatorPhase31).toBe(false);
    const controlFlags = (await readRuntimeFlags(apiClient)).flags.filter((flag) =>
      flag.key.startsWith("features.coordinator"),
    );
    expect(controlFlags.map((flag) => [flag.key, flag.override_value])).toEqual([
      ["features.coordinator", true],
      ["features.coordinatorPhase2", true],
      ["features.coordinatorPhase3", false],
      ["features.coordinatorPhase31", false],
    ]);

    // Reset clears the canonical prefix and restores the profile default
    // (Autonomy); because that is an elevation, confirmation is required.
    await restartedCard.getByRole("button", { name: "Reset override", exact: true }).click();
    await expect(testPage.getByTestId("coordinator-level-confirm-dialog")).toBeVisible();
    await testPage.getByTestId("coordinator-level-confirm").click();
    await expect(restartedCard.getByLabel("Coordinator level", { exact: true })).toHaveValue(
      "autonomy",
    );
    await expect(restartedCard.getByTestId("coordinator-level-pending")).toContainText(
      "Pending restart: Autonomy",
    );
    await expect(restartedCard.getByTestId("coordinator-level-running")).toContainText(
      "Running: Control",
    );
    const resetResponse = await saveChanges(testPage, touch);
    expect(await resetResponse.json()).toMatchObject({
      coordinator_level: {
        running: "control",
        requested: "autonomy",
        requires_restart_to_apply: true,
      },
    });

    await backend.restart();
    settings = await openSettings(testPage);
    const resetCard = settings.getByTestId("coordinator-level-setting");
    const resetFlags = await readRuntimeFlags(apiClient);
    expect(resetFlags.coordinator_level).toMatchObject({
      running: "autonomy",
      requested: "autonomy",
      requires_restart_to_apply: false,
    });
    expect(
      resetFlags.flags
        .filter((flag) => flag.key.startsWith("features.coordinator"))
        .every((flag) => flag.override_value === null),
    ).toBe(true);
    await expect(resetCard.getByLabel("Coordinator level", { exact: true })).toHaveValue(
      "autonomy",
    );
    await expect(resetCard.getByTestId("coordinator-level-running")).toContainText(
      "Running: Autonomy",
    );
    features = await readFeatures(apiClient);
    expect(features.coordinator).toBe(true);
    expect(features.coordinatorPhase2).toBe(true);
    expect(features.coordinatorPhase3).toBe(true);
    expect(features.coordinatorPhase31).toBe(false);

    // Any constituent environment variable locks the selector and server-side
    // writes, including reset, and names the variable in the UI.
    releaseLock = await backend.useEnv({ KANDEV_FEATURES_COORDINATOR_PHASE31: "true" });
    settings = await openSettings(testPage);
    const lockedCard = settings.getByTestId("coordinator-level-setting");
    const lockedSelector = lockedCard.getByLabel("Coordinator level", { exact: true });
    await expect(lockedSelector).toHaveValue("measured");
    await expect(lockedSelector).toBeDisabled();
    await expect(
      lockedCard.getByRole("button", { name: "Reset override", exact: true }),
    ).toBeDisabled();
    await expect(lockedCard).toContainText("KANDEV_FEATURES_COORDINATOR_PHASE31");
    const lockedPut = await apiClient.rawRequest("PUT", "/api/v1/runtime-flags/coordinator-level", {
      level: "disabled",
    });
    expect(lockedPut.status).toBe(409);
    const lockedReset = await apiClient.rawRequest(
      "PUT",
      "/api/v1/runtime-flags/coordinator-level",
      { level: null },
    );
    expect(lockedReset.status).toBe(409);
    const rejectedPatch = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/runtime-flags/features.coordinatorPhase2",
      { override: false },
    );
    expect(rejectedPatch.status).toBe(400);
    expect(seedData.workspaceId).toBeTruthy();

    await releaseLock();
    releaseLock = undefined;
  } finally {
    if (releaseLock) await releaseLock().catch(() => undefined);
    await apiClient
      .rawRequest("PUT", "/api/v1/runtime-flags/coordinator-level", { level: null })
      .catch(() => undefined);
  }
}
