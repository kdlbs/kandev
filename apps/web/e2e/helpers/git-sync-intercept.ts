import type { Page, Route } from "@playwright/test";
import type { WorkflowSyncConfig } from "../../lib/types/workflow-sync";

/**
 * Browser-level interception for the generic git sync journeys.
 *
 * The sync E2E suites serve the sync APIs from fixtures instead of a real
 * git host: the journeys prove the browser contract (save payloads,
 * write-only credential redaction, sync statuses) deterministically, while
 * the backend mechanics stay owned by the handler tests. The fixtures mirror
 * the API contract:
 *
 * - GET config: 204 until a save lands, then the saved config;
 * - POST config: Workflow Sync stores and returns it; Prompt Sync also runs
 *   one sync and returns the `{ config, result }` run response;
 * - POST sync: returns `{ config, result, error? }` with the sync outcome;
 * - POST check (Prompt Sync only): no conflicts, so saving proceeds.
 *
 * The git credential follows the write-only contract: a save payload without
 * credential keys keeps the stored credential, and a payload with the keys
 * sets or clears it from their values.
 */

const WORKFLOW_CONFIG_PATH = /\/api\/v1\/workflow-sync\/config(\?|$)/;
const WORKFLOW_SYNC_PATH = /\/api\/v1\/workflow-sync\/sync(\?|$)/;
const PROMPT_CONFIG_PATH = /\/api\/v1\/prompt-sync\/config(\?|$)/;
const PROMPT_CHECK_PATH = /\/api\/v1\/prompt-sync\/check(\?|$)/;
const PROMPT_SYNC_PATH = /\/api\/v1\/prompt-sync\/sync(\?|$)/;

export type GitSyncInterceptOptions = {
  /** Result served by the sync endpoints; defaults to an empty successful run. */
  syncResult?: Record<string, unknown>;
  /** Error served with the sync responses, mirroring failed-sync semantics. */
  syncError?: string;
};

export type GitSyncIntercept = {
  /** POST config payloads in arrival order; save-payload assertions read these. */
  savePayloads: Array<Record<string, unknown>>;
  /** Pre-save check requests served (Prompt Sync). */
  checkCount: number;
  /** Sync runs served, counting save-time syncs and Sync now alike. */
  syncCount: number;
};

type SyncService = {
  configPath: RegExp;
  syncPath: RegExp;
  /** True for Prompt Sync: its save also runs one sync. */
  syncOnSave: boolean;
  /** True for Prompt Sync: it checks the draft source before saving. */
  checkPath?: RegExp;
  /** Where the saved config takes its workspace_id from. */
  workspaceFrom: "query" | "body";
};

const EMPTY_RESULT = { created: [], updated: [], deleted: [], warnings: [], unchanged: true };

function gitConfigFrom(
  workspaceId: string,
  payload: Record<string, unknown>,
  previous: WorkflowSyncConfig | null,
): WorkflowSyncConfig {
  const now = new Date().toISOString();
  // Credential keys absent means "keep the stored credential"; keys present
  // set or clear it from their values — the backend semantics the form's
  // omission rule relies on.
  const credentialTouched = "git_username" in payload || "git_token" in payload;
  return {
    workspace_id: workspaceId,
    provider: "git",
    repo_owner: "",
    repo_name: "",
    project_path: "",
    repo_url: String(payload.repo_url ?? ""),
    git_credential_configured: credentialTouched
      ? Boolean(payload.git_username || payload.git_token)
      : (previous?.git_credential_configured ?? false),
    branch: String(payload.branch ?? "main"),
    path: String(payload.path ?? ".kandev/workflows"),
    interval_seconds: Number(payload.interval_seconds ?? 300),
    poll_enabled: payload.poll_enabled !== false,
    last_ok: false,
    created_at: now,
    updated_at: now,
  };
}

function interceptSyncService(
  page: Page,
  service: SyncService,
  options: GitSyncInterceptOptions,
): GitSyncIntercept {
  const intercept: GitSyncIntercept = { savePayloads: [], checkCount: 0, syncCount: 0 };
  let saved: WorkflowSyncConfig | null = null;

  const serveJson = (route: Route, body: unknown) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

  const runSync = (config: WorkflowSyncConfig): WorkflowSyncConfig => {
    const warnings = options.syncResult?.warnings;
    return {
      ...config,
      last_synced_at: new Date().toISOString(),
      last_ok: !options.syncError,
      last_error: options.syncError,
      last_warnings: Array.isArray(warnings) ? (warnings as string[]) : [],
    };
  };

  const serveRunResponse = (route: Route) =>
    serveJson(route, {
      config: saved,
      result: options.syncResult ?? EMPTY_RESULT,
      error: options.syncError,
    });

  page.route(service.configPath, (route) => {
    const request = route.request();
    if (request.method() === "GET") {
      return saved ? serveJson(route, saved) : route.fulfill({ status: 204 });
    }
    if (request.method() !== "POST") return route.fulfill({ status: 405 });
    const payload: Record<string, unknown> = request.postData()
      ? (JSON.parse(request.postData()!) as Record<string, unknown>)
      : {};
    intercept.savePayloads.push(payload);
    const workspaceId =
      service.workspaceFrom === "query"
        ? (new URL(request.url()).searchParams.get("workspace_id") ?? "")
        : String(payload.workspace_id ?? "");
    saved = gitConfigFrom(workspaceId, payload, saved);
    if (service.syncOnSave) {
      // Prompt Sync's save runs one sync and returns the run response.
      intercept.syncCount += 1;
      saved = runSync(saved);
      return serveRunResponse(route);
    }
    return serveJson(route, saved);
  });

  if (service.checkPath) {
    page.route(service.checkPath, (route) => {
      intercept.checkCount += 1;
      return serveJson(route, { conflicts: [], warnings: [] });
    });
  }

  page.route(service.syncPath, (route) => {
    if (!saved) {
      return route.fulfill({
        status: 404,
        contentType: "application/json",
        body: JSON.stringify({ error: "no sync configuration" }),
      });
    }
    intercept.syncCount += 1;
    saved = runSync(saved);
    return serveRunResponse(route);
  });

  return intercept;
}

export function interceptWorkflowSyncGit(
  page: Page,
  options: GitSyncInterceptOptions = {},
): GitSyncIntercept {
  return interceptSyncService(
    page,
    {
      configPath: WORKFLOW_CONFIG_PATH,
      syncPath: WORKFLOW_SYNC_PATH,
      syncOnSave: false,
      workspaceFrom: "query",
    },
    options,
  );
}

export function interceptPromptSyncGit(
  page: Page,
  options: GitSyncInterceptOptions = {},
): GitSyncIntercept {
  return interceptSyncService(
    page,
    {
      configPath: PROMPT_CONFIG_PATH,
      syncPath: PROMPT_SYNC_PATH,
      syncOnSave: true,
      checkPath: PROMPT_CHECK_PATH,
      workspaceFrom: "body",
    },
    options,
  );
}
