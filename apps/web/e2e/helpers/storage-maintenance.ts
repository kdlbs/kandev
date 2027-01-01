import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page, type Route } from "@playwright/test";
import { DatabaseSync } from "./node-sqlite";
import type {
  StorageMaintenanceRun,
  StorageMaintenanceSettings,
  StorageSettingsResponse,
} from "../../lib/types/system";
import type { ApiClient } from "./api-client";

const ABOVE_DEFAULT_LIMIT_BYTES = 16 * 1024 * 1024 * 1024;
const STORAGE_SETTINGS_PATH = "/api/v1/system/storage/settings";

export async function requestStorageMaintenanceSettings(
  apiClient: ApiClient,
  method: "GET" | "PATCH",
  settings?: StorageMaintenanceSettings,
): Promise<StorageSettingsResponse> {
  const response = await apiClient.rawRequest(
    method,
    STORAGE_SETTINGS_PATH,
    settings ? { settings } : undefined,
  );
  if (!response.ok) {
    throw new Error(
      `${method} ${STORAGE_SETTINGS_PATH} failed (${response.status}): ${await response.text()}`,
    );
  }
  return response.json() as Promise<StorageSettingsResponse>;
}

export async function restoreStorageMaintenanceSettings(
  apiClient: ApiClient,
  settings: StorageMaintenanceSettings,
): Promise<void> {
  const current = await requestStorageMaintenanceSettings(apiClient, "GET");
  // Adoption has a dedicated endpoint and no undo operation. Keep the current
  // path while restoring ordinary policy fields in this disposable E2E backend.
  await requestStorageMaintenanceSettings(apiClient, "PATCH", {
    ...settings,
    go_cache: { ...settings.go_cache, adopted_path: current.settings.go_cache.adopted_path },
  });
}

export async function restoreStorageMaintenanceSettingsAndAdoption(
  apiClient: ApiClient,
  backendTmpDir: string,
  settings: StorageMaintenanceSettings,
): Promise<void> {
  await restoreStorageMaintenanceSettings(apiClient, settings);
  const database = new DatabaseSync(path.join(backendTmpDir, "kandev.db"));
  try {
    database
      .prepare(
        "INSERT INTO settings (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP",
      )
      .run("storage_maintenance", JSON.stringify(settings));
  } finally {
    database.close();
  }
  const restored = await requestStorageMaintenanceSettings(apiClient, "GET");
  if (restored.settings.go_cache.adopted_path !== settings.go_cache.adopted_path) {
    throw new Error("Storage maintenance adoption was not restored in the isolated E2E backend");
  }
}

export async function prepareStoragePersistenceDraft(
  apiClient: ApiClient,
  page: Page,
  input: "click" | "tap" = "click",
): Promise<{ original: StorageMaintenanceSettings; baseline: StorageMaintenanceSettings }> {
  const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
  const baseline = {
    ...original,
    check_interval_hours: 24,
    idle_for_minutes: 17,
    orphan_grace_hours: 168,
    quarantine_retention_hours: 168,
  };
  await requestStorageMaintenanceSettings(apiClient, "PATCH", baseline);
  const savedBaseline = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
  await page.goto("/settings/system/storage");
  const balanced = page.getByTestId("storage-preset-balanced");
  if (input === "tap") await balanced.tap();
  else await balanced.click();
  await expect(balanced).toHaveAttribute("aria-checked", "true");
  await expect(page.getByTestId("settings-floating-save")).toHaveAttribute("data-status", "dirty");
  return { original, baseline: savedBaseline };
}

export function seedDetectedGoCache(tmpDir: string): { path: string; artifact: string } {
  const cachePath = path.join(tmpDir, ".cache", "go-build");
  const artifact = path.join(cachePath, "e2e-sparse-artifact");
  fs.mkdirSync(cachePath, { recursive: true });
  fs.closeSync(fs.openSync(artifact, "w"));
  fs.truncateSync(artifact, ABOVE_DEFAULT_LIMIT_BYTES);
  const stale = new Date(Date.now() - 2 * 60 * 60 * 1000);
  fs.utimesSync(artifact, stale, stale);
  return { path: cachePath, artifact };
}

export function seedSystemTemporaryFile(
  tmpDir: string,
  name = "fixture.txt",
): {
  root: string;
  file: string;
} {
  const root = path.join(tmpDir, "system-temporary");
  const file = path.join(root, name);
  fs.mkdirSync(root, { recursive: true });
  fs.writeFileSync(file, "system-temporary-fixture");
  return { root, file };
}

