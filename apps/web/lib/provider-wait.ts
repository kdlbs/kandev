import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";

export type ProviderWaitKind = "quota" | "rate" | "unavailable" | "hold";

export type ProviderWait = {
  kind: ProviderWaitKind;
  providerName?: string;
  resetAt?: Date;
};

const KIND_BY_CODE: Record<string, ProviderWaitKind> = {
  quota_limited: "quota",
  rate_limited: "rate",
};

function text(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

/**
 * Reads the provider wait recorded on a session. A wait without a reset time is
 * an account hold, which only its owner can release.
 */
export function readProviderWait(
  metadata: Record<string, unknown> | null | undefined,
): ProviderWait | null {
  const record = metadata?.fixed_profile_resource_wait;
  if (!record || typeof record !== "object") return null;
  const wait = record as Record<string, unknown>;
  const code = text(wait.code);
  if (!code || !text(wait.scope)) return null;
  const providerName = text(wait.provider_name);
  const reset = text(wait.reset_at);
  if (!reset) return { kind: "hold", providerName };
  if (parseTurnTimestamp(reset) === null) return null;
  const resetAt = new Date(reset);
  return { kind: KIND_BY_CODE[code] ?? "unavailable", providerName, resetAt };
}
