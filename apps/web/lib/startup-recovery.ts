import { readLastAgentError } from "@/lib/session-last-agent-error";

export type StartupRecovery = {
  id: string;
  phase: "resuming" | "retrying" | "failed" | "exhausted" | "cancelled";
  try: number;
  total: number;
  retained?: boolean;
  cause?: string;
};

export function isActiveStartupRecovery(round: StartupRecovery | null): boolean {
  return round?.phase === "resuming" || round?.phase === "retrying";
}

/** Reads the saved phase, including settled phases that show no row. */
export function startupRecoveryPhase(metadata?: Record<string, unknown> | null): string | null {
  const value = metadata?.startup_recovery;
  if (typeof value !== "object" || value === null) return null;
  const phase = (value as { phase?: unknown }).phase;
  return typeof phase === "string" ? phase : null;
}

export function startupRecoveryCause(
  round: StartupRecovery,
  metadata?: Record<string, unknown> | null,
): string | undefined {
  return round.cause ?? readLastAgentError(metadata)?.causes?.[0]?.code;
}

export function readStartupRecovery(
  metadata?: Record<string, unknown> | null,
): StartupRecovery | null {
  const value = metadata?.startup_recovery;
  if (typeof value !== "object" || value === null) return null;
  const round = value as Partial<StartupRecovery>;
  if (
    typeof round.id !== "string" ||
    typeof round.try !== "number" ||
    round.total !== 3 ||
    !round.phase ||
    !["resuming", "retrying", "failed", "exhausted", "cancelled"].includes(round.phase)
  ) {
    return null;
  }
  return round as StartupRecovery;
}

export function usesStartupRecoveryBar(metadata?: Record<string, unknown> | null) {
  const round = readStartupRecovery(metadata);
  if (!round) return false;
  if (round.phase === "resuming" || round.phase === "retrying" || round.phase === "cancelled") {
    return true;
  }
  const cause = startupRecoveryCause(round, metadata);
  if (round.phase === "exhausted") return cause !== "runtime_cleanup_failed";
  return !!cause && ["timeout", "authentication_required", "transport_unavailable"].includes(cause);
}