export async function mockStorageDiskCapacity(
  page: Page,
  options: {
    mainUsedPercent?: number;
    temporaryUsedPercent?: number;
    temporaryAvailableBytes?: number;
  } = {},
): Promise<void> {
  const mainUsedPercent = options.mainUsedPercent ?? 60;
  const temporaryUsedPercent = options.temporaryUsedPercent ?? 95;
  const temporaryTotalBytes = 100 * 1024 ** 3;
  const mainAvailableBytes = Math.round((temporaryTotalBytes * (100 - mainUsedPercent)) / 100);
  const temporaryAvailableBytes =
    options.temporaryAvailableBytes ??
    Math.round((temporaryTotalBytes * (100 - temporaryUsedPercent)) / 100);
  await page.route("**/api/v1/system/storage/disk", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        path: "/isolated/home",
        total_bytes: temporaryTotalBytes,
        used_bytes: temporaryTotalBytes - mainAvailableBytes,
        available_bytes: mainAvailableBytes,
        used_percent: mainUsedPercent,
        available: true,
        observed_at: "2026-09-28T10:00:00.000Z",
        temporary_roots: [
          {
            requested_path: "/isolated/tmp",
            path: "/isolated/tmp",
            aliases: [],
            total_bytes: temporaryTotalBytes,
            used_bytes: temporaryTotalBytes - temporaryAvailableBytes,
            available_bytes: temporaryAvailableBytes,
            used_percent: temporaryUsedPercent,
            available: true,
            observed_at: "2026-09-28T10:00:00.000Z",
            shared_with_home: false,
          },
        ],
      }),
    });
  });
}

export async function mockPartialSystemTemporaryOverview(page: Page, root: string): Promise<void> {
  await page.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const requestHeaders = route.request().headers();
    const response = await fetch(route.request().url(), {
      headers: {
        ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
        ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
      },
    });
    const body = JSON.parse(await response.text()) as {
      summary: Record<string, unknown> | null;
    };
    body.summary ??= {};
    body.summary.system_temporary = {
      status: "partial",
      size_bytes: 24,
      included_in_total: false,
      reason: "deadline",
      roots: [
        {
          requested_path: root,
          path: root,
          status: "partial",
          size_bytes: 24,
          skipped_count: 1,
          warnings: [
            "context deadline exceeded",
            "context deadline exceeded\ncontext deadline exceeded",
            "fixture entry could not be measured",
          ],
        },
      ],
      warnings: [
        "context deadline exceeded",
        "One fixture entry was skipped.",
        "One fixture entry was skipped.",
      ],
    };
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
}

function resolveGoCacheCleanupEligibleSize(options: {
  goCache?: number;
  goCacheCleanupEligible?: number;
}): number {
  return options.goCacheCleanupEligible ?? options.goCache ?? 7 * 1024 ** 3;
}

export function storageMaintenanceHistoryRuns(): StorageMaintenanceRun[] {
  const gib = 1024 ** 3;
  const parentChangeMessage = Array.from(
    { length: 12 },
    () => "go-cache parent changed after scan\npath_changed_or_unsafe",
  ).join("\n");
  return [
    {
      id: "history-partial",
      trigger: "scheduled",
      state: "failed",
      settings_snapshot: {
        go_cache: { allow_cleanup_while_busy: true },
      } as never,
      result: {
        go_cache: {
          result: {
            reclaimed_bytes: Math.round(10.75 * gib),
            bytes_after: Math.round(53.69 * gib),
            partial: true,
            errors: [
              "cache_parent_changed",
              "entry_delete_failed",
              "cache_parent_changed",
              "entry_delete_failed",
            ],
          },
          error: parentChangeMessage,
        },
        skipped_providers: {
          workspaces: { reason: "activity_busy" },
          quarantine: { reason: "activity_busy" },
        },
      },
      message: parentChangeMessage,
      started_at: "2026-11-03T05:54:07Z",
    },
    {
      id: "history-progress",
      trigger: "manual",
      state: "failed",
      settings_snapshot: {} as never,
      result: {
        go_cache: {
          result: {
            reclaimed_bytes: Math.round(58.04 * gib),
            bytes_after: null,
            partial: true,
            reason: "cleanup_in_progress",
            errors: ["entry_limit_reached"],
          },
          error: "entry_limit_reached",
        },
      },
      message: "go_cache: entry_limit_reached",
      started_at: "2026-11-02T23:54:07Z",
    },
    {
      id: "history-unknown",
      trigger: "manual",
      state: "failed",
      settings_snapshot: {} as never,
      result: {
        go_cache: {
          result: { reclaimed_bytes: 0, errors: ["future_code"] },
          error: "unexpected cleanup failure",
        },
      },
      message: "go_cache: unexpected cleanup failure",
      started_at: "2026-11-03T06:00:00Z",
    },
  ];
}

