import type { StoreApi } from "zustand";
import { fetchTaskSessionConditional } from "@/lib/api";
import { buildSessionModelsState } from "@/lib/state/slices/session-runtime/model-hydration";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { captureTaskSessionHydrationEpoch } from "@/lib/state/slices/session/hydration-epochs";
import { isStaleSessionStateEvent } from "@/lib/session-state";
import { mergeCopilotManagedPluginsWarningAt } from "@/lib/copilot-managed-plugins-warning";
import { mergeSessionNotices } from "@/lib/session-notices";

const BUSY_SESSION_STATES = new Set(["STARTING", "RUNNING", "CREATED"]);
const RECONCILE_POLL_INITIAL_DELAY_MS = 750;
const RECONCILE_POLL_MAX_MS = 30_000;

type Reconciliation = {
  consumers: number;
  inFlight: boolean;
  startedAt: number;
  etag: string | null;
  requestGeneration: number;
  nextDelayMs: number;
  timer?: ReturnType<typeof setTimeout>;
};

type ReconciliationRequest = {
  generation: number;
  hydrationEpochAtRequestStart: ReturnType<typeof captureTaskSessionHydrationEpoch>;
};

const reconciliationsByStore = new WeakMap<StoreApi<AppState>, Map<string, Reconciliation>>();

function reconciliationMap(store: StoreApi<AppState>): Map<string, Reconciliation> {
  let reconciliations = reconciliationsByStore.get(store);
  if (!reconciliations) {
    reconciliations = new Map();
    reconciliationsByStore.set(store, reconciliations);
  }
  return reconciliations;
}

function stillOwnsReconciliation(
  reconciliations: Map<string, Reconciliation>,
  sessionId: string,
  reconciliation: Reconciliation,
): boolean {
  return reconciliations.get(sessionId) === reconciliation;
}

/**
 * Starts or joins one bounded state-reconciliation loop per app store/session.
 * Multiple `useSession` consumers share the same HTTP polling owner, matching
 * the WebSocket client's keyed subscription deduplication.
 */
export function acquireSessionStateReconciliation(
  store: StoreApi<AppState>,
  sessionId: string,
): () => void {
  const reconciliations = reconciliationMap(store);
  const existing = reconciliations.get(sessionId);
  if (existing) {
    if (existing.consumers === 0) {
      existing.startedAt = Date.now();
      existing.nextDelayMs = RECONCILE_POLL_INITIAL_DELAY_MS;
    }
    existing.consumers += 1;
    return () => releaseReconciliation(reconciliations, sessionId, existing);
  }

  const reconciliation: Reconciliation = {
    consumers: 1,
    inFlight: false,
    startedAt: Date.now(),
    etag: null,
    requestGeneration: 0,
    nextDelayMs: RECONCILE_POLL_INITIAL_DELAY_MS,
  };
  reconciliations.set(sessionId, reconciliation);

  const scheduleNext = (requestGeneration: number) => {
    if (!stillOwnsReconciliation(reconciliations, sessionId, reconciliation)) return;
    reconciliation.inFlight = false;
    if (reconciliation.consumers === 0) {
      reconciliations.delete(sessionId);
      return;
    }
    if (requestGeneration !== reconciliation.requestGeneration) {
      reconciliation.startedAt = Date.now();
      reconciliation.etag = null;
      reconciliation.nextDelayMs = RECONCILE_POLL_INITIAL_DELAY_MS;
      reconcile();
      return;
    }
    const current = store.getState().taskSessions.items[sessionId];
    if (current && !BUSY_SESSION_STATES.has(current.state)) return;
    const elapsed = Date.now() - reconciliation.startedAt;
    if (elapsed >= RECONCILE_POLL_MAX_MS) return;
    const delay = reconciliation.nextDelayMs;
    if (elapsed + delay > RECONCILE_POLL_MAX_MS) return;
    reconciliation.nextDelayMs = Math.min(delay * 2, RECONCILE_POLL_MAX_MS);
    reconciliation.timer = setTimeout(reconcile, delay);
  };

  function reconcile() {
    reconciliation.inFlight = true;
    const requestGeneration = reconciliation.requestGeneration;
    const hydrationEpochAtRequestStart = captureTaskSessionHydrationEpoch(
      store.getState(),
      sessionId,
    );
    readAndReconcile(store, sessionId, reconciliation, reconciliations, {
      generation: requestGeneration,
      hydrationEpochAtRequestStart,
    })
      .catch(() => {})
      .finally(() => scheduleNext(requestGeneration));
  }

  reconcile();
  return () => releaseReconciliation(reconciliations, sessionId, reconciliation);
}

