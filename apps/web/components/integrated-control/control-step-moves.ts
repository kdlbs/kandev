import type { NativeEvent, NativeHistory } from "@/lib/types/control-native";

/** A recorded history event, tagged with the workspace whose read returned it. */
export type ControlEvent = NativeEvent & { workspace_id: string };

export const STEP_MOVE_KIND = "task_moved";
/** A task moving this many times inside the window is flagged as repeating. */
export const REPEAT_THRESHOLD = 10;
export const REPEAT_WINDOW_MS = 60 * 60_000;

/** Every workspace's events in one list, newest first; ties keep a stable order. */
export function mergeHistories(rows: ReadonlyArray<NativeHistory | undefined>): ControlEvent[] {
  return rows
    .flatMap((data) =>
      data ? data.events.map((event) => ({ ...event, workspace_id: data.workspace_id })) : [],
    )
    .sort(
      (a, b) =>
        Date.parse(b.occurred_at) - Date.parse(a.occurred_at) ||
        `${a.workspace_id}:${a.id}`.localeCompare(`${b.workspace_id}:${b.id}`),
    );
}

export type RepeatedMoves = {
  taskId: string;
  workspaceId: string;
  title?: string;
  count: number;
  start: string;
  end: string;
};

const at = (event: ControlEvent) => Date.parse(event.occurred_at);

/**
 * Tasks whose step moves reach the threshold inside any window of the given
 * length. The densest window is reported, with its first and last move.
 */
export function repeatedMoves(
  events: ControlEvent[],
  threshold = REPEAT_THRESHOLD,
  windowMs = REPEAT_WINDOW_MS,
): Map<string, RepeatedMoves> {
  const byTask = new Map<string, ControlEvent[]>();
  for (const event of events) {
    if (event.kind !== STEP_MOVE_KIND || !event.task_id || Number.isNaN(at(event))) continue;
    byTask.set(event.task_id, [...(byTask.get(event.task_id) ?? []), event]);
  }
  const result = new Map<string, RepeatedMoves>();
  for (const [taskId, moves] of byTask) {
    const sorted = [...moves].sort((a, b) => at(a) - at(b));
    let best = { count: 0, first: 0, last: 0 };
    let first = 0;
    for (let last = 0; last < sorted.length; last++) {
      while (at(sorted[last]) - at(sorted[first]) > windowMs) first++;
      if (last - first + 1 > best.count) best = { count: last - first + 1, first, last };
    }
    if (best.count < threshold) continue;
    const latest = sorted[sorted.length - 1];
    result.set(taskId, {
      taskId,
      workspaceId: latest.workspace_id,
      title: latest.title,
      count: best.count,
      start: sorted[best.first].occurred_at,
      end: sorted[best.last].occurred_at,
    });
  }
  return result;
}

export type HistoryItem =
  | { type: "event"; event: ControlEvent }
  | { type: "moves"; taskId: string; events: ControlEvent[]; start: string; end: string };

/**
 * Folds a task's consecutive step moves into one item. `events` must be newest
 * first. Moves stay in one run while no other event of the same task falls
 * between them and each gap is at most `gapMs`; a run of one move stays a
 * plain event.
 */
export function historyItems(events: ControlEvent[], gapMs = REPEAT_WINDOW_MS): HistoryItem[] {
  const items: HistoryItem[] = [];
  const open = new Map<string, Extract<HistoryItem, { type: "moves" }>>();
  for (const event of events) {
    const taskId = event.task_id;
    if (event.kind !== STEP_MOVE_KIND || !taskId) {
      if (taskId) open.delete(taskId);
      items.push({ type: "event", event });
      continue;
    }
    const run = open.get(taskId);
    if (run && at(run.events[run.events.length - 1]) - at(event) <= gapMs) {
      run.events.push(event);
      run.start = event.occurred_at;
      continue;
    }
    const next = {
      type: "moves" as const,
      taskId,
      events: [event],
      start: event.occurred_at,
      end: event.occurred_at,
    };
    open.set(taskId, next);
    items.push(next);
  }
  return items.map((item) =>
    item.type === "moves" && item.events.length === 1
      ? { type: "event", event: item.events[0] }
      : item,
  );
}