export function storageZeroGoCacheRun(
  options: { skippedWorkspaces?: boolean } = {},
): StorageMaintenanceRun {
  const gib = 1024 ** 3;
  const skippedWorkspaces = options.skippedWorkspaces === true;
  const measuredBytes = Math.round((skippedWorkspaces ? 19 : 24.37) * gib);
  return {
    id: skippedWorkspaces ? "history-zero-go-cache-skipped-workspaces" : "history-zero-go-cache",
    trigger: "manual",
    state: "succeeded",
    settings_snapshot: { go_cache: { max_bytes: (skippedWorkspaces ? 21 : 25) * gib } } as never,
    result: {
      go_cache: {
        result: {
          reclaimed_bytes: 0,
          bytes_before: measuredBytes,
          bytes_before_complete: true,
          bytes_after: measuredBytes,
          skipped: false,
          partial: false,
          errors: [],
        },
      },
      ...(skippedWorkspaces
        ? { skipped_providers: { workspaces: { reason: "activity_busy" } } }
        : {}),
    },
    message: "",
    started_at: "2026-12-20T18:02:00Z",
  };
}

export function storageMixedPositiveGoCacheRun(): StorageMaintenanceRun {
  const gib = 1024 ** 3;
  return {
    id: "history-mixed-positive",
    trigger: "manual",
    state: "succeeded",
    settings_snapshot: {} as never,
    result: {
      go_cache: {
        result: {
          reclaimed_bytes: 4 * gib,
          bytes_before: 33 * gib,
          bytes_after: 29 * gib,
          skipped: false,
          partial: false,
          errors: [],
        },
      },
      workspaces: {
        result: {
          reclaimed_bytes: 2 * gib,
        },
      },
    },
    message: "",
    started_at: "2026-12-20T18:04:00Z",
  };
}

export async function mockStorageMaintenanceRuns(
  page: Page,
  runs: StorageMaintenanceRun[] = storageMaintenanceHistoryRuns(),
): Promise<void> {
  await page.route("**/api/v1/system/storage/runs**", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ runs }),
    });
  });
}

type MockedCleanup = {
  id: string;
  state: "succeeded" | "failed";
  goCache: Record<string, unknown>;
  message?: string;
};

/** Accepts each submitted cleanup and finishes it with the next supplied Go-cache result. */
export async function mockStorageCleanupResults(
  page: Page,
  settings: StorageMaintenanceRun["settings_snapshot"],
  cleanups: MockedCleanup[],
): Promise<Array<Record<string, unknown>>> {
  const bodies: Array<Record<string, unknown>> = [];
  const started: StorageMaintenanceRun[] = [];
  await page.route("**/api/v1/system/storage/runs**", (route) =>
    route.fulfill({ json: { runs: started } }),
  );
  await page.route("**/api/v1/system/storage/run", async (route) => {
    const next = cleanups[bodies.length];
    bodies.push(route.request().postDataJSON());
    started.unshift({
      id: next.id,
      trigger: "manual",
      state: next.state,
      settings_snapshot: settings,
      result: { go_cache: next.goCache },
      message: next.message ?? "",
      started_at: new Date().toISOString(),
    });
    await route.fulfill({ status: 202, json: { job_id: next.id } });
  });
  for (const cleanup of cleanups) {
    await page.route(`**/api/v1/system/jobs/${cleanup.id}`, (route) =>
      route.fulfill({
        json: {
          id: cleanup.id,
          kind: "storage-cleanup",
          state: cleanup.state,
          result: { go_cache: cleanup.goCache },
          started_at: new Date().toISOString(),
        },
      }),
    );
  }
  return bodies;
}

/** One early stop, the continued run that finishes, and one real failure. */
export function storageCleanupResultJourney(): MockedCleanup[] {
  const gib = 1024 ** 3;
  return [
    {
      id: "result-incomplete",
      state: "succeeded",
      goCache: {
        result: {
          reclaimed_bytes: 30.5 * gib,
          bytes_after: 85.7 * gib,
          reason: "cleanup_time_limit",
          skipped_changed_count: 1,
          can_continue: true,
        },
      },
    },
    {
      id: "result-finished",
      state: "succeeded",
      goCache: {
        result: {
          reclaimed_bytes: 67 * gib,
          bytes_after: 18.7 * gib,
          skipped_changed_count: 2,
          can_continue: false,
        },
      },
    },
    {
      id: "result-failed",
      state: "failed",
      message: "go_cache: entry_delete_failed",
      goCache: {
        result: { reclaimed_bytes: 0, partial: true, errors: ["entry_delete_failed"] },
        error: "entry_delete_failed",
      },
    },
  ];
}

