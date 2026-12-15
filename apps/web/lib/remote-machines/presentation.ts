import { ApiError } from "@/lib/api/client";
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

/** A compact fingerprint for narrow rows; the full value stays in the title. */
export function shortFingerprint(fingerprint: string): string {
  const prefix = "SHA256:";
  const body = fingerprint.startsWith(prefix) ? fingerprint.slice(prefix.length) : fingerprint;
  if (body.length <= 10) return fingerprint;
  return `${prefix}${body.slice(0, 4)}…${body.slice(-2)}`;
}

const ERROR_KEYS: Record<string, string> = {
  remote_machines_invalid_address: "executors:remoteMachinesErrorAddress",
  remote_machines_invalid_workspace: "executors:remoteMachinesErrorWorkspace",
  remote_machines_invalid_request: "executors:remoteMachinesErrorInvalid",
  remote_machines_state_conflict: "executors:remoteMachinesErrorConflict",
  remote_machines_forbidden: "executors:remoteMachinesErrorForbidden",
  remote_machines_not_found: "executors:remoteMachinesErrorNotFound",
};

/** Maps a failed request to the catalog key of a translated message. */
export function remoteMachinesErrorKey(error: unknown): string {
  const body = error instanceof ApiError ? error.body : undefined;
  const code =
    body && typeof body === "object" && "error" in body && typeof body.error === "string"
      ? body.error
      : "";
  return ERROR_KEYS[code] ?? "executors:remoteMachinesErrorGeneric";
}
