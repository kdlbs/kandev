import { ApiError, fetchJson, type ApiRequestOptions } from "../client";
import { getBackendConfig } from "@/lib/config";
import type {
  MarketplaceEntry,
  PluginCapabilityApproval,
  PluginCapabilityApprovalContext,
  PluginIdentityLink,
  PluginIdentityLinkCode,
  PluginRecord,
  PluginSettings,
  RevokePluginCapabilityApprovalInput,
  SyncResult,
  UpdatePluginCapabilityApprovalInput,
} from "@/lib/types/plugins";
import type { ManagedConversationDestinationOption } from "@/lib/types/automation";
import type { SidebarGroupingProvider } from "@kdlbs/plugin-sdk";
import { readSidebarGroupingProviders } from "@/lib/plugins/sidebar-grouping-metadata";

const BASE = "/api/plugins";

type PluginMutationOptions = ApiRequestOptions & { confirmSsoProviderLoss?: true };

function pluginMutationPath(path: string, options?: PluginMutationOptions) {
  return options?.confirmSsoProviderLoss ? `${path}?confirm_sso_provider_loss=true` : path;
}

export async function listManagedConversationDestinations(
  workspaceId: string,
  options?: ApiRequestOptions,
): Promise<ManagedConversationDestinationOption[]> {
  const response = await fetchJson<{ destinations?: ManagedConversationDestinationOption[] }>(
    `${BASE}/workspaces/${encodeURIComponent(workspaceId)}/managed-conversation-destinations`,
    options,
  );
  return response.destinations ?? [];
}

// listPlugins fetches every registered plugin (GET /api/plugins).
export async function listPlugins(options?: ApiRequestOptions) {
  const res = await fetchJson<{ plugins?: PluginRecord[] }>(BASE, options);
  return res.plugins ?? [];
}

export async function listSidebarGroupingProviders(): Promise<readonly SidebarGroupingProvider[]> {
  const response = await fetchJson<{ groupings?: unknown }>(`${BASE}/sidebar-groupings`, {
    cache: "no-store",
  });
  return readSidebarGroupingProviders(response.groupings) ?? [];
}

// getPlugin fetches a single plugin record by id. Rejects with a 404
// ApiError when the id is unknown.
export async function getPlugin(id: string, options?: ApiRequestOptions) {
  return fetchJson<PluginRecord>(`${BASE}/${encodeURIComponent(id)}`, options);
}

// InstallResult mirrors the backend's InstallResponse
// (internal/plugins/dto.go): the install endpoint always wraps the stored
// record under "plugin" (plus an optional "warning" when the package
// installed but its initial spawn/handshake failed — Plugin.Status is left
// as "error" in that case). Callers must surface `warning` — a plugin can
// install successfully yet still fail to come up.
export type InstallResult = {
  plugin: PluginRecord;
  warning?: string;
};

// installPluginFromUrl asks the backend to download, verify, and install a
// plugin package from a remote URL (POST /api/plugins/install, JSON body).
// Returns the stored plugin record plus an optional partial-install warning.
// Throws ApiError on 400 (invalid package/manifest — message names the
// problem, e.g. bad checksum or missing platform executable) or 409 (that
// version is already installed).
export async function installPluginFromUrl(
  url: string,
  options?: PluginMutationOptions,
): Promise<InstallResult> {
  return fetchJson<InstallResult>(pluginMutationPath(`${BASE}/install`, options), {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "POST",
      body: JSON.stringify({ url }),
    },
  });
}

export async function installMarketplacePlugin(
  entry: MarketplaceEntry,
  installedRevision: string,
  options?: PluginMutationOptions,
): Promise<InstallResult> {
  return fetchJson<InstallResult>(pluginMutationPath(`${BASE}/marketplace/install`, options), {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "POST",
      body: JSON.stringify({
        plugin_id: entry.id,
        version: entry.version,
        package_sha256: entry.package_sha256,
        source_id: entry.source_id,
        source_revision: entry.source_revision,
        installed_revision: installedRevision,
      }),
    },
  });
}

