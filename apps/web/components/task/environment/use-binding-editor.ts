"use client";

import { useRef, useState, type Dispatch, type SetStateAction } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { repositorySecretInvalidReason } from "@/components/settings/repository-card";
import { validateRepositorySecretBindings } from "@/components/settings/repository-secret-bindings";
import { getRepositoryAction, updateRepositoryAction } from "@/app/actions/workspaces";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestTaskEnvironmentPreview } from "@/lib/ws/task-environment";
import { currentAgentExecutionId } from "@/lib/state/task-environment-freshness";
import type { RepositorySecretBinding, Repository } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type {
  TaskEnvironmentConflictOrigin,
  TaskEnvironmentSource,
} from "@/lib/types/task-environment";
import {
  applyBindingChange,
  isBindingChangeApplied,
  prepareBindingChange,
  saveRepositoryBindings,
  type BindingChange,
} from "./save-repository-bindings";

export type BindingEditorTarget = {
  repositoryId: string;
  repositoryName: string;
  bindings: RepositorySecretBinding[];
  /** The edited row; absent when adding a binding. */
  binding?: RepositorySecretBinding;
};

type BindingEditorContext = {
  sessionId: string;
  workspaceId: string | null;
  target: BindingEditorTarget;
  canCreateSecret: boolean;
  initialDraft?: {
    key: string;
    secretId: string;
    createdSecretId?: string;
    createdSecret?: SecretListItem;
  };
  onSaved: () => void;
};

type SecretCreationDraft = { key: string; secretId: string };
type BindingPreviewAction =
  | { kind: "binding"; change: BindingChange }
  | { kind: "secret_creation"; change: BindingChange }
  | null;

const PREVIEW_ONLY_SECRET_ID = "__task_environment_preview_secret__";

type RelevantPreview = {
  sources: TaskEnvironmentSource[];
  origins: TaskEnvironmentConflictOrigin[];
  fingerprint: string;
};

function originKey(origin: TaskEnvironmentConflictOrigin): string {
  return `${origin.kind}:${origin.name ?? ""}`;
}

function relevantPreview(
  preview: Awaited<ReturnType<typeof requestTaskEnvironmentPreview>>,
  change: BindingChange,
): RelevantPreview {
  const keys = new Set([
    change.key,
    change.kind === "set" ? change.previousBinding?.key : undefined,
  ]);
  keys.delete(undefined);
  const conflicts = preview.conflicts.filter((conflict) => keys.has(conflict.key));
  const sources = preview.sources.filter((source) => keys.has(source.key));
  const origins = new Map<string, TaskEnvironmentConflictOrigin>();
  conflicts
    .flatMap((conflict) => conflict.origins)
    .forEach((origin) => {
      origins.set(originKey(origin), origin);
    });
  sources
    .filter((source) => source.disposition === "conflicting")
    .forEach((source) => origins.set(originKey(source.origin), source.origin));
  const sortedSources = [...sources].sort((left, right) =>
    `${left.key}:${originKey(left.origin)}:${left.disposition}`.localeCompare(
      `${right.key}:${originKey(right.origin)}:${right.disposition}`,
    ),
  );
  const sortedOrigins = [...origins.values()].sort((left, right) =>
    originKey(left).localeCompare(originKey(right)),
  );
  return {
    sources,
    origins: sortedOrigins,
    fingerprint: JSON.stringify({ sources: sortedSources, origins: sortedOrigins }),
  };
}

function changeToken(change: BindingChange): string {
  return JSON.stringify(change);
}

function latestBindings(repository: Repository): RepositorySecretBinding[] {
  return repository.secret_bindings ?? [];
}

type BindingEditorValues = {
  key: string;
  secretId: string;
  baseBindings: RepositorySecretBinding[];
  baseBinding: RepositorySecretBinding | undefined;
  latestReviewBindings: RepositorySecretBinding[] | null;
  conflict: TaskEnvironmentConflictOrigin[] | null;
  previewSources: TaskEnvironmentSource[];
  reviewedChange: string | null;
  reviewedFingerprint: string | null;
  previewUnavailable: boolean;
  error: string | null;
  stale: boolean;
  uncertain: boolean;
  partialFailure: boolean;
  busy: boolean;
};

