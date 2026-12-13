import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { pickFreshestStatusSummary } from "@/lib/task-status-summary";
import type {
  TaskOverview,
  TaskOverviewPatch,
  TaskOverviewState,
  TaskOverviewRead,
} from "./task-overview-types";

export function mergeTaskOverview(
  current: TaskOverview | undefined,
  patch: TaskOverviewPatch,
): TaskOverview {
  if (current === patch) return current;
  const next = mergeTaskOverviewPatch(current, patch) as TaskOverview;
  if (!current) return next;
  // Reuse equal projection fields so an unchanged HTTP row keeps its canonical identity.
  for (const key of Object.keys(next) as Array<keyof TaskOverview>) {
    if (equalOverviewValue(next[key], current[key])) {
      Object.assign(next, { [key]: current[key] });
    }
  }
  const keys = Object.keys(next) as Array<keyof TaskOverview>;
  return keys.every((key) => Object.is(next[key], current[key])) &&
    Object.keys(current).every((key) => key in next)
    ? current
    : next;
}

export function isStaleTaskOverviewPatch(
  current: TaskOverviewPatch | undefined,
  patch: TaskOverviewPatch,
): boolean {
  const before = parseStrictRfc3339Timestamp(current?.updatedAt?.replace(" ", "T"));
  const incoming = parseStrictRfc3339Timestamp(patch.updatedAt?.replace(" ", "T"));
  return before !== null && incoming !== null && incoming < before;
}

function isNewerTaskOverviewPatch(
  current: TaskOverviewPatch | undefined,
  patch: TaskOverviewPatch,
): boolean {
  const before = parseStrictRfc3339Timestamp(current?.updatedAt?.replace(" ", "T"));
  const incoming = parseStrictRfc3339Timestamp(patch.updatedAt?.replace(" ", "T"));
  return before !== null && incoming !== null && incoming > before;
}

function hasCanonicalFields(patch: TaskOverviewPatch): boolean {
  return (
    Object.hasOwn(patch, "description") ||
    Object.hasOwn(patch, "metadata") ||
    Object.hasOwn(patch, "repositories")
  );
}

function retainCanonicalOverviewFields(next: TaskOverviewPatch, current: TaskOverviewPatch): void {
  next.description = current.description;
  next.descriptionTruncated = false;
  next.metadata = current.metadata;
  next.repositories = current.repositories;
  next.projection = "full";
}

// eslint-disable-next-line complexity, sonarjs/cognitive-complexity -- three-state provenance needs explicit transition handling.
function mergeTaskOverviewPatch(
  current: TaskOverviewPatch | undefined,
  patch: TaskOverviewPatch,
): TaskOverviewPatch {
  if (!current) {
    return { ...patch } as TaskOverviewPatch;
  }
  if (isStaleTaskOverviewPatch(current, patch)) {
    // A stale row must not claim stage or canonical fields, but an
    // independently fresh status summary still wins.
    const stale = { ...current } as TaskOverviewPatch;
    if (Object.hasOwn(patch, "statusSummary") || Object.hasOwn(current, "statusSummary")) {
      stale.statusSummary = pickFreshestStatusSummary(patch.statusSummary, current.statusSummary);
    }
    return stale;
  }

  const newer = isNewerTaskOverviewPatch(current, patch);
  const currentProjection = current.projection;
  const incomingProjection = patch.projection;
  const next = { ...current, ...patch } as TaskOverviewPatch;

  if (!newer && incomingProjection === "partial") {
    // A same-version lifecycle event never promotes or downgrades provenance.
    if (currentProjection) next.projection = currentProjection;
  } else if (newer && incomingProjection === "partial") {
    // A newer event-only stub is unconfirmed even when the previous row was
    // canonical, so the next edit/preview opens a canonical hydration read.
    if (
      !hasCanonicalFields(patch) ||
      currentProjection === "full" ||
      currentProjection === "summary"
    ) {
      next.projection = "partial";
    }
    next.descriptionTruncated = false;
  } else if (!newer && incomingProjection === "summary") {
    if (currentProjection === "full") {
      retainCanonicalOverviewFields(next, current);
    } else {
      next.projection = "summary";
      if (patch.descriptionTruncated !== true) next.descriptionTruncated = false;
    }
  } else if (!newer && incomingProjection === "full") {
    next.projection = "full";
    if (current.descriptionTruncated === true || patch.descriptionTruncated === true) {
      next.descriptionTruncated = false;
    }
  } else if (newer) {
    next.projection = incomingProjection ?? currentProjection;
    if (next.projection === "full") {
      next.descriptionTruncated = false;
    } else if (next.projection === "summary" && patch.descriptionTruncated !== true) {
      next.descriptionTruncated = false;
    }
  } else if (!incomingProjection && currentProjection) {
    next.projection = currentProjection;
  }

  if (
    Object.hasOwn(patch, "statusSummary") ||
    (current && Object.hasOwn(current, "statusSummary"))
  ) {
    next.statusSummary = pickFreshestStatusSummary(patch.statusSummary, current?.statusSummary);
  }
  return next;
}

