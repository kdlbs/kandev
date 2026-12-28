import { ApiError } from "@/lib/api/client";
import { getBackendConfig } from "@/lib/config";
import type { RemoteMachineState } from "@/lib/types/http-remote-machines";

export type RemoteMachineAction = "approve" | "deny" | "revoke" | "dismiss";

const ACTIONS_BY_STATE: Record<RemoteMachineState, readonly RemoteMachineAction[]> = {
  pending: ["deny", "approve"],
  online: ["revoke"],
  disconnected: ["revoke"],
  denied: ["dismiss"],
  expired: ["dismiss"],
  revoked: ["dismiss"],
  ended: ["dismiss"],
};

/** Actions an administrator can take on a machine, in display order. */
export function machineActions(state: RemoteMachineState): readonly RemoteMachineAction[] {
  return ACTIONS_BY_STATE[state] ?? [];
}

export const LINK_EXPIRY_OPTIONS = [
  { seconds: 15 * 60, labelKey: "executors:remoteMachinesExpiry15m" },
  { seconds: 60 * 60, labelKey: "executors:remoteMachinesExpiry1h" },
  { seconds: 8 * 60 * 60, labelKey: "executors:remoteMachinesExpiry8h" },
  { seconds: 24 * 60 * 60, labelKey: "executors:remoteMachinesExpiry24h" },
  { seconds: 7 * 24 * 60 * 60, labelKey: "executors:remoteMachinesExpiry7d" },
] as const;

export const DEFAULT_LINK_EXPIRY_SECONDS = 60 * 60;

/**
 * The backend's own origin, which serves the bootstrap script, downloads, and
 * the control connection. It differs from the page origin when a separate
 * frontend server or desktop shell serves the UI.
 */
export function defaultLinkAddress(): string {
  return getBackendConfig().apiBaseUrl;
}

export type AddressProblem = "invalid" | "insecure";

/**
 * Mirrors the server policy so the form can explain a rejection before
 * submitting: HTTPS, or plain HTTP only to localhost or a private IP literal.
 */
export function linkAddressProblem(raw: string): AddressProblem | null {
  let url: URL;
  try {
    url = new URL(raw.trim());
  } catch {
    return "invalid";
  }
  if (url.username || url.password || url.search || url.hash || !url.hostname) return "invalid";
  if (url.protocol === "https:") return null;
  if (url.protocol !== "http:") return "invalid";
  return isPrivateHost(url.hostname) ? null : "insecure";
}

function isPrivateHost(hostname: string): boolean {
  const host = hostname.replace(/^\[|\]$/g, "").toLowerCase();
  if (host === "localhost" || host === "::1") return true;
  if (/^f[cd][0-9a-f]{0,2}:/.test(host)) return true;
  const octets = host.split(".").map(Number);
  if (octets.length !== 4 || octets.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) {
    return false;
  }
  const [a, b] = octets;
  return (
    a === 127 ||
    a === 10 ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168) ||
    (a === 100 && b >= 64 && b <= 127)
  );
}

const LINK_ENDING = /^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/;

/** The form in which the server stores and compares link endings. */
export function normalizeLinkEnding(raw: string): string {
  return raw.trim().toLowerCase();
}

/** Mirrors the server's shape rule. A blank ending asks for a random one. */
export function isLinkEndingValid(raw: string): boolean {
  const ending = normalizeLinkEnding(raw);
  return ending === "" || LINK_ENDING.test(ending);
}

/** The link address a chosen ending produces, or null when it is not usable. */
export function linkEndingPreview(address: string, raw: string): string | null {
  const ending = normalizeLinkEnding(raw);
  if (ending === "" || !isLinkEndingValid(raw) || linkAddressProblem(address)) return null;
  return `${address.trim().replace(/\/+$/, "")}/m/${ending}`;
}

export const CODE_IN_USE_ERROR_KEY = "executors:remoteMachinesErrorCodeInUse";
const STATE_CONFLICT = "remote_machines_state_conflict";

const ERROR_KEYS: Record<string, string> = {
  remote_machines_invalid_address: "executors:remoteMachinesErrorAddress",
  remote_machines_invalid_workspace: "executors:remoteMachinesErrorWorkspace",
  remote_machines_invalid_request: "executors:remoteMachinesErrorInvalid",
  [STATE_CONFLICT]: "executors:remoteMachinesErrorConflict",
  remote_machines_invalid_code: "executors:remoteMachinesEndingInvalid",
  remote_machines_code_in_use: CODE_IN_USE_ERROR_KEY,
  remote_machines_secret_unavailable: "executors:remoteMachinesErrorSecretUnavailable",
  remote_machines_forbidden: "executors:remoteMachinesErrorForbidden",
  remote_machines_not_found: "executors:remoteMachinesErrorNotFound",
};

function errorCode(error: unknown): string {
  const body = error instanceof ApiError ? error.body : undefined;
  return body && typeof body === "object" && "error" in body && typeof body.error === "string"
    ? body.error
    : "";
}

/** Maps a failed request to the catalog key of a translated message. */
export function remoteMachinesErrorKey(error: unknown): string {
  return ERROR_KEYS[errorCode(error)] ?? "executors:remoteMachinesErrorGeneric";
}

/** Like `remoteMachinesErrorKey`, for a request that shows a link's secret. */
export function linkSecretErrorKey(error: unknown): string {
  return errorCode(error) === STATE_CONFLICT
    ? "executors:remoteMachinesErrorLinkInactive"
    : remoteMachinesErrorKey(error);
}