type BindingEditorSetters = {
  setKey: Dispatch<SetStateAction<string>>;
  setSecretId: Dispatch<SetStateAction<string>>;
  setBaseBindings: Dispatch<SetStateAction<RepositorySecretBinding[]>>;
  setBaseBinding: Dispatch<SetStateAction<RepositorySecretBinding | undefined>>;
  setLatestReviewBindings: Dispatch<SetStateAction<RepositorySecretBinding[] | null>>;
  setConflict: Dispatch<SetStateAction<TaskEnvironmentConflictOrigin[] | null>>;
  setPreviewSources: Dispatch<SetStateAction<TaskEnvironmentSource[]>>;
  setReviewedChange: Dispatch<SetStateAction<string | null>>;
  setReviewedFingerprint: Dispatch<SetStateAction<string | null>>;
  setPreviewUnavailable: Dispatch<SetStateAction<boolean>>;
  setError: Dispatch<SetStateAction<string | null>>;
  setStale: Dispatch<SetStateAction<boolean>>;
  setUncertain: Dispatch<SetStateAction<boolean>>;
  setPartialFailure: Dispatch<SetStateAction<boolean>>;
  setBusy: Dispatch<SetStateAction<boolean>>;
};

type BindingEditorRuntime = BindingEditorContext & {
  t: ReturnType<typeof useTranslation>["t"];
  values: BindingEditorValues;
  setters: BindingEditorSetters;
  createdSecretId?: string;
  submitLock: { current: boolean };
  lastSubmittedChange: { current: BindingChange | null };
  lastPreviewAction: { current: BindingPreviewAction };
  finish: (repository: Repository) => void;
  upsertRepository: (workspaceId: string, repository: Repository) => void;
};

function useBindingEditorState(
  target: BindingEditorTarget,
  initialDraft: BindingEditorContext["initialDraft"],
) {
  const [key, setKey] = useState(initialDraft?.key ?? target.binding?.key ?? "");
  const [secretId, setSecretId] = useState(
    initialDraft?.secretId ?? target.binding?.secret_id ?? "",
  );
  const [baseBindings, setBaseBindings] = useState(target.bindings);
  const [baseBinding, setBaseBinding] = useState(target.binding);
  const [latestReviewBindings, setLatestReviewBindings] = useState<
    RepositorySecretBinding[] | null
  >(null);
  const [createdSecretId] = useState(initialDraft?.createdSecretId);
  const [conflict, setConflict] = useState<TaskEnvironmentConflictOrigin[] | null>(null);
  const [previewSources, setPreviewSources] = useState<TaskEnvironmentSource[]>([]);
  const [reviewedChange, setReviewedChange] = useState<string | null>(null);
  const [reviewedFingerprint, setReviewedFingerprint] = useState<string | null>(null);
  const [previewUnavailable, setPreviewUnavailable] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const [uncertain, setUncertain] = useState(false);
  const [partialFailure, setPartialFailure] = useState(false);
  const [busy, setBusy] = useState(false);
  return {
    values: {
      key,
      secretId,
      baseBindings,
      baseBinding,
      latestReviewBindings,
      conflict,
      previewSources,
      reviewedChange,
      reviewedFingerprint,
      previewUnavailable,
      error,
      stale,
      uncertain,
      partialFailure,
      busy,
    },
    setters: {
      setKey,
      setSecretId,
      setBaseBindings,
      setBaseBinding,
      setLatestReviewBindings,
      setConflict,
      setPreviewSources,
      setReviewedChange,
      setReviewedFingerprint,
      setPreviewUnavailable,
      setError,
      setStale,
      setUncertain,
      setPartialFailure,
      setBusy,
    },
    createdSecretId,
    submitLock: useRef(false),
    lastSubmittedChange: useRef<BindingChange | null>(null),
    lastPreviewAction: useRef<BindingPreviewAction>(null),
  };
}

function applyPreparationFailure(
  runtime: BindingEditorRuntime,
  prepared: Extract<ReturnType<typeof prepareBindingChange>, { ok: false }>,
): void {
  if ("stale" in prepared) {
    runtime.setters.setStale(true);
    runtime.setters.setError(
      runtime.t("task:envPanelRepositoryStale", { repository: runtime.target.repositoryName }),
    );
    runtime.setters.setPreviewSources([]);
    runtime.setters.setReviewedFingerprint(null);
  } else {
    runtime.setters.setError(repositorySecretInvalidReason(runtime.t, prepared.validation) ?? null);
  }
  runtime.setters.setConflict(null);
  runtime.setters.setReviewedChange(null);
}

