import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError } from "@/lib/api/client";
import {
  invalidateBackupList,
  useBackupListScope,
  type BackupListScope,
} from "./backup-list-query";
import {
  observeBackupPreparation,
  type BackupPreparationCorrelation,
  type RetentionPreparationStatus,
} from "./backup-preparation-correlation";

// Shared status and mutation lifecycle of the install-wide retention policies.
// Each policy owns its record shape and endpoints; reading, polling, mutation
// fencing, accepted-operation tracking, and backup correlation are one contract.
export type RetentionStatus = RetentionPreparationStatus & {
  stored_policy_reset?: boolean;
  operation?: { id: string; state: string };
  last_analysis?: unknown;
  last_run?: unknown;
};
type OperationAccepted = { operation_id: string };
export type RetentionPolicyApi<
  S extends RetentionStatus,
  U extends { revision: number; backup_choice?: string },
  A,
> = {
  fetch: () => Promise<S>;
  save: (update: U) => Promise<S>;
  analyze: (draft: A) => Promise<OperationAccepted>;
  run: (revision: number) => Promise<OperationAccepted>;
  cancel: (operationId: string) => Promise<S>;
  cancelPreparation?: (revision: number) => Promise<S>;
};

type Lifetime = {
  epoch: number;
  mounted: boolean;
  mutating: boolean;
  reading: Promise<void> | null;
  generation: number;
  scope: BackupListScope;
  preparation: BackupPreparationCorrelation;
};
type AcceptedOperation = {
  id: string;
  kind: "analysis" | "cleanup";
  previousId: string | null;
};
type AcceptedOperationRef = { current: AcceptedOperation | null };
type LifetimeRef = { current: Lifetime };
type RetentionMutation = <T>(request: () => Promise<T>, accept: (value: T) => void) => Promise<T>;
type RetentionStatusOptions<S extends RetentionStatus> = {
  owner: LifetimeRef;
  acceptedOperation: AcceptedOperationRef;
  backupScope: ReturnType<typeof useBackupListScope>;
  queryClient: ReturnType<typeof useQueryClient>;
  setStatus: (value: S | null) => void;
  setStatusError: (value: unknown) => void;
  setAcceptedId: (value: string | null) => void;
};
type Updates = {
  pending: (value: boolean) => void;
  actionError: (cause: unknown) => void;
  clearErrors: () => void;
};

function operationObserved(status: RetentionStatus, accepted: AcceptedOperation) {
  if (status.stored_policy_reset) return true;
  const latest = accepted.kind === "analysis" ? status.last_analysis : status.last_run;
  const latestId = operationID(latest);
  if (latestId === accepted.id) return true;
  if (status.operation?.id === accepted.id) return status.operation.state !== "running";
  return latestId !== null && latestId !== accepted.previousId;
}

function operationID(value: unknown): string | null {
  if (typeof value !== "object" || value === null) return null;
  const id = (value as { id?: unknown }).id;
  return typeof id === "string" ? id : null;
}

