import { expect, test, type Page } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

const CANDIDATES = [
  {
    key: "features.canvases",
    name: "canvases",
    label: "Agent-authored canvases",
    testId: "feature-toggle-features.canvases",
  },
  {
    key: "features.sshConnectionManager",
    name: "sshConnectionManager",
    label: "SSH connection manager",
    testId: "feature-toggle-features.sshConnectionManager",
  },
] as const;

const RETIRED_KEYS = [
  "features.agentBackgroundWork",
  "features.dynamicProfileTiers",
  "features.officeAgentErrorSessionVerdict",
  "features.acpV2",
  "features.opencodePlugin",
] as const;

const COORDINATOR_KEYS = [
  "features.coordinator",
  "features.coordinatorPhase2",
  "features.coordinatorPhase3",
  "features.coordinatorPhase31",
] as const;

async function openFeatureToggles(page: Page) {
  await page.goto("/settings/system/feature-toggles");
  const settings = page.getByTestId("feature-toggles-settings");
  await expect(settings).toBeVisible({ timeout: 15_000 });
  return settings;
}

async function openInstallationControls(page: Page) {
  await page.goto("/settings/system/installation-controls");
  const settings = page.getByTestId("installation-controls-settings");
  await expect(settings).toBeVisible({ timeout: 15_000 });
  return settings;
}

async function saveToggle(page: Page, key: string) {
  const save = page.getByTestId("settings-floating-save").getByRole("button", {
    name: "Save changes",
    exact: true,
  });
  await expect(save).toBeVisible();
  const saved = page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === `/api/v1/runtime-flags/${key}`,
  );
  await save.click();
  const response = await saved;
  expect(response.ok(), await response.text()).toBe(true);
}

async function featureValue(apiClient: ApiClient, name: string): Promise<boolean> {
  const response = await apiClient.rawRequest("GET", "/api/v1/features");
  expect(response.ok).toBe(true);
  return ((await response.json()) as Record<string, boolean>)[name] === true;
}

async function patchOverride(apiClient: ApiClient, key: string, override: boolean | null) {
  const response = await apiClient.rawRequest("PATCH", `/api/v1/runtime-flags/${key}`, {
    override,
  });
  expect(response.ok).toBe(true);
}

async function runtimeFlags(apiClient: ApiClient) {
  const response = await apiClient.rawRequest("GET", "/api/v1/runtime-flags");
  expect(response.ok).toBe(true);
  return (await response.json()) as {
    flags: Array<{ key: string; override_value: boolean | null; effective_value: boolean }>;
  };
}

async function toggleFor(
  settings: ReturnType<Page["getByTestId"]>,
  candidate: (typeof CANDIDATES)[number],
) {
  const card = settings.getByTestId(candidate.testId);
  await expect(card).toBeVisible();
  return card.getByRole("switch", { name: `Toggle ${candidate.label}` });
}

test("candidate flags disable and re-enable through API, UI and restart", async ({
  testPage,
  backend,
  apiClient,
  prCapture,
}) => {
  test.setTimeout(240_000);
  try {
    // Start from the shipped e2e profile defaults (both on), with no
    // stale overrides for the candidates or retired child controls.
    for (const candidate of CANDIDATES) {
      await patchOverride(apiClient, candidate.key, null);
    }
    await backend.restart();

    let flags = await runtimeFlags(apiClient);
    const response = await apiClient.rawRequest("GET", "/api/v1/features");
    expect(response.ok).toBe(true);
    const features = await response.json();
    for (const key of RETIRED_KEYS) {
      expect(features).not.toHaveProperty(key.slice("features.".length));
      expect(flags.flags.some((flag) => flag.key === key)).toBe(false);
    }
    for (const key of COORDINATOR_KEYS) {
      expect(flags.flags.some((flag) => flag.key === key)).toBe(true);
    }
    const featureToggles = await openFeatureToggles(testPage);
    for (const key of [...RETIRED_KEYS, ...COORDINATOR_KEYS]) {
      await expect(featureToggles.getByTestId(`feature-toggle-${key}`)).toHaveCount(0);
    }
    await expect(featureToggles.getByTestId("feature-toggle-features.agentProjects")).toBeVisible();
    const settings = await openInstallationControls(testPage);
    await settings.getByTestId("feature-toggle-features.canvases").scrollIntoViewIfNeeded();
    await prCapture.screenshot("desktop-installation-controls", {
      caption: "Desktop installation controls hold the stable Canvases and SSH switches",
    });
    for (const candidate of CANDIDATES) {
      await expect(settings.getByTestId(candidate.testId)).toBeVisible();
    }
    for (const key of ["features.acpV2", "features.opencodePlugin"]) {
      const staleWrite = await apiClient.rawRequest("PATCH", `/api/v1/runtime-flags/${key}`, {
        override: true,
      });
      expect(staleWrite.ok).toBe(false);
    }

    for (const candidate of CANDIDATES) {
      // Direct API disable -> restart -> read back through API and UI.
      await patchOverride(apiClient, candidate.key, false);
      await backend.restart();
      expect(await featureValue(apiClient, candidate.name)).toBe(false);
      let toggles = await openInstallationControls(testPage);
      await expect(await toggleFor(toggles, candidate)).not.toBeChecked();

      // UI re-enable -> restart -> read back through API and UI.
      toggles = await openInstallationControls(testPage);
      await (await toggleFor(toggles, candidate)).click();
      await expect(await toggleFor(toggles, candidate)).toBeChecked();
      await saveToggle(testPage, candidate.key);
      await backend.restart();
      expect(await featureValue(apiClient, candidate.name)).toBe(true);
      toggles = await openInstallationControls(testPage);
      await expect(await toggleFor(toggles, candidate)).toBeChecked();

      // UI disable -> restart -> read back through API and UI.
      toggles = await openInstallationControls(testPage);
      await (await toggleFor(toggles, candidate)).click();
      await expect(await toggleFor(toggles, candidate)).not.toBeChecked();
      await saveToggle(testPage, candidate.key);
      await backend.restart();
      expect(await featureValue(apiClient, candidate.name)).toBe(false);
      toggles = await openInstallationControls(testPage);
      await expect(await toggleFor(toggles, candidate)).not.toBeChecked();

      // Direct API re-enable (reset to parent default) -> restart -> read back.
      await patchOverride(apiClient, candidate.key, null);
      await backend.restart();
      expect(await featureValue(apiClient, candidate.name)).toBe(true);
      toggles = await openInstallationControls(testPage);
      await expect(await toggleFor(toggles, candidate)).toBeChecked();
      flags = await runtimeFlags(apiClient);
      expect(flags.flags.find((flag) => flag.key === candidate.key)?.override_value).toBeNull();
    }
  } finally {
    for (const candidate of CANDIDATES) {
      await patchOverride(apiClient, candidate.key, null).catch(() => undefined);
    }
    await backend.restart().catch(() => undefined);
  }
});
