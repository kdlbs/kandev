import type { RunState, WorkloadKind, WorkloadRunObservation } from "@/lib/types/background-work";
import { hasReadableOutput } from "@/lib/background-work/capabilities";

/** i18n key for a run state. Callers translate it; the helper never owns copy. */
export function workloadStateLabelKey(state: RunState): string {
  switch (state) {
    case "running":
      return "task:backgroundStateRunning";
    case "waiting":
      return "task:backgroundStateWaiting";
    case "unknown":
      return "task:backgroundStateUnknown";
    case "completed":
      return "task:backgroundStateCompleted";
    case "failed":
      return "task:backgroundStateFailed";
    case "interrupted":
      return "task:backgroundStateInterrupted";
    case "ended":
      return "task:backgroundStateEnded";
    default:
      return "task:backgroundStateUnknown";
  }
}

/**
 * Badge styling for a run state. Only verified-live states use the primary
 * treatment; historical outcomes stay neutral.
 */
export function workloadStateBadgeVariant(state: RunState): "default" | "outline" {
  if (state === "running" || state === "waiting") return "default";
  return "outline";
}

/** i18n key for a workload kind. */
export function workloadKindLabelKey(kind: WorkloadKind): string {
  switch (kind) {
    case "shell":
      return "task:backgroundKindShell";
    case "subagent":
      return "task:backgroundKindSubagent";
    case "monitor":
      return "task:backgroundKindMonitor";
    case "custom":
      return "task:backgroundKindCustom";
    default:
      return "task:backgroundKindUnknown";
  }
}

export type WorkloadDisplayLabel =
  | { kind: "text"; text: string }
  | { kind: "localized"; key: string; values?: Record<string, string> };

const MAX_TIMED_COMMAND_LABEL_LENGTH = 24;

function timedCommandLabel(
  executable: string,
  subcommand: string,
  trailingCommand: string,
): string {
  const tokens = [executable, subcommand, ...trailingCommand.split(/\s+/).filter(Boolean)];
  if (tokens[1] === "--") {
    tokens.splice(1);
  } else if (tokens[1]?.startsWith("-")) {
    tokens.splice(1, 1);
  }
  const label: string[] = [];

  for (const token of tokens) {
    if (token === "--") break;
    const next = [...label, token].join(" ");
    if (label.length > 0 && next.length > MAX_TIMED_COMMAND_LABEL_LENGTH) break;
    label.push(token);
  }

  return label.join(" ");
}

/** Use a short label for simple timeout-wrapped commands and keep the raw
 *  provider title available to details and copy actions. */
export function workloadDisplayLabel(title: string, kind: WorkloadKind): WorkloadDisplayLabel {
  const timedCommand =
    kind === "shell"
      ? /^\s*timeout\s+(\d+(?:\.\d+)?)([smhd]?)\s+(\S+)\s+(\S+)(?:\s+([\s\S]*))?$/i.exec(title)
      : null;
  if (timedCommand) {
    const [, duration, unit, executable, subcommand, trailingCommand = ""] = timedCommand;
    return {
      kind: "localized",
      key: "task:backgroundTimedShellLabel",
      values: {
        command: timedCommandLabel(executable, subcommand, trailingCommand),
        limit: `${duration}${unit.toLowerCase() || "s"}`,
      },
    };
  }

  if (title.trim()) return { kind: "text", text: title };
  return { kind: "localized", key: workloadKindLabelKey(kind) };
}

/**
 * The label to show when no output is displayed. A readable surface with
 * nothing to show (for example after a local clear) uses the live-unavailable
 * copy; an inspect-only surface names the limitation.
 */
export function workloadOutputUnavailableKey(workload: WorkloadRunObservation): string {
  if (!hasReadableOutput(workload.capabilities)) return "task:backgroundOutputUnavailable";
  return "task:liveOutputUnavailable";
}

/** Exit-status summary key, or null when the provider reported no exit code. */
export function workloadExitStatusKey(workload: WorkloadRunObservation): string | null {
  if (workload.exit_code === undefined || workload.exit_code === null) return null;
  return "task:backgroundExitStatus";
}

/** Use a failed job's nonzero exit code as its history-row label. */
export function workloadRowStatusLabelKey(
  workload: Pick<WorkloadRunObservation, "state" | "exit_code">,
): string {
  if (
    workload.state === "failed" &&
    workload.exit_code !== undefined &&
    workload.exit_code !== null &&
    workload.exit_code !== 0
  ) {
    return "task:backgroundExitStatus";
  }
  return workloadStateLabelKey(workload.state);
}