function loadStatus<S>(
  owner: Lifetime,
  fetchStatus: () => Promise<S>,
  accept: (value: S) => void,
  recover: () => void,
  fail: (cause: unknown) => void,
) {
  if (owner.mutating) return Promise.resolve();
  if (owner.reading) return owner.reading;
  const { epoch, generation } = owner;
  const current = () => owner.mounted && owner.epoch === epoch && owner.generation === generation;
  const request = fetchStatus()
    .then((next) => {
      if (current()) {
        accept(next);
        recover();
      }
    })
    .catch((cause: unknown) => {
      if (current()) fail(cause);
    })
    .finally(() => {
      if (owner.reading === request) owner.reading = null;
    });
  owner.reading = request;
  return request;
}
async function performMutation<T>(
  owner: Lifetime,
  request: () => Promise<T>,
  accept: (value: T) => void,
  updates: Updates,
) {
  // i18n-exempt: machine-only conflict; the card renders a translated error category.
  if (owner.mutating) throw new ApiError("busy", 409, { code: "busy" });
  owner.mutating = true;
  const mutationGeneration = ++owner.generation;
  owner.reading = null;
  const { epoch } = owner;
  const current = () =>
    owner.mounted && owner.epoch === epoch && owner.generation === mutationGeneration;
  updates.pending(true);
  updates.clearErrors();
  try {
    const result = await request();
    if (current()) accept(result);
    return result;
  } catch (cause) {
    if (current()) updates.actionError(cause);
    throw cause;
  } finally {
    if (current()) {
      owner.mutating = false;
      updates.pending(false);
    }
  }
}
function statusPollingInterval(active: boolean, preparing: boolean) {
  if (preparing) return 2000;
  if (active) return 5000;
  return 30000;
}
function useStatusPolling(reload: () => Promise<void>, active: boolean, preparing: boolean) {
  const interval = statusPollingInterval(active, preparing);
  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      await reload();
      if (!stopped) timer = setTimeout(poll, interval);
    };
    timer = setTimeout(poll, interval);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [interval, reload]);
}
function useAcceptedOperationRefresh(acceptedId: string | null, reload: () => Promise<void>) {
  useEffect(() => {
    if (!acceptedId) return;
    const timer = setTimeout(() => void reload(), 0);
    return () => clearTimeout(timer);
  }, [acceptedId, reload]);
}
function useRetentionLifetime(
  owner: { current: Lifetime },
  reload: () => Promise<void>,
  scopeKey: string,
) {
  useEffect(() => {
    const lifetime = owner.current;
    lifetime.mounted = true;
    void reload();
    return () => {
      lifetime.mounted = false;
      lifetime.epoch++;
      lifetime.reading = null;
    };
  }, [owner, reload, scopeKey]);
}
function useRetentionMutation(
  owner: { current: Lifetime },
  setPending: (value: boolean) => void,
  setStatusError: (value: unknown) => void,
  setActionError: (value: unknown) => void,
) {
  return useCallback(
    <T>(request: () => Promise<T>, accept: (value: T) => void) =>
      performMutation(owner.current, request, accept, {
        pending: setPending,
        actionError: setActionError,
        clearErrors: () => {
          setStatusError(null);
          setActionError(null);
        },
      }),
    [owner, setActionError, setPending, setStatusError],
  );
}
function useRetentionOwner(
  backupScope: ReturnType<typeof useBackupListScope>,
  acceptedOperation: AcceptedOperationRef,
  resetState: () => void,
): LifetimeRef {
  const owner = useRef<Lifetime | null>(null);
  if (owner.current === null) {
    owner.current = {
      epoch: 0,
      mounted: false,
      mutating: false,
      reading: null,
      generation: 0,
      scope: backupScope.captureScope(),
      preparation: { activeRevision: null, settledRevision: -1 },
    };
  }
  const lifetime = owner as { current: Lifetime };
  useLayoutEffect(() => {
    const current = lifetime.current;
    if (
      current.scope.identityKey === backupScope.identityKey &&
      current.scope.generation === backupScope.generation
    ) {
      return;
    }
    current.scope = backupScope.captureScope();
    current.epoch++;
    current.generation++;
    current.mutating = false;
    current.reading = null;
    current.preparation = { activeRevision: null, settledRevision: -1 };
    acceptedOperation.current = null;
    resetState();
  }, [
    acceptedOperation,
    backupScope.captureScope,
    backupScope.generation,
    backupScope.identityKey,
    lifetime,
    resetState,
  ]);
  return lifetime;
}

