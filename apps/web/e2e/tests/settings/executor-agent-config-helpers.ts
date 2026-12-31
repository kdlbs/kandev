import { expect, type Locator, type Page } from "@playwright/test";
import type { AgentConfigBundle } from "@/lib/api/domains/agent-config-api";

export const PORTABLE_CONFIG_BUNDLE_ID = "mock.settings";
export const MOCK_CODEX_CONFIG_BUNDLE_ID = "codex-acp.settings";
export const DEFAULT_CONFIG_AGENT_ID = "mock-agent";

export async function exposeAvailableConfigBundle(
  page: Page,
  bundles: AgentConfigBundle[],
  bundleId: string,
): Promise<void> {
  const selected = bundles.find((bundle) => bundle.id === bundleId);
  if (!selected) throw new Error(`Missing config bundle ${bundleId}`);
  await page.route("**/api/v1/agent-config-bundles", (route) =>
    route.fulfill({
      json: {
        bundles: bundles.map((bundle) =>
          bundle.id === bundleId
            ? {
                ...bundle,
                available: true,
                files: bundle.files.map((file) => ({ ...file, available: true })),
              }
            : bundle,
        ),
      },
    }),
  );
}

export function portableConfigSection(page: Page, agentId = DEFAULT_CONFIG_AGENT_ID): Locator {
  return page.getByTestId(`agent-config-options-${agentId}`);
}

export function portableConfigInfo(page: Page, agentId = DEFAULT_CONFIG_AGENT_ID): Locator {
  return page.getByTestId(`agent-config-info-${agentId}`);
}

export async function selectPortableConfigBundle(
  page: Page,
  bundleId = PORTABLE_CONFIG_BUNDLE_ID,
  agentId = DEFAULT_CONFIG_AGENT_ID,
): Promise<void> {
  const row = portableConfigSection(page, agentId).getByTestId(
    `portable-config-bundle-${bundleId}`,
  );
  await expect(row).toBeVisible();
  await row.getByRole("checkbox").check();
}

export function selectedBundleIds(config: Record<string, string> | undefined): string[] {
  const raw = config?.agent_config_bundles;
  if (!raw) return [];
  return JSON.parse(raw) as string[];
}

export async function expectTouchTarget(locator: Locator): Promise<void> {
  const box = await locator.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
}

export async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(overflow).toBe(false);
}
