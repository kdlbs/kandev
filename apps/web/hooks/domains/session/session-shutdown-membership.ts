import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { listTaskSessions } from "@/lib/api/domains/session-api";
import type { TaskSession } from "@/lib/types/http";
import { captureTaskSessionHydrationEpochs } from "@/lib/state/slices/session/hydration-epochs";
import { getTaskSessionReads, publishTaskSessionMembership } from "@/lib/state/task-session-reads";
import { raceSharedRead } from "@/lib/state/shared-resource-reads";
import { applyMembership, isForbiddenError, isOffline } from "./session-shutdown-effects";
import type { SessionShutdownEntry } from "@/lib/session/session-shutdown-state";
import type { SessionShutdownDeps } from "./session-shutdown-types";

export const RECONCILIATION_MEMBERSHIP_TIMEOUT_MS = 15_000;

export type MembershipReadOutcome =
  | {
      kind: "sessions";
      sessions: TaskSession[];
      isCurrent: () => boolean;
      release: () => void;
    }
  | { kind: "stale" }
  | { kind: "offline" }
  | { kind: "denied" }
  | { kind: "checking_failed" };

function abortError(): Error {
  return new DOMException("The operation was aborted", "AbortError");
}

async function listTaskSessionsWithBudget(
  taskId: string,
  readSignal: AbortSignal,
  budgetSignal: AbortSignal,
) {
  if (readSignal.aborted || budgetSignal.aborted) throw abortError();
  return listTaskSessions(taskId, { cache: "no-store", init: { signal: readSignal } });
}

function storedRows(state: AppState, taskId: string): TaskSession[] {
  return state.taskSessionsByTask?.itemsByTaskId?.[taskId] ?? [];
}

function withPreservedDeleteTarget(
  store: StoreApi<AppState>,
  entry: Pick<SessionShutdownEntry, "taskId" | "sessionId" | "action">,
  sessions: TaskSession[],
): TaskSession[] {
  if (entry.action !== "delete" || sessions.some((row) => row.id === entry.sessionId)) {
    return sessions;
  }
  const currentRows = storedRows(store.getState(), entry.taskId);
  const targetIndex = currentRows.findIndex((row) => row.id === entry.sessionId);
  if (targetIndex < 0) return sessions;
  const preserved = [...sessions];
  preserved.splice(Math.min(targetIndex, preserved.length), 0, currentRows[targetIndex]);
  return preserved;
}

function validMembershipRow(value: unknown, taskId: string, ids: Set<string>): boolean {
  if (!value || typeof value !== "object") return false;
  const row = value as Partial<TaskSession>;
  if (typeof row.id !== "string" || row.id.trim() === "" || ids.has(row.id)) return false;
  if (typeof row.task_id !== "string" || row.task_id !== taskId) return false;
  if (typeof row.state !== "string" || row.state.trim() === "") return false;
  ids.add(row.id);
  return true;
}

function validMembershipSessions(response: unknown, taskId: string): TaskSession[] | null {
  if (!response || typeof response !== "object") return null;
  const { sessions, total } = response as { sessions?: unknown; total?: unknown };
  if (!Array.isArray(sessions)) return null;
  if (!Number.isInteger(total) || total !== sessions.length) return null;
  const ids = new Set<string>();
  for (const value of sessions) {
    if (!validMembershipRow(value, taskId, ids)) return null;
  }
  return sessions as TaskSession[];
}

/**
 * Reads current membership through the shared task-session read owner, merges
 * sessions added during the request, and refuses to publish or prove absence
 * from a superseded response.
 */
export async function readReconcileMembership(
  deps: SessionShutdownDeps,
  entry: Pick<SessionShutdownEntry, "taskId" | "sessionId" | "action">,
  isCurrentOperation: () => boolean,
): Promise<MembershipReadOutcome> {
  const store: StoreApi<AppState> = deps.store;
  const stateAtStart = store.getState();
  const idsAtStart = new Set(storedRows(stateAtStart, entry.taskId).map((row) => row.id));
  const epochs = captureTaskSessionHydrationEpochs(stateAtStart, entry.taskId);
  const reads = getTaskSessionReads(store);
  const release = reads.retain(entry.taskId);
  const generation = reads.generation(entry.taskId);
  const budget = new AbortController();
  const timer = setTimeout(() => budget.abort(), RECONCILIATION_MEMBERSHIP_TIMEOUT_MS);
  let keepLease = false;
  try {
    const response = await raceSharedRead(
      reads.read(
        entry.taskId,
        (signal) => listTaskSessionsWithBudget(entry.taskId, signal, budget.signal),
        { refresh: true },
      ),
      budget.signal,
    );
    if (!isCurrentOperation()) return { kind: "stale" };
    if (!reads.isCurrent(entry.taskId, generation)) return { kind: "checking_failed" };
    const sessions = validMembershipSessions(response, entry.taskId);
    if (!sessions) return { kind: "checking_failed" };
    const fetched = new Set(sessions.map((row) => row.id));
    const addedDuringRead = storedRows(store.getState(), entry.taskId).filter(
      (row) => !idsAtStart.has(row.id) && !fetched.has(row.id),
    );
    const merged = [...sessions, ...addedDuringRead];
    const applied = withPreservedDeleteTarget(store, entry, merged);
    applyMembership(store, entry.taskId, applied, epochs, fetched);
    publishTaskSessionMembership(store, reads, entry.taskId, generation, response);
    if (!isCurrentOperation()) return { kind: "stale" };
    if (!reads.isCurrent(entry.taskId, generation)) return { kind: "checking_failed" };
    keepLease = true;
    return {
      kind: "sessions",
      sessions: merged,
      isCurrent: () => isCurrentOperation() && reads.isCurrent(entry.taskId, generation),
      release,
    };
  } catch (error) {
    deps.log?.("[session-actions] reconciliation membership refresh failed", error);
    if (!isCurrentOperation()) return { kind: "stale" };
    if (isForbiddenError(error)) return { kind: "denied" };
    if (isOffline(deps, error)) return { kind: "offline" };
    return { kind: "checking_failed" };
  } finally {
    clearTimeout(timer);
    if (!keepLease) release();
  }
}