function useRetentionStatus<S extends RetentionStatus>({
  fetchStatus,
  owner,
  acceptedOperation,
  backupScope,
  queryClient,
  setStatus,
  setStatusError,
  setAcceptedId,
}: RetentionStatusOptions<S> & { fetchStatus: () => Promise<S> }) {
  const acceptStatus = useCallback(
    (next: S, saveCandidateRevision?: number) => {
      const current = owner.current;
      const observed = observeBackupPreparation(current.preparation, next, saveCandidateRevision);
      current.preparation = observed.correlation;
      setStatus(next);
      const accepted = acceptedOperation.current;
      if (!accepted || operationObserved(next, accepted)) {
        acceptedOperation.current = null;
        setAcceptedId(null);
      }
      if (observed.shouldInvalidate) {
        const settledScope = current.scope;
        void invalidateBackupList(queryClient, settledScope.identity, () =>
          backupScope.isCurrentScope(settledScope),
        );
      }
    },
    [acceptedOperation, backupScope.isCurrentScope, owner, queryClient, setAcceptedId, setStatus],
  );
  const reload = useCallback(
    () =>
      loadStatus(
        owner.current,
        fetchStatus,
        acceptStatus,
        () => setStatusError(null),
        setStatusError,
      ),
    [acceptStatus, fetchStatus, owner, setStatusError],
  );
  const refresh = useCallback(() => {
    setStatusError(null);
    return reload();
  }, [reload]);
  return { acceptStatus, reload, refresh };
}

function useRetentionPreparationCancellation<
  S extends RetentionStatus,
  U extends { revision: number; backup_choice?: string },
  A,
>(
  {
    api,
    backupScope,
    acceptedOperation,
    acceptStatus,
    setAcceptedId,
  }: {
    api: RetentionPolicyApi<S, U, A>;
    backupScope: ReturnType<typeof useBackupListScope>;
    acceptedOperation: AcceptedOperationRef;
    acceptStatus: (status: S) => void;
    setAcceptedId: (value: string | null) => void;
  },
  perform: RetentionMutation,
) {
  return useCallback(
    (revision: number) => {
      if (!api.cancelPreparation) {
        return Promise.reject(new ApiError("unsupported", 501, { code: "unsupported" }));
      }
      const writerScope = backupScope.captureScope();
      return perform(
        () => api.cancelPreparation!(revision),
        (next) => {
          if (!backupScope.isCurrentScope(writerScope)) return;
          acceptedOperation.current = null;
          setAcceptedId(null);
          acceptStatus(next);
        },
      );
    },
    [
      acceptStatus,
      acceptedOperation,
      api,
      backupScope.captureScope,
      backupScope.isCurrentScope,
      perform,
      setAcceptedId,
    ],
  );
}

function useAcceptedOperation(
  status: RetentionStatus | null,
  acceptedOperation: AcceptedOperationRef,
  setAcceptedId: (value: string | null) => void,
) {
  return useCallback(
    (result: { operation_id: string }, kind: AcceptedOperation["kind"]) => {
      const previous = kind === "analysis" ? status?.last_analysis : status?.last_run;
      acceptedOperation.current = {
        id: result.operation_id,
        kind,
        previousId: operationID(previous),
      };
      setAcceptedId(result.operation_id);
    },
    [acceptedOperation, setAcceptedId, status],
  );
}

function useRetentionOperations<
  S extends RetentionStatus,
  U extends { revision: number; backup_choice?: string },
  A,
