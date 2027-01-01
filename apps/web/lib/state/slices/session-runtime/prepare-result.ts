import type { SessionPrepareState } from "./types";
import { comparePreparationStartedAt } from "@/lib/prepare/preparation-attempt";
import { normalizeNativeMcpDiagnostic } from "@/lib/prepare/native-mcp-diagnostic";

/**
 * Raw `prepare_result` shape as stored in a session's `metadata` (snake_case,
 * straight off the backend). Mapped into the camelCase {@link SessionPrepareState}
 * the store and UI consume.
 */
type RawPrepareStep = {
  name: string;
  kind?: string;
  remote_platform?: string;
  mcp_server_id?: string;
  mcp_provider?: string;
  failure_code?: string;
  environment_setup_kind?: string;
  environment_setup_repository_id?: string;
  command?: string;
  status: string;
  output?: string;
  error?: string;
  warning?: string;
  warning_detail?: string;
  mcp_diagnostic?: unknown;
  started_at?: string;
  ended_at?: string;
};

type RawPrepareResult = {
  status?: string;
  steps?: RawPrepareStep[];
  error_message?: string;
  duration_ms?: number;
  preparation_id?: string;
  preparation_started_at?: string;
};

type RawPreparationAttempt = RawPrepareResult & {
  stage?: string;
  step_name?: string;
  step_index?: number;
  sequence?: number;
  finished?: boolean;
};

function isPendingPreparationAttempt(
  attempt: RawPreparationAttempt | undefined,
  completed: RawPrepareResult | undefined,
): attempt is RawPreparationAttempt & {
  preparation_id: string;
  preparation_started_at: string;
} {
  if (!attempt || attempt.finished || !attempt.preparation_id || !attempt.preparation_started_at) {
    return false;
  }
  if (attempt.preparation_id === completed?.preparation_id) return false;
  if (!completed?.preparation_started_at) return true;
  return (
    comparePreparationStartedAt(
      attempt.preparation_started_at,
      completed.preparation_started_at,
    ) === 1
  );
}

function restoredPreparationSteps(attempt: RawPreparationAttempt): SessionPrepareState["steps"] {
  if (!attempt.stage) return [];
  const index = attempt.step_index ?? 0;
  const steps: SessionPrepareState["steps"] = [];
  if (Number.isSafeInteger(index) && index >= 0 && index < 4096) {
    while (steps.length < index) steps.push({ name: "", status: "pending" });
  }
  steps.push({
    name: attempt.step_name ?? "",
    kind: attempt.stage,
    status: "running",
    sequence: attempt.sequence,
  });
  return steps;
}

/**
 * Map a session's `metadata.prepare_result` into the store's
 * {@link SessionPrepareState}. Returns `null` when the session has no prepare
 * result (nothing to render).
 *
 * Used by both the SSR page-state builder and the client-side session loader so
 * the "Environment prepared" timeline message is populated the same way whether
 * the page is freshly loaded or the user switches tasks client-side.
 */
export function prepareResultToSessionState(
  sessionId: string,
  metadata: Record<string, unknown> | null | undefined,
): SessionPrepareState | null {
  const pr = metadata?.prepare_result as RawPrepareResult | undefined;
  const attempt = metadata?.prepare_attempt as RawPreparationAttempt | undefined;
  if (isPendingPreparationAttempt(attempt, pr)) {
    return {
      sessionId,
      status: "preparing",
      preparationId: attempt.preparation_id,
      preparationStartedAt: attempt.preparation_started_at,
      steps: restoredPreparationSteps(attempt),
    };
  }
  if (!pr) return null;

  return {
    sessionId,
    status: pr.status ?? "completed",
    preparationId: pr.preparation_id,
    preparationStartedAt: pr.preparation_started_at,
    steps: (pr.steps ?? []).map((s) => {
      const isMcp = s.kind?.startsWith("agent_mcp_") === true;
      const mcpDiagnostic = isMcp ? normalizeNativeMcpDiagnostic(s.mcp_diagnostic) : undefined;
      return {
        name: isMcp ? "" : s.name,
        kind: s.kind,
        remotePlatform: s.remote_platform,
        mcpServerId: s.mcp_server_id,
        mcpProvider: s.mcp_provider,
        failureCode: s.failure_code,
        environmentSetupKind: s.environment_setup_kind,
        environmentSetupRepositoryId: s.environment_setup_repository_id,
        command: isMcp ? undefined : s.command,
        status: s.status,
        output: isMcp ? undefined : s.output,
        error: isMcp ? undefined : s.error,
        warning: isMcp ? undefined : s.warning,
        warningDetail: isMcp ? undefined : s.warning_detail,
        ...(mcpDiagnostic ? { mcpDiagnostic } : {}),
        startedAt: s.started_at,
        endedAt: s.ended_at,
      };
    }),
    errorMessage: pr.error_message,
    durationMs: pr.duration_ms,
  };
}
