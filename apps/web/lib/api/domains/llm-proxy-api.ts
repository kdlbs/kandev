import { fetchJson, type ApiRequestOptions } from "../client";

/** One server-defined route that accepts LLM proxy credentials. */
export type LLMProxyRoute = {
  route_id: string;
  allowed_auth_kinds: string[];
  default_auth_kind: string;
};

/** One enabled concrete agent adapter and its selectable route slots. */
export type LLMProxyAdapter = {
  agent_id: string;
  display_name: string;
  qualified: boolean;
  route_groups: string[][];
};

/** Profile binding bounds enforced by the backend parser. */
export type LLMProxyCatalogLimits = {
  max_agents: number;
  max_routes_per_agent: number;
  max_config_bytes: number;
};

/** Read-only discovery response for Settings route and adapter choices. */
export type LLMProxyCatalog = {
  routes: LLMProxyRoute[];
  adapters: LLMProxyAdapter[];
  limits: LLMProxyCatalogLimits;
};

/** Metadata for one admin-bound secret-use handle. Values are never returned. */
export type LLMProxySecretHandle = {
  id: string;
  workspace_id: string;
  name: string;
  route_id: string;
  auth_kind: string;
  created_by?: string;
  created_at: string;
  updated_at: string;
};

/** Write-only create payload. The value is consumed only by this request. */
export type CreateLLMProxySecretHandleRequest = {
  name: string;
  route_id: string;
  auth_kind?: string;
  value: string;
};

/** Reads the live route registry and adapter catalog. */
export async function fetchLLMProxyCatalog(options?: ApiRequestOptions): Promise<LLMProxyCatalog> {
  return fetchJson<LLMProxyCatalog>("/api/v1/llm-proxy/catalog", {
    ...options,
    cache: "no-store",
  });
}

/** Lists metadata-only handles for one workspace. */
export async function listLLMProxySecretHandles(
  workspaceId: string,
  options?: ApiRequestOptions,
): Promise<LLMProxySecretHandle[]> {
  return fetchJson<LLMProxySecretHandle[]>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/llm-proxy-secret-handles`,
    { ...options, cache: "no-store" },
  );
}

/** Creates one write-only handle and returns its metadata. */
export async function createLLMProxySecretHandle(
  workspaceId: string,
  payload: CreateLLMProxySecretHandleRequest,
  options?: ApiRequestOptions,
): Promise<LLMProxySecretHandle> {
  return fetchJson<LLMProxySecretHandle>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/llm-proxy-secret-handles`,
    {
      ...options,
      init: { method: "POST", body: JSON.stringify(payload), ...(options?.init ?? {}) },
    },
  );
}

/** Revokes one workspace handle. Future proxy requests resolve as unauthorized. */
export async function revokeLLMProxySecretHandle(
  workspaceId: string,
  handleId: string,
  options?: ApiRequestOptions,
): Promise<void> {
  return fetchJson<void>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/llm-proxy-secret-handles/${encodeURIComponent(handleId)}`,
    { ...options, init: { method: "DELETE", ...(options?.init ?? {}) } },
  );
}