>(
  {
    api,
    backupScope,
    status,
  }: {
    api: RetentionPolicyApi<S, U, A>;
    backupScope: ReturnType<typeof useBackupListScope>;
    status: S | null;
  },
  perform: RetentionMutation,
  acceptedOperation: AcceptedOperationRef,
  acceptStatus: (status: S, saveCandidateRevision?: number) => void,
  setAcceptedId: (value: string | null) => void,
) {
  const acceptOperation = useAcceptedOperation(status, acceptedOperation, setAcceptedId);
  const save = useCallback(
    (policy: U, options?: { backupChoiceAttempt?: boolean }) => {
      const writerScope = backupScope.captureScope();
      const candidateRevision =
        options?.backupChoiceAttempt && policy.backup_choice === "backup"
          ? policy.revision + 1
          : undefined;
      return perform(
        () => api.save(policy),
        (next) => {
          if (!backupScope.isCurrentScope(writerScope)) return;
          acceptedOperation.current = null;
          setAcceptedId(null);
          acceptStatus(next, candidateRevision);
        },
      );
    },
    [
      acceptStatus,
      acceptedOperation,
      api,
      backupScope.captureScope,
      backupScope.isCurrentScope,
      perform,
      setAcceptedId,
    ],
  );
  const analyze = useCallback(
    (draft: A) =>
      perform(
        () => api.analyze(draft),
        (result) => acceptOperation(result, "analysis"),
      ),
    [api, perform, acceptOperation],
  );
  const run = useCallback(
    (revision: number) =>
      perform(
        () => api.run(revision),
        (result) => acceptOperation(result, "cleanup"),
      ),
    [api, perform, acceptOperation],
  );
  const cancel = useCallback(
    (id: string) => {
      const writerScope = backupScope.captureScope();
      return perform(
        () => api.cancel(id),
        (next) => {
          if (!backupScope.isCurrentScope(writerScope)) return;
          acceptedOperation.current = null;
          setAcceptedId(null);
          acceptStatus(next);
        },
      );
    },
    [
      acceptStatus,
      acceptedOperation,
      api,
      backupScope.captureScope,
      backupScope.isCurrentScope,
      perform,
      setAcceptedId,
    ],
  );
  const cancelPreparation = useRetentionPreparationCancellation(
    { api, backupScope, acceptedOperation, acceptStatus, setAcceptedId },
    perform,
  );
  return { save, analyze, run, cancel, cancelPreparation };
}

// useRetentionPolicy drives one retention policy's status and operations. The
// api object must be stable (module scope), because it keys the callbacks.
export function useRetentionPolicy<
  S extends RetentionStatus,
  U extends { revision: number; backup_choice?: string },
  A,
>(api: RetentionPolicyApi<S, U, A>) {
  const backupScope = useBackupListScope();
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<S | null>(null);
  const [statusError, setStatusError] = useState<unknown>(null);
  const [actionError, setActionError] = useState<unknown>(null);
  const [pending, setPending] = useState(false);
  const [acceptedId, setAcceptedId] = useState<string | null>(null);
  const acceptedOperation = useRef<AcceptedOperation | null>(null);
  const resetState = useCallback(() => {
    setStatus(null);
    setStatusError(null);
    setActionError(null);
    setPending(false);
    setAcceptedId(null);
  }, []);
  const owner = useRetentionOwner(backupScope, acceptedOperation, resetState);
  const { acceptStatus, reload, refresh } = useRetentionStatus<S>({
    fetchStatus: api.fetch,
    owner,
    acceptedOperation,
    backupScope,
    queryClient,
    setStatus,
    setStatusError,
    setAcceptedId,
  });
  useAcceptedOperationRefresh(acceptedId, reload);
  useRetentionLifetime(owner, reload, backupScope.identityKey);
  const preparing =
    status?.preparation.state === "pending" || status?.preparation.state === "running";
  const active = Boolean(acceptedId || preparing || status?.operation?.state === "running");
  useStatusPolling(reload, active, preparing);
  const perform = useRetentionMutation(owner, setPending, setStatusError, setActionError);
  const operations = useRetentionOperations(
    { api, backupScope, status },
    perform,
    acceptedOperation,
    acceptStatus,
    setAcceptedId,
  );
  return {
    status,
    error: actionError ?? statusError,
    statusError,
    actionError,
    pending,
    active,
    preparing,
    acceptedId,
    captureScope: backupScope.captureScope,
    isCurrentScope: backupScope.isCurrentScope,
    reload,
    refresh,
    ...operations,
  };
}
