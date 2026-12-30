import { fetchJson } from "../client";
import { generateUUID } from "@/lib/uuid";

export type Method = "browser" | "device";
export type Login = {
  attempt_id: string;
  state:
    | "starting"
    | "waiting"
    | "verifying"
    | "succeeded"
    | "failed"
    | "expired"
    | "cancelled"
    | "unsupported"
    | "busy";
  code?: string;
  url?: string;
  expires_at?: string;
};

const path = "/api/v1/codex/login";
const clientKey = "kandev.codex.login.client";
let memoryClient: string | undefined;
function loginClient() {
  try {
    const existing = sessionStorage.getItem(clientKey);
    if (existing) return existing;
    const client = generateUUID();
    sessionStorage.setItem(clientKey, client);
    return client;
  } catch {
    return (memoryClient ??= generateUUID());
  }
}
export function createCodexLogin() {
  const headers = { "X-Kandev-Login-Client": loginClient() };
  const request = (endpoint: string, method: string, body?: string) =>
    fetchJson<Login>(endpoint, {
      cache: "no-store",
      init: { method, headers, body, signal: AbortSignal.timeout(15000) },
    });
  return {
    start: (agent: string, revision: string, method: Method) =>
      request(path, "POST", JSON.stringify({ agent, revision, method })),
    read: (id: string) => request(path + "/" + encodeURIComponent(id), "GET"),
    cancel: (id: string) => request(path + "/" + encodeURIComponent(id), "DELETE"),
  };
}