// installPluginUpload uploads a plugin package (.tar.gz) directly as
// multipart/form-data under the "package" field (POST /api/plugins/install).
// Bypasses fetchJson, which always forces a JSON Content-Type header — that
// would stop the browser from setting the multipart boundary itself. Same
// return shape and error semantics as installPluginFromUrl.
export async function installPluginUpload(
  file: File,
  options?: PluginMutationOptions,
): Promise<InstallResult> {
  const baseUrl = options?.baseUrl ?? getBackendConfig().apiBaseUrl;
  const formData = new FormData();
  formData.append("package", file);

  // Do NOT set Content-Type: the browser picks multipart/form-data with the
  // right boundary for a FormData body. Spread caller init *first* so
  // method/body always win, or a caller passing a stale method or body would
  // silently break the upload.
  const response = await fetch(`${baseUrl}${pluginMutationPath(`${BASE}/install`, options)}`, {
    ...options?.init,
    method: "POST",
    body: formData,
  });

  if (!response.ok) await throwInstallError(response);
  return (await response.json()) as InstallResult;
}

async function throwInstallError(response: Response): Promise<never> {
  let body: unknown = null;
  let message = `Plugin install failed: ${response.status} ${response.statusText}`;
  try {
    body = await response.json();
  } catch {
    // body remains null
  }
  if (body && typeof body === "object" && "error" in body) {
    const errVal = (body as { error?: unknown }).error;
    if (typeof errVal === "string") message = errVal;
  }
  throw new ApiError(message, response.status, body);
}

// getPluginConfig fetches a plugin's stored operator config
// (GET /api/plugins/:id/config). Secret values (per the manifest's
// config_schema) arrive masked — the backend never returns them in
// cleartext on this surface.
export async function getPluginConfig(id: string, options?: ApiRequestOptions) {
  const res = await fetchJson<{ config?: Record<string, unknown> }>(
    `${BASE}/${encodeURIComponent(id)}/config`,
    options,
  );
  return res.config ?? {};
}

// updatePluginConfig replaces a plugin's operator-editable config
// (PATCH /api/plugins/:id). Secret fields submitted as the mask placeholder
// keep their stored value server-side.
export async function updatePluginConfig(
  id: string,
  config: Record<string, unknown>,
  options?: ApiRequestOptions,
) {
  return fetchJson<{ updated: boolean }>(`${BASE}/${encodeURIComponent(id)}`, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PATCH",
      body: JSON.stringify({ config }),
    },
  });
}

// enablePlugin transitions a plugin to active (POST /api/plugins/:id/enable).
export async function enablePlugin(id: string, options?: ApiRequestOptions) {
  return fetchJson<{ enabled: boolean }>(`${BASE}/${encodeURIComponent(id)}/enable`, {
    ...options,
    init: { ...(options?.init ?? {}), method: "POST" },
  });
}

export async function approveNativePlugin(id: string, digest: string, revision: string) {
  return fetchJson<PluginRecord>(`${BASE}/${encodeURIComponent(id)}/approve-native`, {
    init: {
      method: "POST",
      body: JSON.stringify({ package_sha256: digest, installation_revision: revision }),
    },
  });
}

// disablePlugin transitions a plugin to disabled (POST /api/plugins/:id/disable).
export async function disablePlugin(id: string, options?: PluginMutationOptions) {
  return fetchJson<{ disabled: boolean; remote_resources_may_remain: boolean }>(
    pluginMutationPath(`${BASE}/${encodeURIComponent(id)}/disable`, options),
    {
      ...options,
      init: { ...(options?.init ?? {}), method: "POST" },
    },
  );
}

// uninstallPlugin removes a plugin's registration (DELETE /api/plugins/:id).
export async function uninstallPlugin(id: string, options?: PluginMutationOptions) {
  return fetchJson<{ deleted: boolean }>(
    pluginMutationPath(`${BASE}/${encodeURIComponent(id)}`, options),
    {
      ...options,
      init: { ...(options?.init ?? {}), method: "DELETE" },
    },
  );
}

// getPluginSettings fetches the instance-wide plugin preferences
// (GET /api/plugins/settings), currently just the auto-update default.
export async function getPluginSettings(options?: ApiRequestOptions): Promise<PluginSettings> {
  return fetchJson<PluginSettings>(`${BASE}/settings`, options);
}

// updatePluginSettings sets the instance-wide auto-update default
// (PUT /api/plugins/settings). Turning it on opts every plugin without a
// per-plugin override into background auto-update. Returns the persisted
// settings.
export async function updatePluginSettings(
  autoUpdateDefault: boolean,
  options?: ApiRequestOptions,
): Promise<PluginSettings> {
  return fetchJson<PluginSettings>(`${BASE}/settings`, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PUT",
      body: JSON.stringify({ auto_update_default: autoUpdateDefault }),
    },
  });
}

