/**
 * TS mirror of the plugin registration types in
 * apps/backend/internal/plugins/manifest/manifest.go and
 * apps/backend/internal/plugins/store/store.go. Field names are snake_case
 * to match the backend JSON tags verbatim (no camelCase transform layer —
 * see lib/api/client.ts fetchJson).
 */

import type { BackendMessage } from "./backend-message";

export type PluginBackendMessageMap = {
  "plugin.ui_only_changed": BackendMessage<"plugin.ui_only_changed", Record<string, never>>;
  "plugin.themes_changed": BackendMessage<
    "plugin.themes_changed",
    { boot_id: string; revision: number }
  >;
  "plugin.sidebar-grouping.updated": BackendMessage<
    "plugin.sidebar-grouping.updated",
    {
      catalog?: boolean;
      plugin_id?: string;
      workspace_id?: string;
    }
  >;
};

export type PluginStatus = "registered" | "active" | "error" | "disabled" | "uninstalled";

export interface PluginCapabilities {
  events?: string[];
  api_read?: string[];
  api_write?: string[];
  state?: boolean;
  secrets?: boolean;
}

export interface PluginWebhook {
  key: string;
  description?: string;
  method?: string;
  /** API v1 defaults to "public" for compatibility. API v2 defaults to
   * "authenticated", requiring a caller identity (session or PAT). Explicit
   * values override either default. See docs/public/plugins-manifest.md. */
  access?: "public" | "authenticated";
  max_body_bytes?: number;
}

export interface PluginSidebarGrouping {
  id: string;
  label: string;
  label_key?: string;
  action: string;
}

export interface PluginUIPage {
  key: string;
  title: string;
  path: string;
  surface: string;
}

/**
 * A single keyboard shortcut a plugin's UI bundle wants kandev to register
 * and dispatch on its behalf. `id` is plugin-local (unique within the
 * plugin, not globally); `default` is a combo like "mod+shift+k" ("mod"
 * resolves to Cmd on macOS, Ctrl elsewhere). Only meaningful alongside
 * `bundle` — the backend rejects keybindings declared without one.
 */
export interface PluginKeybinding {
  id: string;
  default: string;
  description: string;
  /**
   * Lets this binding fire while an input, textarea or contenteditable has
   * focus. Off by default so a plugin cannot shadow ordinary typing; the
   * backend only accepts it on a combo carrying a ctrl/cmd/mod/alt modifier.
   */
  allow_in_editor?: boolean;
}

export interface PluginFileViewerDeclaration {
  read_mode?: "range";
  id: string;
  title: string;
  extensions: string[];
}

export interface PluginUISection {
  file_viewers?: PluginFileViewerDeclaration[];
  pages?: PluginUIPage[];
  bundle?: string;
  styles?: string[];
  keybindings?: PluginKeybinding[];
}

/**
 * A stored, installed plugin, as returned by GET/PATCH /api/plugins/... and
 * by POST /api/plugins/install. Installation is package-based (tarball URL
 * or upload) — there is no base_url/endpoints registration and no
 * api_key/webhook_secret credential pair (see docs/plans/plugins/GRPC-CONTRACT.md
 * §6-§7). `ui.bundle` is a package-relative path like "ui/bundle.js"; the
 * bundle is always served by kandev from the extracted package dir at
 * /api/plugins/{id}/bundle regardless of that path.
 */
export interface PluginRecord {
  package_kind?: "ui-only";
  installation_id?: string;
  distribution?: { schema_version: number; kind: "theme" | "canvas" };
  id: string;
  api_version: number;
  version: string;
  display_name: string;
  description: string;
  author: string;
  categories: string[];
  /**
   * Optional URL to the plugin's source repository, declared by the author in
   * the manifest (`repo_url`). Rendered as a guarded "Repo" link in the plugin
   * list and detail; omitted when the plugin declares none. The backend
   * enforces an http(s) scheme at registration, but the UI guards again.
   */
  repo_url?: string;
  capabilities: PluginCapabilities;
  /** Manifest-owned repository providers, serialized by the plugin API. */
  repository_providers?: string[];
  /** Manifest-owned source-issue tracker providers, serialized by the plugin API. */
  source_issue_providers?: string[];
  webhooks?: PluginWebhook[];
  sidebar_groupings?: PluginSidebarGrouping[];
  config_schema?: Record<string, unknown>;
  ui?: PluginUISection;
  status: PluginStatus;
  /** Absolute path the package was extracted to: ~/.kandev/plugins/<id>/<version>/ */
  install_path: string;
  installed_at: string;
  /** Crash-restart attempts since install (health-check backoff counter). */
  restart_count: number;
  /** Host-managed, bounded single-line diagnostic for the last failure. */
  last_error?: string | null;
  /** UTC timestamp of the last host-managed failure diagnostic. */
  last_error_at?: string | null;
  last_health_check?: string | null;
  /**
   * Per-plugin auto-update override. Tri-state: `null`/`undefined` means
   * "inherit the instance-wide default" (see PluginSettings.auto_update_default),
   * `true` forces auto-update on for this plugin, `false` forces it off — either
   * override wins over the global default. Mirrors store.Record.AutoUpdate
   * (`auto_update`, omitempty), so an absent field decodes as "inherit".
   */
  auto_update?: boolean | null;
  /**
   * Admin-managed plain-HTTP repository transport opt-in for this plugin's
   * providers while the plugin is active. Absent/false keeps this plugin's
   * repository clone URLs HTTPS-only; other plugins keep their own policy.
   */
  allow_insecure_http?: boolean;
}