export function storageBarsSnapshot(
  options: {
    workspaces?: number;
    database?: number;
    databaseBackups?: number;
    quarantine?: number;
    systemTemporary?: number;
    goCache?: number;
    goCacheCleanupEligible?: number;
    goCacheWarning?: string;
    unmanagedGoCache?: number;
    temporaryArtifacts?: number;
    managedContainers?: number;
    imageLayers?: number;
    buildCache?: number;
    unusedImages?: number;
  } = {},
): Record<string, unknown> {
  return {
    workspaces: {
      total_bytes: options.workspaces ?? 8 * 1024 ** 3,
      active_bytes: 0,
      candidate_bytes: 0,
    },
    go_cache: {
      path: "/data/cache/go-build",
      size_bytes: options.goCache ?? 7 * 1024 ** 3,
      cleanup_eligible_size_bytes: resolveGoCacheCleanupEligibleSize(options),
      owned: true,
      unmanaged_path: "/data/home/.cache/go-build",
      unmanaged_size_bytes: options.unmanagedGoCache ?? 6 * 1024 ** 3,
      warning: options.goCacheWarning,
    },
    quarantine: { available: true, count: 1, size_bytes: options.quarantine ?? 5 * 1024 ** 3 },
    temporary_artifacts: {
      available: true,
      total_count: 1,
      total_bytes: options.temporaryArtifacts ?? 4 * 1024 ** 3,
      active_count: 0,
      active_bytes: 0,
      protected_count: 0,
      protected_bytes: 0,
      stale_count: 1,
      stale_bytes: options.temporaryArtifacts ?? 4 * 1024 ** 3,
      skipped_count: 0,
    },
    system_temporary: {
      status: "partial",
      size_bytes: options.systemTemporary ?? 3 * 1024 ** 3,
      included_in_total: false,
      reason: "deadline",
      roots: [],
    },
    docker: {
      available: true,
      managed_container_count: 1,
      managed_container_bytes: options.managedContainers ?? 2 * 1024 ** 3,
      image_layer_bytes: options.imageLayers ?? 1 * 1024 ** 3,
      build_cache_bytes: options.buildCache ?? 512 * 1024 ** 2,
      unused_image_bytes: options.unusedImages ?? 256 * 1024 ** 2,
    },
    database: {
      status: "measured",
      size_bytes: options.database ?? 10 * 1024 ** 3,
      path: "/data/kandev.db",
      included_in_total: true,
    },
    database_backups: {
      status: "measured",
      size_bytes: options.databaseBackups ?? 9 * 1024 ** 3,
      path: "/data/backups",
      included_in_total: true,
    },
  };
}

export async function mockStorageAnalysisBarsOverview(page: Page): Promise<{
  setSnapshot: (snapshot: Record<string, unknown>) => void;
  setRefreshDueAt: (refreshDueAt: string | null) => void;
  holdNextOverviewRefresh: () => {
    started: Promise<void>;
    release: () => void;
  };
}> {
  let snapshot = storageBarsSnapshot();
  let refreshDueAtOverride: string | null | undefined;
  let analysisJobId = 0;
  let heldRefresh: {
    resolveStarted: () => void;
    released: Promise<void>;
  } | null = null;
  await page.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const requestHeaders = route.request().headers();
    const response = await fetch(route.request().url(), {
      headers: {
        ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
        ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
      },
    });
    const body = JSON.parse(await response.text()) as {
      analyzed_at?: string | null;
      analysis?: Record<string, unknown> | null;
      summary?: Record<string, unknown> | null;
    };
    const analyzedAt = new Date().toISOString();
    body.summary = snapshot;
    body.analyzed_at = analyzedAt;
    body.analysis = {
      ...body.analysis,
      state: "ready",
      completed_at: analyzedAt,
      duration_ms: 100,
      stale: false,
      error: null,
      partial_summary: null,
      ...(refreshDueAtOverride !== undefined ? { refresh_due_at: refreshDueAtOverride } : {}),
    };
    if (heldRefresh) {
      const refresh = heldRefresh;
      heldRefresh = null;
      refresh.resolveStarted();
      await refresh.released;
    }
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
  await page.route("**/api/v1/system/storage/analyze", async (route) => {
    analysisJobId += 1;
    const jobId = `storage-bars-analysis-${analysisJobId}`;
    await route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({ job_id: jobId }),
    });
  });
  await page.route("**/api/v1/system/jobs/storage-bars-analysis-*", async (route) => {
    const jobId = new URL(route.request().url()).pathname.split("/").at(-1) ?? "";
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        id: jobId,
        kind: "storage-analysis",
        state: "succeeded",
        started_at: new Date().toISOString(),
      }),
    });
  });
  return {
    setSnapshot: (nextSnapshot) => (snapshot = nextSnapshot),
    setRefreshDueAt: (nextRefreshDueAt) => (refreshDueAtOverride = nextRefreshDueAt),
    holdNextOverviewRefresh: () => {
      let resolveStarted!: () => void;
      let resolveRelease!: () => void;
      const started = new Promise<void>((resolve) => {
        resolveStarted = resolve;
      });
      const released = new Promise<void>((resolve) => {
        resolveRelease = resolve;
      });
      heldRefresh = { resolveStarted, released };
      return { started, release: resolveRelease };
    },
  };
}

