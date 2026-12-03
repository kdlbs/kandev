import type { NativeDashboard, NativeTask, NativeWaitReason } from "@/lib/types/control-native";

/** Task states the board counts as work in progress. */
export const ACTIVE_TASK_STATES = ["IN_PROGRESS", "REVIEW", "SCHEDULING"] as const;
/** Task states that end a task; a failed session on one of these is history, not trouble. */
const TERMINAL_TASK_STATES = new Set(["COMPLETED", "CANCELLED"]);

export function isTerminalTask(task: Pick<NativeTask, "state">): boolean {
  return TERMINAL_TASK_STATES.has(task.state.toUpperCase());
}

export type WorkspaceFigures = {
  inProgress: number;
  running: number;
  waitingInput: number;
  queued: number;
  completed24h: number;
  moves24h: number;
};

/** The summary figures one recorded dashboard yields. */
export function workspaceFigures(data: NativeDashboard): WorkspaceFigures {
  return {
    inProgress: ACTIVE_TASK_STATES.reduce((sum, state) => sum + (data.tasks[state] ?? 0), 0),
    running: data.sessions.RUNNING ?? 0,
    waitingInput: data.waiting_input_tasks,
    queued: data.queued_messages,
    completed24h: data.completed_tasks_24h,
    moves24h: data.transitions_24h,
  };
}

export function sumFigures(rows: WorkspaceFigures[]): WorkspaceFigures {
  const total: WorkspaceFigures = {
    inProgress: 0,
    running: 0,
    waitingInput: 0,
    queued: 0,
    completed24h: 0,
    moves24h: 0,
  };
  for (const row of rows) {
    for (const key of Object.keys(total) as (keyof WorkspaceFigures)[]) total[key] += row[key];
  }
  return total;
}

export type TaskSignal =
  | "repeat"
  | "failed"
  | "running"
  | "waiting"
  | "held"
  | "queued"
  | "noSession"
  | "other";

/** Signals that need a person, in the order the attention lists rank them. */
export const ATTENTION_SIGNALS: TaskSignal[] = ["repeat", "failed"];
const SIGNAL_RANK: TaskSignal[] = [
  ...ATTENTION_SIGNALS,
  "running",
  "waiting",
  "held",
  "queued",
  "other",
  "noSession",
];

/** How the server's recorded wait reason groups on the board. */
const WAIT_SIGNALS: Record<NativeWaitReason, TaskSignal> = {
  failed: "failed",
  hold: "held",
  approval: "held",
  blocked: "held",
  wip_queue: "queued",
  queued_messages: "queued",
  waiting_input: "waiting",
};

/**
 * One task's most urgent signal. `repeating` holds the tasks the move-rate
 * rule flagged. The wait reason is the server's; nothing is guessed from
 * task or step names.
 */
export function taskSignal(task: NativeTask, repeating: ReadonlySet<string>): TaskSignal {
  if (repeating.has(task.task_id) && !isTerminalTask(task)) return "repeat";
  if (task.running_sessions > 0 || task.session_state === "RUNNING") return "running";
  if (task.wait_reason) return WAIT_SIGNALS[task.wait_reason];
  if (!task.session_id) return "noSession";
  return "other";
}

/** The localized label key for one recorded wait reason. */
export function waitReasonLabelKey(reason: NativeWaitReason): string {
  return `sidebar:controlSummary.reason.${reason}`;
}

/** Attention first, then running and waiting work; most recent change first within a signal. */
export function sortBySignal<T extends { signal: TaskSignal; task: NativeTask }>(rows: T[]): T[] {
  return [...rows].sort(
    (a, b) =>
      SIGNAL_RANK.indexOf(a.signal) - SIGNAL_RANK.indexOf(b.signal) ||
      Date.parse(b.task.updated_at) - Date.parse(a.task.updated_at),
  );
}