/**
 * Instance-wide plugin preferences, as returned by GET/PUT
 * /api/plugins/settings. Mirrors plugins.Settings
 * (apps/backend/internal/plugins/settings_store.go).
 */
export interface PluginSettings {
  /**
   * When true, every installed plugin without a per-plugin override
   * (PluginRecord.auto_update) is auto-updated in the background. Defaults to
   * false — auto-update is strictly opt-in.
   */
  auto_update_default: boolean;
}

export type PluginCapabilityApprovalState = "active" | "revoked";

export interface PluginCapabilityApproval {
  installation_id: string;
  workspace_id: string;
  revision: number;
  manifest_digest: string;
  capability_ids: string[];
  state: PluginCapabilityApprovalState;
  human_actor: string;
  human_policy_version: string;
  created_at: string;
  updated_at: string;
}

export interface PluginCapabilityApprovalEvent {
  audit_id: string;
  installation_id: string;
  workspace_id: string;
  before_revision: number;
  after_revision: number;
  before_digest: string;
  after_digest: string;
  actor: string;
  reason: string;
  type: "grant" | "narrow" | "revoke" | "upgrade_review";
  observed_at: string;
}

export interface PluginCapabilityApprovalContext {
  installation_id: string;
  workspace_id: string;
  manifest_digest: string;
  declared_capability_ids: string[];
  approval: PluginCapabilityApproval | null;
  audit_events: PluginCapabilityApprovalEvent[];
  requires_review: boolean;
}

export interface UpdatePluginCapabilityApprovalInput {
  workspace_id: string;
  expected_revision: number;
  manifest_digest: string;
  capability_ids: string[];
  reason: string;
  audit_id: string;
}

export interface RevokePluginCapabilityApprovalInput {
  workspace_id: string;
  expected_revision: number;
  reason: string;
  audit_id: string;
}

/** One external account linked to a Kandev user through a plugin
 * installation (backend plugins.IdentityLinkDTO). */
export interface PluginIdentityLink {
  id: string;
  provider: string;
  subject: string;
  display_name: string;
  user_id: string;
  user_display_name: string;
  created_at: string;
}

/** A single-use link code the external surface redeems within ten minutes. */
export interface PluginIdentityLinkCode {
  code: string;
  expires_at: string;
}

/**
 * Derived install state of a marketplace catalog entry relative to what is
 * installed locally. Mirrors marketplace.InstallState
 * (apps/backend/internal/plugins/marketplace/types.go).
 */
export type MarketplaceInstallState = "available" | "installed" | "update_available";

export interface MarketplacePreview {
  url: string;
  alt: string;
}

export interface MarketplacePermissions {
  reads?: string[];
  writes?: string[];
  events?: string[];
  shared_state?: boolean;
  external_origins?: string[];
}

/**
 * One plugin in the marketplace catalog: the published index entry annotated
 * with the source it came from and its install state. Mirrors
 * marketplace.CatalogEntry.
 */
export interface MarketplaceEntry {
  file_extensions?: string[];
  id: string;
  kind?: "plugin" | "canvas" | "theme";
  name: string;
  description: string;
  author: string;
  categories: string[];
  /** Absolute URL to the plugin's icon; empty when it ships none. */
  icon_url: string;
  repo_url: string;
  version: string;
  min_kandev_version: string;
  license?: string;
  package_url: string;
  package_sha256: string;
  previews?: MarketplacePreview[];
  changelog?: unknown;
  permissions?: MarketplacePermissions;
  /** Null when the registry couldn't read the repo's star count. */
  stars: number | null;
  updated_at: string;
  install_state: MarketplaceInstallState;
  installed_version?: string;
  source_id: string;
  source_name: string;
}

/**
 * A configured marketplace source plus its live fetch health, as returned in
 * every catalog response. Mirrors marketplace.SourceStatus. The `id`/`name`/
 * `url`/`enabled`/`builtin` fields also match the SourceRecord returned by the
 * source-management endpoints.
 */
export interface MarketplaceSource {
  id: string;
  name: string;
  url: string;
  enabled: boolean;
  builtin: boolean;
  /** Present in catalog responses (SourceStatus); absent from bare SourceRecord. */
  healthy?: boolean;
  error?: string;
  created_at?: string;
}

/** The merged, deduped catalog across all enabled sources. */
export interface MarketplaceCatalog {
  plugins: MarketplaceEntry[];
  canvases?: MarketplaceEntry[];
  themes?: MarketplaceEntry[];
  sources: MarketplaceSource[];
}

/**
 * One entry of SyncResult.errors: a filesystem path the sync scan rejected
 * (or skipped), plus a human-readable reason. Mirrors
 * apps/backend/internal/plugins/dto.go's SyncError.
 */
export interface SyncError {
  path: string;
  reason: string;
}

/**
 * The response of POST /api/plugins/sync: what the filesystem scan under
 * the plugins directory found and did this run. Mirrors
 * apps/backend/internal/plugins/dto.go's SyncResult.
 */
export interface SyncResult {
  /** Plugin ids of directory sideloads registered this run (always `disabled`). */
  added: string[];
  /** Plugin ids of dropped *.tar.gz packages installed this run. */
  installed: string[];
  /** Plugin ids whose install path no longer exists on disk (now `error`). */
  missing: string[];
  errors: SyncError[];
}