function equalOverviewValue(left: unknown, right: unknown): boolean {
  if (Object.is(left, right)) return true;
  return Boolean(
    left &&
    right &&
    typeof left === "object" &&
    typeof right === "object" &&
    JSON.stringify(left) === JSON.stringify(right),
  );
}

/** A bounded journal protects in-flight reads, including rows not yet resident. */
export function recordTaskOverviewChange(
  state: TaskOverviewState,
  taskId: string,
  patch: TaskOverviewPatch | null,
): TaskOverviewState {
  const reads = { ...state.reads };
  const byId = { ...state.byId };
  const statusSummariesById = { ...state.statusSummariesById };
  if (patch === null) delete byId[taskId];
  else if (byId[taskId]) byId[taskId] = mergeTaskOverview(byId[taskId], patch);
  if (patch === null) {
    delete statusSummariesById[taskId];
  } else if (
    patch.statusSummary &&
    Object.values(state.statusSummaryOwners).some((ids) => ids.includes(taskId))
  ) {
    const summary = pickFreshestStatusSummary(patch.statusSummary, statusSummariesById[taskId]);
    if (summary) statusSummariesById[taskId] = summary;
  }
  let overflow = false;
  const encoder = new TextEncoder();
  for (const [id, read] of Object.entries(reads)) {
    const previous = read.changes[taskId];
    const change =
      patch === null || previous === null ? null : mergeTaskOverviewPatch(previous, patch);
    const changes = { ...read.changes, [taskId]: change };
    const previousBytes = Object.hasOwn(read.changes, taskId)
      ? encoder.encode(JSON.stringify([taskId, previous])).byteLength
      : 0;
    const bytes =
      read.bytes - previousBytes + encoder.encode(JSON.stringify([taskId, change])).byteLength;
    if (Object.keys(changes).length > 1000 || bytes > 1024 * 1024) {
      delete reads[id];
      overflow = true;
    } else {
      reads[id] = { ...read, changes, bytes };
    }
  }
  return {
    ...state,
    byId,
    statusSummariesById,
    reads,
    generation: state.generation + Number(overflow),
  };
}

export function reconcileTaskOverviewRead(
  state: TaskOverviewState,
  tasks: TaskOverview[],
  readId?: string,
  includeLiveMembership = false,
): TaskOverview[] | null {
  const read = readId ? state.reads[readId] : undefined;
  if (readId && (!read || read.scope !== state.scope)) return null;
  const reconciled = tasks.flatMap((task) => {
    const change = read?.changes[task.id];
    if (change === null) return [];
    const merged = mergeTaskOverview(state.byId[task.id], task);
    return [change ? mergeTaskOverview(merged, change) : merged];
  });
  if (includeLiveMembership && read) {
    const ids = new Set(tasks.map((task) => task.id));
    for (const [id, change] of Object.entries(read.changes)) {
      if (change && !ids.has(id) && state.byId[id])
        reconciled.push(mergeTaskOverview(state.byId[id], change));
    }
  }
  return reconciled;
}

export function recordAcceptedTaskStages(
  state: TaskOverviewState,
  read: TaskOverviewRead,
  incoming: TaskOverview[],
): TaskOverviewState {
  if (read.scope !== state.scope) return state;
  let next = state;
  for (const task of incoming) {
    const current = state.byId[task.id];
    const change = read.changes[task.id];
    if (
      !current ||
      current.workflowId !== task.workflowId ||
      current.workspaceId !== task.workspaceId ||
      !Object.hasOwn(task, "workflowStepId") ||
      isStaleTaskOverviewPatch(current, task) ||
      change === null ||
      (change && Object.hasOwn(change, "workflowStepId"))
    )
      continue;
    next = recordTaskOverviewChange(next, task.id, {
      id: task.id,
      workflowStepId: task.workflowStepId,
    });
  }
  return next;
}
