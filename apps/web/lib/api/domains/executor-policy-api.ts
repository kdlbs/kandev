import { fetchJson, type ApiRequestOptions } from "../client";

export type ExecutorPolicyReason = "administrator" | "deployment" | "local_dependency";

export type ExecutorAvailability = {
  effective: Partial<Record<string, ExecutorPolicyReason>>;
  can_manage: boolean;
};

export type ExecutorPolicy = Pick<ExecutorAvailability, "effective"> & {
  revision: number;
  disabled: string[];
  locked: string[];
  types: string[];
  providers?: Record<string, { name: string; identity: string }>;
  status: "applying" | "active" | "cleanup_failed" | "unavailable";
};

const POLICY_PATH = "/api/v1/instance/executor-policy";

export function fetchExecutorAvailability(options?: ApiRequestOptions) {
  return fetchJson<ExecutorAvailability>("/api/v1/executor-availability", {
    ...options,
    cache: "no-store",
  });
}

export function fetchExecutorPolicy(options?: ApiRequestOptions) {
  return fetchJson<ExecutorPolicy>(POLICY_PATH, { ...options, cache: "no-store" });
}

export function saveExecutorPolicy(settings: Pick<ExecutorPolicy, "revision" | "disabled">) {
  return fetchJson<ExecutorPolicy>(POLICY_PATH, {
    init: { method: "PUT", body: JSON.stringify(settings) },
  });
}