async function prepareAndReviewBindingChange(
  runtime: BindingEditorRuntime,
  requestedChange: BindingChange,
  token: string,
): Promise<boolean> {
  const currentRepository = await getRepositoryAction(runtime.target.repositoryId);
  const prepared = prepareBindingChange(latestBindings(currentRepository), requestedChange);
  if (!prepared.ok) {
    applyPreparationFailure(runtime, prepared);
    return false;
  }

  const client = getWebSocketClient();
  if (!client) {
    runtime.setters.setPreviewUnavailable(true);
    runtime.setters.setConflict(null);
    return false;
  }
  const preview = await requestTaskEnvironmentPreview(client, runtime.sessionId, {
    repository_id: runtime.target.repositoryId,
    secret_bindings: prepared.bindings.map(({ key: bindingKey, secret_id }) => ({
      key: bindingKey,
      secret_id,
    })),
  });
  const relevant = relevantPreview(preview, requestedChange);
  runtime.setters.setPreviewSources(relevant.sources);
  runtime.setters.setPreviewUnavailable(false);
  if (relevant.origins.length === 0) {
    runtime.setters.setConflict(null);
    runtime.setters.setReviewedChange(null);
    runtime.setters.setReviewedFingerprint(null);
    return true;
  }
  runtime.setters.setConflict(relevant.origins);
  const sameReview =
    runtime.values.reviewedChange === token &&
    runtime.values.reviewedFingerprint === relevant.fingerprint;
  if (sameReview) return true;
  runtime.setters.setReviewedChange(token);
  runtime.setters.setReviewedFingerprint(relevant.fingerprint);
  return false;
}

function saveFailureMessage(
  t: BindingEditorRuntime["t"],
  failure: "save" | "uncertain",
  createdSelected: boolean,
): string {
  if (failure === "uncertain") {
    return createdSelected
      ? t("task:envPanelSecretCreatedBindingUncertain")
      : t("task:envPanelBindingOutcomeUncertain");
  }
  return createdSelected
    ? t("task:envPanelSecretCreatedBindingFailed")
    : t("task:envPanelSaveFailed");
}

function applySaveResult(
  runtime: BindingEditorRuntime,
  result: Awaited<ReturnType<typeof saveRepositoryBindings>>,
) {
  const { setters } = runtime;
  if ("stale" in result) {
    setters.setStale(true);
    setters.setError(
      runtime.t("task:envPanelRepositoryStale", { repository: runtime.target.repositoryName }),
    );
    setters.setConflict(null);
    setters.setPreviewSources([]);
    setters.setReviewedChange(null);
    setters.setReviewedFingerprint(null);
    return;
  }
  if ("failure" in result) {
    const createdSelected =
      runtime.createdSecretId !== undefined && runtime.values.secretId === runtime.createdSecretId;
    setters.setPartialFailure(createdSelected && result.failure === "save");
    setters.setUncertain(result.failure === "uncertain");
    setters.setError(saveFailureMessage(runtime.t, result.failure, createdSelected));
    setters.setReviewedChange(null);
    return;
  }
  if (!result.ok) {
    setters.setError(repositorySecretInvalidReason(runtime.t, result.validation) ?? null);
    return;
  }
  runtime.finish(result.repository);
}

async function persistBindingChange(
  runtime: BindingEditorRuntime,
  requestedChange: BindingChange,
): Promise<void> {
  const result = await saveRepositoryBindings(
    {
      readLatest: getRepositoryAction,
      update: (id, bindings, expectedUpdatedAt) =>
        updateRepositoryAction(id, {
          secret_bindings: bindings,
          expected_updated_at: expectedUpdatedAt,
        }),
    },
    runtime.target.repositoryId,
    requestedChange,
  );
  applySaveResult(runtime, result);
}

function validateBindingEditorChange(
  runtime: BindingEditorRuntime,
  requestedChange: BindingChange,
): boolean {
  if (requestedChange.kind !== "set") return true;
  const validation = validateRepositorySecretBindings(
    applyBindingChange(runtime.values.baseBindings, requestedChange),
  );
  if (!validation) return true;
  runtime.setters.setError(repositorySecretInvalidReason(runtime.t, validation) ?? null);
  return false;
}

