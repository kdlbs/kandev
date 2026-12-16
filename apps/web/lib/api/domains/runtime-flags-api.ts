import { fetchJson, type ApiRequestOptions } from "../client";
import type { CoordinatorLevel, RuntimeFlagsResponse } from "@/lib/types/runtime-flags";

const RUNTIME_FLAGS_BASE = "/api/v1/runtime-flags";

export function fetchRuntimeFlags(options?: ApiRequestOptions): Promise<RuntimeFlagsResponse> {
  return fetchJson<RuntimeFlagsResponse>(RUNTIME_FLAGS_BASE, {
    ...options,
    cache: "no-store",
  });
}

export function updateRuntimeFlag(
  key: string,
  override: boolean | null,
  options?: ApiRequestOptions,
): Promise<RuntimeFlagsResponse> {
  return fetchJson<RuntimeFlagsResponse>(`${RUNTIME_FLAGS_BASE}/${encodeURIComponent(key)}`, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PATCH",
      body: JSON.stringify({ override }),
    },
  });
}

export function updateCoordinatorLevel(
  level: CoordinatorLevel | null,
  options?: ApiRequestOptions,
): Promise<RuntimeFlagsResponse> {
  return fetchJson<RuntimeFlagsResponse>(`${RUNTIME_FLAGS_BASE}/coordinator-level`, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PUT",
      body: JSON.stringify({ level }),
    },
  });
}
