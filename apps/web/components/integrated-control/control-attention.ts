import type { NativeTask } from "@/lib/types/control-native";
import { taskSignal } from "./control-signals";
import type { RepeatedMoves } from "./control-step-moves";

export type AttentionKind = "repeat" | "failed" | "config";

export type AttentionItem = {
  kind: AttentionKind;
  scope: "task" | "global";
  workspaceId?: string;
  task?: NativeTask;
  repeat?: RepeatedMoves;
  /** For the coordinator rule: how many workspaces have none. */
  workspaceCount?: number;
};

export type AttentionInput = {
  workspaceIds: string[];
  tasks: NativeTask[];
  repeats: Map<string, RepeatedMoves>;
  coordinators: { enabled: boolean; known: boolean; total: number };
};

const ORDER: Record<AttentionKind, number> = { repeat: 0, failed: 1, config: 2 };

/**
 * The rows the overview raises for a person, from recorded state only: a task
 * moving between steps at the repeat rate, a failed primary session on
 * unfinished work, and coordinators switched on with none configured. Each
 * task appears once, under its most urgent signal.
 */
export function buildAttention(input: AttentionInput): AttentionItem[] {
  const items: AttentionItem[] = [];
  const repeating = new Set(input.repeats.keys());
  const seen = new Set<string>();
  for (const task of input.tasks) {
    seen.add(task.task_id);
    const signal = taskSignal(task, repeating);
    if (signal !== "repeat" && signal !== "failed") continue;
    items.push({
      kind: signal,
      scope: "task",
      workspaceId: task.workspace_id,
      task,
      repeat: input.repeats.get(task.task_id),
    });
  }
  // A repeating task outside the loaded rows (archived, or past the page) still counts.
  for (const repeat of input.repeats.values()) {
    if (seen.has(repeat.taskId)) continue;
    items.push({ kind: "repeat", scope: "task", workspaceId: repeat.workspaceId, repeat });
  }
  const { enabled, known, total } = input.coordinators;
  if (enabled && known && total === 0 && input.workspaceIds.length > 0)
    items.push({ kind: "config", scope: "global", workspaceCount: input.workspaceIds.length });
  return items.sort((a, b) => ORDER[a.kind] - ORDER[b.kind] || since(a) - since(b));
}

/** When the condition was last recorded as changing; earlier sorts first. */
function since(item: AttentionItem): number {
  const value = item.task?.updated_at ?? item.repeat?.end;
  const time = value ? Date.parse(value) : NaN;
  return Number.isNaN(time) ? Number.MAX_SAFE_INTEGER : time;
}

export function countAttention(items: AttentionItem[]): Record<AttentionKind | "all", number> {
  const counts = { all: items.length, repeat: 0, failed: 0, config: 0 };
  for (const item of items) counts[item.kind] += 1;
  return counts;
}