async function saveBindingChange(
  runtime: BindingEditorRuntime,
  requestedChange: BindingChange,
): Promise<void> {
  const { setters } = runtime;
  if (runtime.submitLock.current) return;
  runtime.lastSubmittedChange.current = requestedChange;
  runtime.lastPreviewAction.current = { kind: "binding", change: requestedChange };
  if (!validateBindingEditorChange(runtime, requestedChange)) {
    runtime.lastPreviewAction.current = null;
    return;
  }
  const token = changeToken(requestedChange);
  runtime.submitLock.current = true;
  setters.setBusy(true);
  setters.setError(null);
  setters.setStale(false);
  setters.setUncertain(false);
  setters.setPreviewUnavailable(false);
  try {
    const ready = await prepareAndReviewBindingChange(runtime, requestedChange, token);
    if (ready) await persistBindingChange(runtime, requestedChange);
  } catch {
    setters.setPreviewUnavailable(true);
    setters.setError(null);
  } finally {
    setters.setBusy(false);
    runtime.submitLock.current = false;
  }
}

async function createSecretAfterPreview(
  runtime: BindingEditorRuntime,
  onCreateSecret: (draft: SecretCreationDraft) => void,
): Promise<void> {
  if (!runtime.canCreateSecret || runtime.submitLock.current) return;
  const requestedChange: BindingChange = {
    kind: "set",
    key: runtime.values.key.trim(),
    secretId: PREVIEW_ONLY_SECRET_ID,
    ...(runtime.values.baseBinding ? { previousBinding: runtime.values.baseBinding } : {}),
  };
  const draft = { key: runtime.values.key, secretId: runtime.values.secretId };
  if (!validateBindingEditorChange(runtime, requestedChange)) return;

  const token = changeToken(requestedChange);
  runtime.lastPreviewAction.current = { kind: "secret_creation", change: requestedChange };
  runtime.submitLock.current = true;
  runtime.setters.setBusy(true);
  runtime.setters.setError(null);
  runtime.setters.setStale(false);
  runtime.setters.setPreviewUnavailable(false);
  let ready = false;
  try {
    ready = await prepareAndReviewBindingChange(runtime, requestedChange, token);
  } catch {
    runtime.setters.setPreviewUnavailable(true);
    runtime.setters.setError(null);
  } finally {
    runtime.setters.setBusy(false);
    runtime.submitLock.current = false;
  }
  if (ready) {
    onCreateSecret(draft);
  }
}

function markLatestBindingReview(
  runtime: BindingEditorRuntime,
  bindings: RepositorySecretBinding[],
) {
  const { setters } = runtime;
  const originalKey = runtime.values.baseBinding?.key;
  setters.setBaseBindings(bindings);
  setters.setBaseBinding(
    originalKey ? bindings.find((binding) => binding.key === originalKey) : undefined,
  );
  setters.setLatestReviewBindings(bindings);
  setters.setStale(false);
  setters.setUncertain(false);
  setters.setPreviewUnavailable(false);
  setters.setConflict(null);
  setters.setReviewedChange(null);
  setters.setReviewedFingerprint(null);
  const createdSelected =
    runtime.createdSecretId !== undefined && runtime.values.secretId === runtime.createdSecretId;
  setters.setPartialFailure(createdSelected);
  setters.setError(
    createdSelected
      ? runtime.t("task:envPanelSecretCreatedBindingFailed")
      : runtime.t("task:envPanelLatestReloadedReview"),
  );
}

async function reloadLatestBindings(runtime: BindingEditorRuntime): Promise<void> {
  const { setters } = runtime;
  if (runtime.submitLock.current) return;
  runtime.submitLock.current = true;
  setters.setBusy(true);
  setters.setError(null);
  try {
    const latest = await getRepositoryAction(runtime.target.repositoryId);
    const bindings = latestBindings(latest);
    const submitted = runtime.lastSubmittedChange.current;
    if (runtime.values.uncertain && submitted && isBindingChangeApplied(bindings, submitted)) {
      runtime.finish(latest);
      return;
    }
    if (runtime.workspaceId) runtime.upsertRepository(runtime.workspaceId, latest);
    markLatestBindingReview(runtime, bindings);
  } catch {
    setters.setError(runtime.t("task:envPanelLatestReloadFailed"));
  } finally {
    setters.setBusy(false);
    runtime.submitLock.current = false;
  }
}