export async function mockTemporaryArtifactOverview(page: Page): Promise<void> {
  await page.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    // Fetch outside Playwright's route response lifecycle. The managed E2E
    // runner can dispose a route.fetch() response while a page navigation is
    // still settling, which makes response.body() intermittently unavailable.
    const requestHeaders = route.request().headers();
    const response = await fetch(route.request().url(), {
      headers: {
        ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
        ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
      },
    });
    const body = JSON.parse(await response.text()) as {
      capabilities: Record<string, unknown>;
      summary: Record<string, unknown> | null;
    };
    body.capabilities.temporary_artifacts_available = true;
    body.summary ??= {};
    body.summary.temporary_artifacts = {
      available: true,
      total_count: 3,
      total_bytes: 48 * 1024 * 1024,
      active_count: 1,
      active_bytes: 16 * 1024 * 1024,
      protected_count: 1,
      protected_bytes: 16 * 1024 * 1024,
      stale_count: 1,
      stale_bytes: 16 * 1024 * 1024,
      skipped_count: 0,
    };
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
}

export async function mockTemporaryEntryBreakdown(page: Page): Promise<void> {
  await page.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const requestHeaders = route.request().headers();
    const response = await fetch(route.request().url(), {
      headers: {
        ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
        ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
      },
    });
    const body = JSON.parse(await response.text()) as {
      capabilities: Record<string, unknown>;
      summary: Record<string, unknown> | null;
    };
    body.capabilities.temporary_artifacts_available = true;
    body.summary ??= {};
    body.summary.system_temporary = {
      status: "partial",
      size_bytes: 1_200_000_000,
      included_in_total: false,
      issues: [
        {
          code: "permission_denied",
          count: 2,
          sample_paths: ["/tmp/systemd-private-3f1c", "/tmp/systemd-private-77ab"],
        },
      ],
      roots: [
        {
          requested_path: "/isolated/tmp",
          path: "/isolated/tmp",
          status: "partial",
          size_bytes: 1_200_000_000,
          issues: [
            {
              code: "permission_denied",
              count: 2,
              sample_paths: ["/tmp/systemd-private-3f1c", "/tmp/systemd-private-77ab"],
            },
          ],
          breakdown: {
            status: "partial",
            entries: [
              {
                name: "build-output",
                kind: "directory",
                size_bytes: 900_000_000,
                completeness: "measured",
                ownership: "untracked",
              },
              {
                name: "active-profile",
                kind: "directory",
                completeness: "partial",
                ownership: "unknown",
              },
            ],
            other_observed_bytes: 100_000,
            other_observed_count: 5,
          },
        },
      ],
    };
    body.summary.temporary_artifacts = {
      available: true,
      total_count: 3,
      total_bytes: 128 * 1024 ** 2,
      active_count: 1,
      active_bytes: 32 * 1024 ** 2,
      protected_count: 1,
      protected_bytes: 32 * 1024 ** 2,
      stale_count: 1,
      stale_bytes: 64 * 1024 ** 2,
      skipped_count: 0,
    };
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
}

type DatabaseFootprintStatus = "measured" | "unavailable" | "not_applicable";

type DatabaseStorageBody = {
  analysis?: Record<string, unknown> | null;
  analyzed_at?: string | null;
  summary?: Record<string, unknown> | null;
};

async function readDatabaseStorageRoute(route: Route): Promise<{
  response: Response;
  body: DatabaseStorageBody;
} | null> {
  if (route.request().method() !== "GET") {
    await route.continue();
    return null;
  }
  const requestHeaders = route.request().headers();
  const response = await fetch(route.request().url(), {
    headers: {
      ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
      ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
    },
  });
  return {
    response,
    body: JSON.parse(await response.text()) as DatabaseStorageBody,
  };
}

function databaseMeasurement(
  status: DatabaseFootprintStatus,
  sizeBytes: number,
  resourcePath: string,
): Record<string, unknown> {
  if (status === "measured") {
    return {
      status,
      size_bytes: sizeBytes,
      path: resourcePath,
      included_in_total: true,
    };
  }
  return {
    status,
    included_in_total: false,
    reason: status === "unavailable" ? "measurement_failed" : "unsupported_driver",
  };
}