async function readAndReconcile(
  store: StoreApi<AppState>,
  sessionId: string,
  reconciliation: Reconciliation,
  reconciliations: Map<string, Reconciliation>,
  request: ReconciliationRequest,
): Promise<void> {
  const { generation: requestGeneration, hydrationEpochAtRequestStart } = request;
  const owns = () =>
    reconciliation.consumers > 0 &&
    reconciliation.requestGeneration === requestGeneration &&
    stillOwnsReconciliation(reconciliations, sessionId, reconciliation);
  if (!owns()) return;

  let result = reconciliation.etag
    ? await fetchTaskSessionConditional(sessionId, reconciliation.etag)
    : await fetchTaskSessionConditional(sessionId);
  if (!owns()) return;

  if (result.status === "not-modified") {
    if (store.getState().taskSessions.items[sessionId]) return;

    // A 304 can only reuse a full representation held by this owner. If the
    // store entry disappeared while the request was in flight, clear the
    // validator and immediately recover with an unconditional snapshot.
    reconciliation.etag = null;
    result = await fetchTaskSessionConditional(sessionId);
    if (!owns() || result.status === "not-modified") return;
  }

  const session = result.data.session;
  if (!session) return;

  if (result.etag && result.etag === reconciliation.etag) return;
  if (!applySessionSnapshot(store, sessionId, session, hydrationEpochAtRequestStart)) {
    if (result.etag !== reconciliation.etag) reconciliation.etag = null;
    return;
  }
  reconciliation.etag = result.etag;
}

function applySessionSnapshot(
  store: StoreApi<AppState>,
  sessionId: string,
  session: TaskSession,
  hydrationEpochAtRequestStart: ReturnType<typeof captureTaskSessionHydrationEpoch>,
): boolean {
  const current = store.getState().taskSessions.items[sessionId];
  if (isStaleSessionStateEvent(current, session.updated_at)) {
    if (current) {
      const warningSnapshot = mergeStaleSessionWarnings(current, session);
      if (warningSnapshot) {
        store
          .getState()
          .setTaskSession({ ...current, ...warningSnapshot }, hydrationEpochAtRequestStart);
      }
    }
    return false;
  }
  store.getState().setTaskSession(session, hydrationEpochAtRequestStart);
  const modelState = buildSessionModelsState(session);
  if (modelState.sessionModels && !store.getState().sessionModels.bySessionId[sessionId]) {
    store.getState().hydrate(modelState);
  }
  return true;
}

function mergeStaleSessionWarnings(
  current: TaskSession,
  incoming: TaskSession,
): Partial<TaskSession> | null {
  const managedPluginsAt = mergeCopilotManagedPluginsWarningAt(
    current.copilot_managed_plugins_warning_at,
    incoming.copilot_managed_plugins_warning_at,
  );
  const notices = mergeSessionNotices(current.session_notices, incoming.session_notices);
  if (
    notices === current.session_notices &&
    managedPluginsAt === current.copilot_managed_plugins_warning_at
  ) {
    return null;
  }
  return {
    session_notices: notices,
    copilot_managed_plugins_warning_at: managedPluginsAt,
  };
}

/**
 * Reconciles one warning-bearing session snapshot after the WebSocket
 * subscription becomes ready. This closes the gap between the initial detail
 * read and server-side subscription registration without publishing again.
 */
export async function reconcileSessionStateNow(
  store: StoreApi<AppState>,
  sessionId: string,
): Promise<void> {
  const hydrationEpochAtRequestStart = captureTaskSessionHydrationEpoch(
    store.getState(),
    sessionId,
  );
  const result = await fetchTaskSessionConditional(sessionId);
  if (result.status !== "ok" || !result.data.session) return;
  applySessionSnapshot(store, sessionId, result.data.session, hydrationEpochAtRequestStart);
}

function releaseReconciliation(
  reconciliations: Map<string, Reconciliation>,
  sessionId: string,
  reconciliation: Reconciliation,
): void {
  if (!stillOwnsReconciliation(reconciliations, sessionId, reconciliation)) return;
  reconciliation.consumers -= 1;
  if (reconciliation.consumers > 0) return;
  reconciliation.requestGeneration += 1;
  reconciliation.etag = null;
  reconciliation.nextDelayMs = RECONCILE_POLL_INITIAL_DELAY_MS;
  if (reconciliation.timer) clearTimeout(reconciliation.timer);
  // Keep an in-flight owner registered until its request settles. React can
  // replace one useSession consumer with another during the same navigation;
  // deleting immediately would start a duplicate authoritative fetch while
  // the first request is still pending.
  if (reconciliation.inFlight) return;
  reconciliations.delete(sessionId);
}