function editBindingDraft(
  runtime: BindingEditorRuntime,
  patch: { key?: string; secretId?: string },
) {
  const { setters } = runtime;
  if (patch.key !== undefined) setters.setKey(patch.key);
  if (patch.secretId !== undefined) setters.setSecretId(patch.secretId);
  runtime.lastSubmittedChange.current = null;
  runtime.lastPreviewAction.current = null;
  setters.setConflict(null);
  setters.setPreviewSources([]);
  setters.setLatestReviewBindings(null);
  setters.setReviewedChange(null);
  setters.setReviewedFingerprint(null);
  setters.setPreviewUnavailable(false);
  setters.setError(null);
  setters.setStale(false);
  setters.setUncertain(false);
  setters.setPartialFailure(false);
}

/** Draft, conflict review, and safe save of one repository binding change. */
export function useBindingEditor({
  sessionId,
  workspaceId,
  target,
  canCreateSecret,
  initialDraft,
  onSaved,
}: BindingEditorContext) {
  const { t } = useTranslation();
  const local = useBindingEditorState(target, initialDraft);
  const upsertRepository = useAppStore((state) => state.upsertRepository);
  const markEnvironmentApplyPending = useAppStore((state) => state.markEnvironmentApplyPending);
  const taskEnvironmentId = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.task_environment_id ?? null,
  );
  const agentExecutionId = useAppStore(
    (state) => currentAgentExecutionId(state, sessionId) ?? null,
  );
  const finish = (repository: Repository) => {
    if (workspaceId) upsertRepository(workspaceId, repository);
    markEnvironmentApplyPending(sessionId, { taskEnvironmentId, agentExecutionId });
    onSaved();
  };
  const runtime: BindingEditorRuntime = {
    sessionId,
    workspaceId,
    target,
    canCreateSecret,
    initialDraft,
    onSaved,
    t,
    values: local.values,
    setters: local.setters,
    createdSecretId: local.createdSecretId,
    submitLock: local.submitLock,
    lastSubmittedChange: local.lastSubmittedChange,
    lastPreviewAction: local.lastPreviewAction,
    finish,
    upsertRepository,
  };
  const { values } = local;
  const change: BindingChange = {
    kind: "set",
    key: values.key.trim(),
    secretId: values.secretId,
    ...(values.baseBinding ? { previousBinding: values.baseBinding } : {}),
  };
  const removeChange: BindingChange | null = values.baseBinding
    ? { kind: "remove", key: values.baseBinding.key, previousBinding: values.baseBinding }
    : null;
  return {
    key: values.key,
    secretId: values.secretId,
    binding: values.baseBinding,
    latestReviewBindings: values.latestReviewBindings,
    conflict: values.conflict,
    previewSources: values.previewSources,
    previewUnavailable: values.previewUnavailable,
    error: values.error,
    stale: values.stale,
    uncertain: values.uncertain,
    busy: values.busy,
    createdSecretPending: local.createdSecretId !== undefined,
    partialFailure: values.partialFailure && values.secretId === local.createdSecretId,
    saveReviewed: values.reviewedChange === changeToken(change),
    removeReviewed: removeChange !== null && values.reviewedChange === changeToken(removeChange),
    createSecretReviewed:
      values.reviewedChange ===
      changeToken({
        kind: "set",
        key: values.key.trim(),
        secretId: PREVIEW_ONLY_SECRET_ID,
        ...(values.baseBinding ? { previousBinding: values.baseBinding } : {}),
      }),
    save: () => saveBindingChange(runtime, change),
    remove: () => (removeChange ? saveBindingChange(runtime, removeChange) : Promise.resolve()),
    createSecret: (onCreateSecret: (draft: SecretCreationDraft) => void) =>
      createSecretAfterPreview(runtime, onCreateSecret),
    retryPreview: (onCreateSecret: (draft: SecretCreationDraft) => void) => {
      const action = runtime.lastPreviewAction.current;
      if (action?.kind === "secret_creation") {
        return createSecretAfterPreview(runtime, onCreateSecret);
      }
      return saveBindingChange(runtime, action?.kind === "binding" ? action.change : change);
    },
    reloadLatest: () => reloadLatestBindings(runtime),
    edit: (patch: { key?: string; secretId?: string }) => editBindingDraft(runtime, patch),
  };
}