// setPluginAutoUpdate sets or clears a plugin's per-plugin auto-update override
// (PUT /api/plugins/:id/auto-update). Pass `null` to clear the override so the
// plugin inherits the instance-wide default again; `true`/`false` force it
// on/off. Returns the updated plugin record. Throws a 404 ApiError for an
// unknown id.
export async function setPluginAutoUpdate(
  id: string,
  autoUpdate: boolean | null,
  options?: ApiRequestOptions,
): Promise<PluginRecord> {
  return fetchJson<PluginRecord>(`${BASE}/${encodeURIComponent(id)}/auto-update`, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PUT",
      body: JSON.stringify({ auto_update: autoUpdate }),
    },
  });
}

export async function getPluginCapabilityApprovalContext(
  pluginId: string,
  workspaceId: string,
  options?: ApiRequestOptions,
): Promise<PluginCapabilityApprovalContext> {
  const query = new URLSearchParams({ workspace_id: workspaceId });
  return fetchJson<PluginCapabilityApprovalContext>(
    `${BASE}/${encodeURIComponent(pluginId)}/capability-approvals?${query.toString()}`,
    options,
  );
}

export async function updatePluginCapabilityApproval(
  pluginId: string,
  input: UpdatePluginCapabilityApprovalInput,
  options?: ApiRequestOptions,
): Promise<PluginCapabilityApproval> {
  return fetchJson<PluginCapabilityApproval>(
    `${BASE}/${encodeURIComponent(pluginId)}/capability-approvals`,
    {
      ...options,
      init: {
        ...(options?.init ?? {}),
        method: "PUT",
        body: JSON.stringify(input),
      },
    },
  );
}

export async function revokePluginCapabilityApproval(
  pluginId: string,
  input: RevokePluginCapabilityApprovalInput,
  options?: ApiRequestOptions,
): Promise<PluginCapabilityApproval> {
  return fetchJson<PluginCapabilityApproval>(
    `${BASE}/${encodeURIComponent(pluginId)}/capability-approvals`,
    {
      ...options,
      init: {
        ...(options?.init ?? {}),
        method: "DELETE",
        body: JSON.stringify(input),
      },
    },
  );
}

// listPluginIdentityLinks returns the caller's external accounts linked
// through this plugin; scope "all" returns every link and requires an admin.
export async function listPluginIdentityLinks(
  pluginId: string,
  scope: "own" | "all",
  options?: ApiRequestOptions,
): Promise<PluginIdentityLink[]> {
  const query = scope === "all" ? "?scope=all" : "";
  const response = await fetchJson<{ links?: PluginIdentityLink[] }>(
    `${BASE}/${encodeURIComponent(pluginId)}/identity-links${query}`,
    options,
  );
  return response.links ?? [];
}

// createPluginIdentityLinkCode issues a single-use code that links the
// external account presenting it, through this plugin, to the caller.
export async function createPluginIdentityLinkCode(
  pluginId: string,
  options?: ApiRequestOptions,
): Promise<PluginIdentityLinkCode> {
  return fetchJson<PluginIdentityLinkCode>(
    `${BASE}/${encodeURIComponent(pluginId)}/identity-links/codes`,
    { ...options, init: { ...(options?.init ?? {}), method: "POST" } },
  );
}

export async function revokePluginIdentityLink(
  pluginId: string,
  linkId: string,
  options?: ApiRequestOptions,
): Promise<void> {
  await fetchJson<void>(
    `${BASE}/${encodeURIComponent(pluginId)}/identity-links/${encodeURIComponent(linkId)}`,
    { ...options, init: { ...(options?.init ?? {}), method: "DELETE" } },
  );
}

// syncPlugins reconciles the plugin registry with the plugins directory on
// disk (POST /api/plugins/sync): registers unrecorded directory sideloads
// as disabled, installs and deletes dropped *.tar.gz packages, and marks
// records with a missing install path as errored. Returns the SyncResult
// summarizing what changed this run.
export async function syncPlugins(options?: ApiRequestOptions): Promise<SyncResult> {
  return fetchJson<SyncResult>(`${BASE}/sync`, {
    ...options,
    init: { ...(options?.init ?? {}), method: "POST" },
  });
}
