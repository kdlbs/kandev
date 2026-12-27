import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import {
  getSessionShutdownEntryFromStore,
  type SessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";
import type {
  SessionActionFeedback,
  SessionShutdownDeps,
  ShutdownResult,
} from "./session-shutdown-types";

let nextShutdownOperationId = 0;

export function allocateShutdownOperationId(): number {
  nextShutdownOperationId += 1;
  return nextShutdownOperationId;
}

export function isShutdownOperationCurrent(
  deps: Pick<SessionShutdownDeps, "store">,
  entry: SessionShutdownEntry,
): boolean {
  const current = getSessionShutdownEntryFromStore(deps.store, entry.taskId, entry.sessionId);
  return current?.operationId === entry.operationId;
}

type RemovalOwner = { operationId: number; confirmRemoval: () => void };
const removalOwners = new WeakMap<object, Map<string, RemovalOwner>>();

function ownerMap(store: object, create: boolean): Map<string, RemovalOwner> | undefined {
  let map = removalOwners.get(store);
  if (!map && create) {
    map = new Map();
    removalOwners.set(store, map);
  }
  return map;
}

export function rememberRemovalOwner(
  store: StoreApi<AppState>,
  entry: SessionShutdownEntry,
  confirmRemoval: () => void,
): void {
  ownerMap(store, true)!.set(`${entry.taskId}:${entry.sessionId}`, {
    operationId: entry.operationId,
    confirmRemoval,
  });
}

export function getRemovalOwner(
  store: StoreApi<AppState>,
  taskId: string,
  sessionId: string,
): (() => void) | undefined {
  return ownerMap(store, false)?.get(`${taskId}:${sessionId}`)?.confirmRemoval;
}

export function takeRemovalOwner(
  store: StoreApi<AppState>,
  entry: SessionShutdownEntry,
): (() => void) | undefined {
  const map = ownerMap(store, false);
  if (!map) return undefined;
  const key = `${entry.taskId}:${entry.sessionId}`;
  const owner = map.get(key);
  if (!owner || owner.operationId !== entry.operationId) return undefined;
  map.delete(key);
  return owner.confirmRemoval;
}

export function releaseRemovalOwner(
  store: StoreApi<AppState>,
  taskId: string,
  sessionId: string,
): void {
  ownerMap(store, false)?.delete(`${taskId}:${sessionId}`);
}

type InFlightReconciliation = {
  operationId: number;
  promise: Promise<ShutdownResult>;
};

const reconciliations = new WeakMap<object, Map<string, InFlightReconciliation>>();

function reconciliationMap(
  store: object,
  create: boolean,
): Map<string, InFlightReconciliation> | undefined {
  let map = reconciliations.get(store);
  if (!map && create) {
    map = new Map();
    reconciliations.set(store, map);
  }
  return map;
}

/** Coalesces all reads for one session operation under a single in-flight owner. */
export function reconcileOnce(
  store: StoreApi<AppState>,
  entry: SessionShutdownEntry,
  run: () => Promise<ShutdownResult>,
): Promise<ShutdownResult> {
  const map = reconciliationMap(store, true)!;
  const key = `${entry.taskId}:${entry.sessionId}`;
  const existing = map.get(key);
  if (existing && existing.operationId === entry.operationId) {
    return existing.promise;
  }
  const promise = Promise.resolve().then(run);
  const record = { operationId: entry.operationId, promise };
  map.set(key, record);
  const clear = () => {
    if (map.get(key) === record) map.delete(key);
  };
  promise.then(clear, clear);
  return promise;
}

export type { SessionActionFeedback };