function updateDatabaseStorageBody(
  body: DatabaseStorageBody,
  options: {
    databasePath?: string;
    backupPath?: string;
    databaseBytes?: number;
    backupBytes?: number;
    databaseStatus: DatabaseFootprintStatus;
    backupStatus: DatabaseFootprintStatus;
  },
): void {
  const databaseBytes = options.databaseBytes ?? 8 * 1024 ** 3;
  const backupBytes = options.backupBytes ?? 3 * 1024 ** 3;
  const analyzedAt = new Date().toISOString();
  const summary = body.summary ?? {};
  body.summary = {
    ...summary,
    database: databaseMeasurement(
      options.databaseStatus,
      databaseBytes,
      options.databasePath ?? "/var/lib/kandev/kandev.db",
    ),
    database_backups: databaseMeasurement(
      options.backupStatus,
      backupBytes,
      options.backupPath ?? "/var/lib/kandev/backups",
    ),
  };
  const analysis = body.analysis ?? {};
  const currentProgress = (analysis.progress ?? {}) as Record<string, unknown>;
  const currentSources = (currentProgress.sources ?? {}) as Record<string, unknown>;
  body.analysis = {
    ...analysis,
    state: "ready",
    completed_at: analyzedAt,
    duration_ms: 100,
    cache_ttl_seconds: 900,
    refresh_due_at: new Date(Date.now() + 15 * 60 * 1000).toISOString(),
    stale: false,
    error: null,
    progress: {
      ...currentProgress,
      completed_sources: 8,
      total_sources: 8,
      sources: {
        ...currentSources,
        database: {
          state: "ready",
          completed_items: 1,
          bytes_scanned: databaseBytes,
        },
        database_backups: {
          state: "ready",
          completed_items: 1,
          bytes_scanned: backupBytes,
        },
      },
    },
    partial_summary: null,
  };
  body.analyzed_at = analyzedAt;
}

