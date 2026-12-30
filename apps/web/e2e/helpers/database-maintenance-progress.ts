import { type Page } from "@playwright/test";

export const MAINTENANCE_ROUTE = "**/api/v1/system/database/maintenance";
export const NOTICE = "maintenance-progress-notice-delivery_cleanup";
export const SECTION = "maintenance-progress-section";
export const SHRINK_NOTICE = "shrink-suggestion-notice";
export const SHRINK_BLOCK = "database-shrink";
export const CARD_CONTENT = "[data-testid=database-cleanup-card] [data-slot=card-content]";
/** The cleanup status measures storage under a 5 second backend cap before it responds. */
export const CLEANUP_STATUS_TIMEOUT = 15_000;
const CLEANUP_ROUTE = "**/api/v1/system/database/cleanup";
const STARTED_AT = "2026-12-30T12:46:20Z";
const GIB = 1024 ** 3;
const SHRINK = {
  finished_at: "2026-12-30T12:46:20Z",
  reusable_bytes: Math.round(5.1 * GIB),
  database_bytes: 20 * GIB,
};

export type MaintenanceOperation = {
  kind: string;
  state: "checking" | "running" | "waiting" | "idle";
  started_at: string | null;
  processed: number;
  remaining: number | null;
  percent: number | null;
  estimated_seconds_remaining: number | null;
};

export type MaintenanceBody = {
  operations: MaintenanceOperation[];
  shrink: typeof SHRINK | null;
};

export const MEASURED = {
  processed: 561_612,
  remaining: 775_000,
  percent: 42,
  estimated_seconds_remaining: 240,
};

/** Builds the status body for one delivery cleanup operation. */
export function operation(
  state: MaintenanceOperation["state"],
  values: Partial<MaintenanceOperation> = {},
): MaintenanceBody {
  return {
    operations: [
      {
        kind: "delivery_cleanup",
        state,
        started_at: state === "idle" ? null : STARTED_AT,
        processed: 0,
        remaining: null,
        percent: null,
        estimated_seconds_remaining: null,
        ...values,
      },
    ],
    shrink: null,
  };
}

/** A finished run that left unused file space, as the endpoint reports it. */
export function finishedRun(): MaintenanceBody {
  return { ...operation("idle"), shrink: SHRINK };
}

/**
 * Makes the cleanup status report the unused space of the shrink suggestion until
 * the test calls `markShrunk`. Everything else comes from the real backend.
 */
export async function mockShrinkStorage(page: Page) {
  let shrunk = false;
  await page.route(CLEANUP_ROUTE, async (route) => {
    if (route.request().method() !== "GET" || shrunk) {
      await route.continue();
      return;
    }
    const response = await route.fetch();
    const body = (await response.json()) as {
      storage: { sources?: { key: string }[]; database?: Record<string, unknown> };
    };
    const sources = (body.storage.sources ?? []).filter((source) => source.key !== "database");
    body.storage = {
      ...body.storage,
      driver: "sqlite",
      database: { ...body.storage.database, driver: "sqlite", size_bytes: SHRINK.database_bytes },
      reusable_bytes: SHRINK.reusable_bytes,
      free_bytes: 50 * GIB,
      shrink_requirement_bytes: 25 * GIB,
      sources: [
        ...sources,
        { key: "database", status: "measured", size_bytes: SHRINK.database_bytes },
      ],
    };
    await route.fulfill({ json: body });
  });
  return {
    markShrunk: () => {
      shrunk = true;
    },
  };
}

/** Serves the body the test sets; the app polls this endpoint while work is active. */
export async function mockMaintenance(page: Page, initial: MaintenanceBody) {
  let body = initial;
  await page.route(MAINTENANCE_ROUTE, async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({ json: body });
  });
  return {
    show: (next: MaintenanceBody) => {
      body = next;
    },
  };
}
