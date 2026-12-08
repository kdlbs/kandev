import { expect, type Page } from "@playwright/test";

const CATALOG_PATH = "**/api/v1/llm-proxy/catalog";

type CatalogBody = {
  routes?: Array<{ route_id?: string }>;
  adapters?: Array<{ agent_id?: string; qualified?: boolean; route_groups?: string[][] }>;
};

/**
 * Keeps the live catalog unchanged except for one adapter's qualification.
 * The adapter, its routes, and its groups must already exist so the test keeps
 * catalog wiring and routing under coverage.
 */
export async function interceptLLMProxyCatalog(
  page: Page,
  options: { agentId: string; qualified: boolean },
): Promise<void> {
  let body: CatalogBody | undefined;
  await expect
    .poll(
      async () => {
        const response = await page.request.get("/api/v1/llm-proxy/catalog");
        if (!response.ok()) return false;
        body = (await response.json()) as CatalogBody;
        return Boolean(body.adapters?.some((entry) => entry.agent_id === options.agentId));
      },
      { timeout: 15_000 },
    )
    .toBe(true);
  if (!body) throw new Error("live LLM proxy catalog was unavailable");
  const adapter = body.adapters?.find((entry) => entry.agent_id === options.agentId);
  if (!adapter) {
    throw new Error(`live LLM proxy catalog has no adapter for ${options.agentId}`);
  }
  const routeIds = (body.routes ?? []).map((entry) => entry.route_id);
  for (const group of adapter.route_groups ?? []) {
    for (const routeId of group) {
      if (!routeIds.includes(routeId)) {
        throw new Error(`live LLM proxy catalog is missing route ${routeId}`);
      }
    }
  }
  adapter.qualified = options.qualified;
  await page.route(CATALOG_PATH, (route) => route.fulfill({ json: body }));
}

/** Waits for the restarted backend to publish an enabled adapter. */
export async function waitForLLMProxyCatalogAdapter(page: Page, agentId: string): Promise<void> {
  await expect
    .poll(async () => {
      const response = await page.request.get("/api/v1/remote-credentials");
      if (!response.ok()) return false;
      const body = (await response.json()) as {
        auth_specs?: Array<{ id?: string }>;
      };
      return Boolean(body.auth_specs?.some((entry) => entry.id === agentId));
    })
    .toBe(true);
  await expect
    .poll(async () => {
      const response = await page.request.get("/api/v1/llm-proxy/catalog");
      if (!response.ok()) return false;
      const body = (await response.json()) as CatalogBody;
      return Boolean(body.adapters?.some((entry) => entry.agent_id === agentId));
    })
    .toBe(true);
}