export async function mockDatabaseFootprintOverview(
  page: Page,
  options: {
    databasePath?: string;
    backupPath?: string;
    databaseBytes?: number;
    backupBytes?: number;
    databaseStatus?: DatabaseFootprintStatus;
    backupStatus?: DatabaseFootprintStatus;
  } = {},
): Promise<void> {
  await page.route("**/api/v1/system/storage", async (route) => {
    const routed = await readDatabaseStorageRoute(route);
    if (!routed) return;
    const { response, body } = routed;
    const databaseStatus = options.databaseStatus ?? "measured";
    const backupStatus = options.backupStatus ?? "measured";
    updateDatabaseStorageBody(body, {
      ...options,
      databaseStatus,
      backupStatus,
    });
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
}

export async function mockProgressiveStorageOverview(page: Page): Promise<{
  complete: () => void;
}> {
  let completed = false;
  await page.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const requestHeaders = route.request().headers();
    const response = await fetch(route.request().url(), {
      headers: {
        ...(requestHeaders.accept ? { accept: requestHeaders.accept } : {}),
        ...(requestHeaders.cookie ? { cookie: requestHeaders.cookie } : {}),
      },
    });
    const body = JSON.parse(await response.text()) as {
      analysis?: unknown;
      analyzed_at?: string | null;
      capabilities?: Record<string, unknown>;
      summary?: Record<string, unknown> | null;
    };
    const startedAt = new Date(Date.now() - 1200).toISOString();
    const completedAt = new Date(Date.now()).toISOString();
    const refreshDueAt = new Date(Date.now() + 15 * 60 * 1000).toISOString();
    const sourceProgress = {
      workspaces: {
        state: "ready",
        completed_items: 3,
        total_items: 3,
        bytes_scanned: 2 * 1024 ** 3,
      },
      go_cache: {
        state: "ready",
        completed_items: 4,
        total_items: 4,
        bytes_scanned: 3 * 1024 ** 3,
      },
      quarantine: { state: "ready", completed_items: 1, total_items: 1, bytes_scanned: 1024 },
      temporary_artifacts: {
        state: "ready",
        completed_items: 1,
        total_items: 1,
        bytes_scanned: 1024,
      },
      docker: { state: "ready", completed_items: 1, total_items: 1, bytes_scanned: 1024 },
      database: {
        state: "ready",
        completed_items: 1,
        total_items: 1,
        bytes_scanned: 5 * 1024 ** 3,
      },
      database_backups: {
        state: "ready",
        completed_items: 1,
        total_items: 1,
        bytes_scanned: 3 * 1024 ** 3,
      },
      system_temporary: {
        state: "ready",
        completed_items: 1,
        total_items: 1,
        bytes_scanned: 1024,
      },
    };
    body.analysis = completed
      ? {
          generation: 901,
          state: "ready",
          started_at: startedAt,
          completed_at: completedAt,
          duration_ms: 1200,
          cache_ttl_seconds: 900,
          refresh_due_at: refreshDueAt,
          stale: false,
          error: null,
          progress: { completed_sources: 8, total_sources: 8, sources: sourceProgress },
          partial_summary: null,
        }
      : {
          generation: 901,
          state: "scanning",
          started_at: startedAt,
          completed_at: null,
          duration_ms: null,
          cache_ttl_seconds: 900,
          refresh_due_at: null,
          stale: false,
          error: null,
          progress: {
            completed_sources: 1,
            total_sources: 8,
            sources: {
              ...sourceProgress,
              go_cache: {
                state: "scanning",
                completed_items: 1,
                total_items: 4,
                bytes_scanned: 10,
              },
              quarantine: { state: "pending", completed_items: 0, bytes_scanned: 0 },
              temporary_artifacts: { state: "pending", completed_items: 0, bytes_scanned: 0 },
              docker: { state: "pending", completed_items: 0, bytes_scanned: 0 },
              database: { state: "pending", completed_items: 0, bytes_scanned: 0 },
              database_backups: { state: "pending", completed_items: 0, bytes_scanned: 0 },
              system_temporary: { state: "pending", completed_items: 0, bytes_scanned: 0 },
            },
          },
          partial_summary: {
            workspaces: {
              total_bytes: 2 * 1024 ** 3,
              active_bytes: 1 * 1024 ** 3,
              candidate_bytes: 1 * 1024 ** 3,
            },
          },
        };
    body.summary = completed
      ? {
          workspaces: {
            total_bytes: 4 * 1024 ** 3,
            active_bytes: 1 * 1024 ** 3,
            candidate_bytes: 2 * 1024 ** 3,
          },
          go_cache: {
            path: "/data/cache/go-build",
            size_bytes: 3 * 1024 ** 3,
            owned: true,
            enabled: false,
          },
          quarantine: { available: true, count: 1, size_bytes: 1024 },
          temporary_artifacts: {
            available: true,
            total_count: 1,
            total_bytes: 1024,
            active_count: 1,
            active_bytes: 1024,
            protected_count: 1,
            protected_bytes: 1024,
            stale_count: 0,
            stale_bytes: 0,
            skipped_count: 0,
          },
          docker: {
            available: false,
            build_cache_bytes: 0,
            image_layer_bytes: 0,
            unused_image_bytes: 0,
            managed_container_count: 0,
            managed_container_bytes: 0,
          },
          database: {
            status: "measured",
            size_bytes: 5 * 1024 ** 3,
            path: "/data/kandev.db",
            included_in_total: true,
          },
          database_backups: {
            status: "measured",
            size_bytes: 3 * 1024 ** 3,
            path: "/data/backups",
            included_in_total: true,
          },
          system_temporary: {
            status: "measured",
            size_bytes: 1024,
            included_in_total: false,
            reason: "informational_overlap",
            roots: [
              {
                requested_path: "/data/tmp",
                path: "/data/tmp",
                status: "measured",
                size_bytes: 1024,
              },
            ],
          },
        }
      : null;
    body.analyzed_at = completed ? completedAt : null;
    await route.fulfill({
      status: response.status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
  return { complete: () => (completed = true) };
}

export async function openAllDiskUsage(page: Page): Promise<void> {
  const toggle = page.getByTestId("storage-all-disk-usage");
  await expect(toggle).toBeVisible();
  if ((await toggle.getAttribute("aria-expanded")) !== "true") {
    await toggle.click();
  }
  await expect(page.getByTestId("storage-overview-card")).toBeVisible();
}

export async function openStorageRule(page: Page, rule: string): Promise<void> {
  const trigger = page.getByTestId(`storage-rule-${rule}-trigger`);
  await trigger.scrollIntoViewIfNeeded();
  if ((await trigger.getAttribute("aria-expanded")) !== "true") {
    await trigger.click();
  }
  await expect(page.getByTestId(`storage-rule-${rule}-content`)).toBeVisible();
}

export async function storageSwitchPaint(locator: Locator) {
  return locator.evaluate((element) => {
    const root = window.getComputedStyle(element);
    const track = window.getComputedStyle(element, "::before");
    const thumb = element.querySelector<HTMLElement>("[data-slot='switch-thumb']");
    const rootBackgroundAlpha = (() => {
      const canvas = document.createElement("canvas");
      const context = canvas.getContext("2d");
      if (!context || !CSS.supports("color", root.backgroundColor)) return null;
      context.fillStyle = root.backgroundColor;
      context.fillRect(0, 0, 1, 1);
      return context.getImageData(0, 0, 1, 1).data[3];
    })();
    return {
      rootBackgroundAlpha,
      trackBackground: track.backgroundColor,
      trackContent: track.content,
      trackWidth: track.width,
      trackHeight: track.height,
      trackLeft: track.left,
      thumbWidth: thumb ? window.getComputedStyle(thumb).width : null,
      thumbHeight: thumb ? window.getComputedStyle(thumb).height : null,
      targetWidth: element.getBoundingClientRect().width,
      targetHeight: element.getBoundingClientRect().height,
    };
  });
}

export async function openStorageReview(
  page: Page,
  invoker = "storage-review-open",
): Promise<void> {
  const trigger = page.getByTestId(invoker);
  await trigger.scrollIntoViewIfNeeded();
  await trigger.click();
  const dialog = page.getByTestId("storage-review-dialog");
  const drawer = page.getByTestId("storage-review-drawer");
  await expect(dialog.or(drawer)).toBeVisible();
}

export async function reviewOverlay(page: Page) {
  const dialog = page.getByTestId("storage-review-dialog");
  return (await dialog.count()) > 0 ? dialog : page.getByTestId("storage-review-drawer");
}

export async function confirmStorageReview(page: Page): Promise<void> {
  const overlay = await reviewOverlay(page);
  await overlay.getByTestId("storage-review-confirm").click();
}

async function activateReviewControl(locator: Locator, activation: "click" | "tap"): Promise<void> {
  if (activation === "tap") await locator.tap();
  else await locator.click();
}

async function selectReviewResources(
  overlay: Locator,
  resources: string[],
  activation: "click" | "tap",
): Promise<void> {
  for (const id of resources) {
    const option = overlay.getByTestId(`storage-review-option-${id}`);
    await expect(option).toBeVisible();
    await expect(option).toBeEnabled();
    if (!(await option.isChecked())) await activateReviewControl(option, activation);
    await expect(option).toBeChecked();
  }
  const checkboxes = overlay.locator('[data-testid^="storage-review-option-"]');
  for (let index = 0; index < (await checkboxes.count()); index += 1) {
    const option = checkboxes.nth(index);
    const testId = (await option.getAttribute("data-testid")) ?? "";
    const id = testId.replace("storage-review-option-", "");
    if (resources.includes(id)) continue;
    if ((await option.isChecked()) && (await option.isEnabled())) {
      await activateReviewControl(option, activation);
      await expect(option).not.toBeChecked();
    }
  }
}

/** Selects exact resources in the review and handles a force-available busy response. */
export async function submitStorageReviewFor(
  page: Page,
  resources: string[],
  activation: "click" | "tap" = "click",
): Promise<void> {
  const deadline = Date.now() + 120_000;
  while (Date.now() < deadline) {
    if (!(await (await reviewOverlay(page)).isVisible().catch(() => false))) {
      await openStorageReview(page);
    }
    const overlay = await reviewOverlay(page);
    await selectReviewResources(overlay, resources, activation);
    const confirm = overlay.getByTestId("storage-review-confirm");
    await expect(confirm).toBeEnabled();
    const responsePromise = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/api/v1/system/storage/run",
    );
    await activateReviewControl(confirm, activation);
    const response = await responsePromise;
    if (response.status() === 202) {
      await expect(overlay.getByTestId("storage-review-result")).toBeVisible({ timeout: 60_000 });
      return;
    }
    expect(response.status()).toBe(409);
    await expect(overlay.getByTestId("storage-review-busy")).toBeVisible();
    const runAnyway = overlay.getByTestId("storage-review-run-anyway");
    if (await runAnyway.isVisible().catch(() => false)) {
      const forceResponsePromise = page.waitForResponse(
        (next) =>
          next.request().method() === "POST" &&
          new URL(next.url()).pathname === "/api/v1/system/storage/run",
      );
      await activateReviewControl(runAnyway, activation);
      const forceResponse = await forceResponsePromise;
      if (forceResponse.status() === 202) {
        await expect(overlay.getByTestId("storage-review-result")).toBeVisible({ timeout: 60_000 });
        return;
      }
      expect(forceResponse.status()).toBe(409);
    }
    await activateReviewControl(overlay.getByTestId("storage-review-cancel"), activation);
    await expect(overlay).toBeHidden();
    await expect
      .poll(
        async () => {
          const active = await page.request.get(
            new URL("/api/v1/system/storage/runs?limit=50", page.url()).toString(),
          );
          const { runs } = (await active.json()) as { runs: Array<{ state: string }> };
          return runs.some((run) => run.state === "queued" || run.state === "running");
        },
        { timeout: 60_000, message: "Wait for active storage cleanup before retrying" },
      )
      .toBe(false);
  }
  throw new Error("Storage review remained busy and was not accepted within 120 seconds");
}
