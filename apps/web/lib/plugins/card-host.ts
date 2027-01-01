"use client";

import { useCallback, useEffect, useReducer, useRef, useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { createTask, fetchTask, listWorkflows, moveTask } from "@/lib/api/domains/kanban-api";
import { listWorkflowSteps } from "@/lib/api/domains/workflow-api";
import type { Workflow, WorkflowStep } from "@/lib/types/http";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { CardDataWriteResult, CardSendResult } from "./chat-card-api";
import { useCardSendToChat } from "./card-host-send";
import { useCardDownload, type CardDownloadInput, type CardDownloadMime } from "./card-download";

export type { CardDownloadInput, CardDownloadMime };

export type CardSavedState = {
  readonly loading: boolean;
  readonly saving: boolean;
  readonly error: string;
};

export type CardAction<Input> = {
  run: (input: Input) => Promise<boolean>;
  readonly pending: boolean;
  readonly error: string;
  readonly done: boolean;
};

export type CardWorkflow = {
  readonly name: string;
  readonly steps: readonly string[];
};

export type CardHostContext = {
  readonly workspaceId: string;
  readonly cardId: string;
  readonly data?: string;
  isLive(): boolean;
  canReadTasks(): boolean;
  canWriteTasks(): boolean;
  canSendToChat(): boolean;
  sendToChat(input: { text: string }): Promise<CardSendResult>;
  getSavedSnapshot(key: string): string;
  subscribeSaved(listener: () => void): () => void;
  writeSaved(
    key: string,
    value: unknown,
    options?: {
      revision?: number;
      update?: (previous: unknown) => unknown;
      scope?: { selection: number; changed: number; digest: string };
    },
  ): Promise<CardDataWriteResult>;
  flushSaved(key: string, options?: { interrupt?: boolean }): Promise<void>;
};

export type CardV1Api = {
  useSaved<T>(
    key: string,
    initial: T,
  ): [T, (next: T | ((previous: T) => T)) => void, CardSavedState];
  useInterval(callback: () => void, delayMs: number | null): void;
  useNow(intervalMs?: number): number;
  useDownload(): CardAction<CardDownloadInput>;
  useWorkflows(): {
    readonly loading: boolean;
    readonly error: string;
    readonly workflows: readonly CardWorkflow[];
  };
  useCreateTask(): CardAction<{
    title: string;
    prompt?: string;
    workflow?: string;
    step?: string;
  }>;
  useMoveTask(): CardAction<{ taskId: string; step: string }>;
  useSendToChat(): CardAction<{ text: string }>;
};

type SavedSnapshot = {
  loaded: boolean;
  hasValue: boolean;
  value?: unknown;
  revision: number;
  selection: number;
  changed: number;
  digest: string;
};
type LocalSavedValue<T> = {
  value: T;
  token: string;
  baseRevision: number;
  scope: { selection: number; changed: number; digest: string };
  dirty: boolean;
  generation: number;
  saving: boolean;
  error: string;
};

function parseSavedSnapshot(snapshot: string): SavedSnapshot {
  try {
    const [loaded, hasValue, value, revision, selection, changed, digest] = JSON.parse(
      snapshot,
    ) as [boolean, boolean, unknown?, number?, number?, number?, string?];
    return {
      loaded,
      hasValue,
      value,
      revision: revision ?? 0,
      selection: selection ?? 0,
      changed: changed ?? 0,
      digest: digest ?? "",
    };
  } catch {
    return { loaded: false, hasValue: false, revision: 0, selection: 0, changed: 0, digest: "" };
  }
}

function localSavedValue<T>(
  values: Map<string, LocalSavedValue<T>>,
  key: string,
  token: string,
  remote: SavedSnapshot,
  initial: T,
): LocalSavedValue<T> {
  const existing = values.get(key);
  if (!existing) {
    const local: LocalSavedValue<T> = {
      value: remote.hasValue ? (remote.value as T) : initial,
      token,
      baseRevision: remote.revision,
      scope: { selection: remote.selection, changed: remote.changed, digest: remote.digest },
      dirty: false,
      generation: 0,
      saving: false,
      error: "",
    };
    values.set(key, local);
    return local;
  }
  if (existing.token === token) return existing;

  existing.token = token;
  const scopeChanged =
    existing.scope.selection !== remote.selection ||
    existing.scope.changed !== remote.changed ||
    existing.scope.digest !== remote.digest;
  if (scopeChanged) {
    existing.generation += 1;
    existing.value = remote.hasValue ? (remote.value as T) : initial;
    existing.baseRevision = remote.revision;
    existing.scope = {
      selection: remote.selection,
      changed: remote.changed,
      digest: remote.digest,
    };
    existing.dirty = false;
    existing.saving = false;
    existing.error = "";
  } else if (!existing.dirty) {
    existing.value = remote.hasValue ? (remote.value as T) : initial;
    existing.baseRevision = remote.revision;
    existing.error = "";
  }
  return existing;
}

function useSaved<T>(context: CardHostContext, key: string, initial: T) {
  const token = useSyncExternalStore(
    context.subscribeSaved,
    () => context.getSavedSnapshot(key),
    () => context.getSavedSnapshot(key),
  );
  const remote = parseSavedSnapshot(token);
  const keyedValues = useRef(new Map<string, LocalSavedValue<T>>());
  const [, rerender] = useReducer((version: number) => version + 1, 0);
  const { t } = useTranslation("plugins");
  const local = localSavedValue(keyedValues.current, key, token, remote, initial);

  useEffect(() => {
    const flush = () => {
      void context.flushSaved(key, { interrupt: true }).catch(() => undefined);
    };
    const flushWhenHidden = () => {
      if (document.visibilityState === "hidden") flush();
    };
    document.addEventListener("visibilitychange", flushWhenHidden);
    window.addEventListener("pagehide", flush);
    return () => {
      document.removeEventListener("visibilitychange", flushWhenHidden);
      window.removeEventListener("pagehide", flush);
      flush();
    };
  }, [context, key]);

  const setSavedValue = useCallback(
    (next: T | ((previous: T) => T)) => {
      if (!remote.loaded) return;
      const update = typeof next === "function" ? (next as (previous: T) => T) : undefined;
      const nextValue: T = update ? update(local!.value) : (next as T);
      const requestGeneration = ++local!.generation;
      local!.value = nextValue;
      local!.dirty = true;
      local!.error = "";
      rerender();
      if (!context.isLive()) {
        local!.dirty = false;
        local!.saving = false;
        rerender();
        return;
      }
      local!.saving = true;
      void context
        .writeSaved(key, nextValue, {
          revision: local!.baseRevision,
          scope: local!.scope,
          ...(update ? { update: (previous: unknown) => update((previous ?? initial) as T) } : {}),
        })
        .then((saved) => {
          if (local!.generation !== requestGeneration) return;
          const latest = parseSavedSnapshot(context.getSavedSnapshot(key));
          const sameScope =
            latest.selection === local!.scope.selection &&
            latest.changed === local!.scope.changed &&
            latest.digest === local!.scope.digest;
          if (!sameScope) {
            local!.saving = false;
            local!.dirty = false;
            local!.error = t("chatCardSavedValueError");
            rerender();
            return;
          }
          const latestIsNewer = latest.revision > saved.revision;
          if (latestIsNewer && latest.hasValue) local!.value = latest.value as T;
          else if (latestIsNewer) local!.value = initial;
          else local!.value = saved.value as T;
          local!.baseRevision = Math.max(latest.revision, saved.revision);
          local!.scope = {
            selection: latest.selection,
            changed: latest.changed,
            digest: latest.digest,
          };
          local!.dirty = false;
          local!.saving = false;
          local!.error = "";
          rerender();
        })
        .catch(() => {
          if (local!.generation !== requestGeneration) return;
          local!.saving = false;
          local!.error = t("chatCardSavedValueError");
          rerender();
        });
    },
    [context, initial, key, local, remote.loaded, rerender, t],
  );

  return [
    local.value,
    setSavedValue,
    {
      loading: !remote.loaded,
      saving: local.saving,
      error: local.error,
    },
  ] as [T, (next: T | ((previous: T) => T)) => void, CardSavedState];
}

type LoadedWorkflow = { workflow: Workflow; steps: WorkflowStep[] };

async function loadWorkflows(workspaceId: string): Promise<LoadedWorkflow[]> {
  const response = await listWorkflows(workspaceId);
  return Promise.all(
    response.workflows.map(async (workflow) => {
      const result = await listWorkflowSteps(workflow.id);
      return {
        workflow,
        steps: [...result.steps].sort((left, right) => left.position - right.position),
      };
    }),
  );
}

function useWorkflows(context: CardHostContext) {
  const { t } = useTranslation("plugins");
  const [result, setResult] = useState<{
    loading: boolean;
    error: string;
    workflows: readonly CardWorkflow[];
  }>({ loading: true, error: "", workflows: [] });
  const canRead = context.canReadTasks();

  useEffect(() => {
    let active = true;
    if (!canRead) {
      setResult({ loading: false, error: t("chatCardTasksUnavailable"), workflows: [] });
      return () => {
        active = false;
      };
    }
    setResult((current) => ({ ...current, loading: true, error: "" }));
    void loadWorkflows(context.workspaceId)
      .then((loaded) => {
        if (!active) return;
        setResult({
          loading: false,
          error: "",
          workflows: loaded.map(({ workflow, steps }) => ({
            name: workflow.name,
            steps: steps.map((step) => step.name),
          })),
        });
      })
      .catch(() => {
        if (!active) return;
        setResult({ loading: false, error: t("chatCardTasksLoadError"), workflows: [] });
      });
    return () => {
      active = false;
    };
  }, [canRead, context, t]);

  return result;
}

class CardTaskError extends Error {
  constructor(
    readonly key: string,
    readonly values?: Record<string, string>,
    readonly displayMessage?: string,
  ) {
    super(key);
  }
}

function matchName<T extends { name: string }>(items: readonly T[], name: string): T {
  const target = name.trim().toLocaleLowerCase();
  const matches = items.filter((item) => item.name.trim().toLocaleLowerCase() === target);
  if (matches.length === 0) {
    throw new CardTaskError("chatCardTaskNameUnknown", { name });
  }
  if (matches.length > 1) {
    throw new CardTaskError("chatCardTaskNameAmbiguous", { name });
  }
  return matches[0]!;
}

function assertCanWrite(context: CardHostContext): void {
  if (!context.isLive()) {
    throw new CardTaskError("chatCardTaskRequiresLive");
  }
  if (!context.canWriteTasks()) {
    throw new CardTaskError("chatCardTaskPermissionRequired");
  }
}

function hasUserActivation(): boolean {
  if (typeof navigator === "undefined" || !("userActivation" in navigator)) return true;
  const activation = (navigator as Navigator & { userActivation?: { isActive: boolean } })
    .userActivation;
  return activation?.isActive ?? true;
}

function taskActionMessage(
  error: unknown,
  t: (key: string, options?: Record<string, unknown>) => string,
) {
  if (error instanceof CardTaskError) {
    return error.displayMessage ?? t(error.key, error.values);
  }
  return t("chatCardTaskActionError");
}

function useTaskAction<Input>(
  context: CardHostContext,
  t: (key: string, options?: Record<string, unknown>) => string,
  action: (input: Input) => Promise<void>,
  getLockKey: (input: Input) => string = () => "action",
): CardAction<Input> {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const pendingKeys = useRef(new Set<string>());

  const run = useCallback(
    async (input: Input): Promise<boolean> => {
      const lockKey = getLockKey(input);
      if (pendingKeys.current.has(lockKey)) return false;
      if (!hasUserActivation()) {
        setError(t("chatCardTaskClickRequired"));
        setDone(false);
        return false;
      }
      try {
        assertCanWrite(context);
      } catch (reason) {
        setError(taskActionMessage(reason, t));
        setDone(false);
        return false;
      }
      pendingKeys.current.add(lockKey);
      setPending(true);
      setError("");
      setDone(false);
      try {
        await action(input);
        setDone(true);
        return true;
      } catch (reason) {
        setError(taskActionMessage(reason, t));
        return false;
      } finally {
        pendingKeys.current.delete(lockKey);
        setPending(pendingKeys.current.size > 0);
      }
    },
    [action, context, getLockKey, t],
  );

  return { run, pending, error, done };
}

function chooseWorkflow(
  workflows: readonly LoadedWorkflow[],
  requestedName: string | undefined,
  activeWorkflowId: string | null,
): LoadedWorkflow {
  if (requestedName?.trim()) {
    const matched = matchName(
      workflows.map((entry) => entry.workflow),
      requestedName,
    );
    const selected = workflows.find((entry) => entry.workflow.id === matched.id);
    if (!selected) throw new CardTaskError("chatCardTaskNoWorkflow");
    return selected;
  }
  const active = workflows.find((entry) => entry.workflow.id === activeWorkflowId);
  if (active) return active;
  const first = workflows[0];
  if (!first) throw new CardTaskError("chatCardTaskNoWorkflow");
  return first;
}

function chooseStep(steps: readonly WorkflowStep[], requestedName?: string): WorkflowStep {
  if (requestedName?.trim()) return matchName(steps, requestedName);
  const ordered = [...steps].sort((left, right) => left.position - right.position);
  const start = ordered.find((step) => step.is_start_step) ?? ordered[0];
  if (!start) throw new CardTaskError("chatCardTaskNoStep");
  return start;
}

const MIN_TIMER_INTERVAL_MS = 1_000;
const DEFAULT_NOW_INTERVAL_MS = 60_000;

function clampTimerIntervalMs(intervalMs: number | undefined, fallbackMs: number): number {
  if (intervalMs === undefined || !Number.isFinite(intervalMs)) {
    return Math.max(MIN_TIMER_INTERVAL_MS, Math.floor(fallbackMs));
  }
  return Math.max(MIN_TIMER_INTERVAL_MS, Math.floor(intervalMs));
}

function useCardInterval(
  context: CardHostContext,
  callback: () => void,
  delayMs: number | null,
): void {
  const callbackRef = useRef(callback);
  callbackRef.current = callback;
  const clampedDelay =
    delayMs === null || !Number.isFinite(delayMs)
      ? null
      : clampTimerIntervalMs(delayMs, MIN_TIMER_INTERVAL_MS);

  useEffect(() => {
    if (clampedDelay === null || !context.isLive()) {
      return;
    }
    const id = window.setInterval(() => {
      if (!context.isLive()) return;
      callbackRef.current();
    }, clampedDelay);
    return () => {
      window.clearInterval(id);
    };
  }, [clampedDelay, context]);
}

function useCardNow(context: CardHostContext, intervalMs?: number): number {
  const [now, setNow] = useState(() => Date.now());
  const clampedInterval = clampTimerIntervalMs(intervalMs, DEFAULT_NOW_INTERVAL_MS);

  useEffect(() => {
    if (!context.isLive()) {
      return;
    }
    let timerId: number | null = null;

    const stop = () => {
      if (timerId !== null) {
        window.clearInterval(timerId);
        timerId = null;
      }
    };

    const start = () => {
      if (timerId !== null || document.visibilityState === "hidden" || !context.isLive()) {
        return;
      }
      timerId = window.setInterval(() => {
        if (!context.isLive() || document.visibilityState === "hidden") {
          stop();
          return;
        }
        setNow(Date.now());
      }, clampedInterval);
    };

    const handleVisibilityChange = () => {
      if (document.visibilityState === "hidden") {
        stop();
      } else if (context.isLive()) {
        setNow(Date.now());
        start();
      }
    };

    start();
    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, [clampedInterval, context]);

  return now;
}

export function buildCardV1(
  context: CardHostContext,
  store: StoreApi<AppState>,
  refreshOpenTasks: () => Promise<void>,
): CardV1Api {
  function useCreateTask() {
    const { t } = useTranslation("plugins");
    const action = useCallback(
      async (input: { title: string; prompt?: string; workflow?: string; step?: string }) => {
        if (!input.title.trim()) throw new CardTaskError("chatCardTaskTitleRequired");
        assertCanWrite(context);
        const workflows = await loadWorkflows(context.workspaceId);
        const selected = chooseWorkflow(
          workflows,
          input.workflow,
          store.getState().workflows.activeId,
        );
        const step = chooseStep(selected.steps, input.step);
        assertCanWrite(context);
        await createTask({
          workspace_id: context.workspaceId,
          workflow_id: selected.workflow.id,
          workflow_step_id: step.id,
          title: input.title.trim(),
          ...(input.prompt ? { description: input.prompt } : {}),
          start_agent: false,
        });
        await refreshOpenTasks().catch(() => undefined);
      },
      [context, refreshOpenTasks, store],
    );
    return useTaskAction(context, (key, values) => t(key, values), action);
  }

  function useMoveTask() {
    const { t } = useTranslation("plugins");
    const action = useCallback(
      async (input: { taskId: string; step: string }) => {
        assertCanWrite(context);
        const task = await fetchTask(input.taskId);
        const response = await listWorkflowSteps(task.workflow_id);
        const target = chooseStep(response.steps, input.step);
        const payload = { workflow_id: task.workflow_id, workflow_step_id: target.id };
        assertCanWrite(context);
        try {
          await moveTask(task.id, payload);
        } catch {
          throw new CardTaskError("chatCardMoveOpenTask");
        }
        await refreshOpenTasks().catch(() => undefined);
      },
      [context, refreshOpenTasks],
    );
    return useTaskAction(
      context,
      (key, values) => t(key, values),
      action,
      (input) => input.taskId,
    );
  }

  return {
    useSaved: (key, initial) => useSaved(context, key, initial),
    useInterval: (callback, delayMs) => useCardInterval(context, callback, delayMs),
    useNow: (intervalMs) => useCardNow(context, intervalMs),
    useDownload: () => useCardDownload(context.isLive, hasUserActivation),
    useWorkflows: () => useWorkflows(context),
    useCreateTask,
    useMoveTask,
    useSendToChat: () => useCardSendToChat(context),
  };
}
