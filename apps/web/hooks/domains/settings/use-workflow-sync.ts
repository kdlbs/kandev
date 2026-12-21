"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useGitHubStatus } from "@/hooks/domains/github/use-github-status";
import { t } from "@/lib/i18n";
import { useWorkflowSyncLifetime, type WorkflowSyncLifetime } from "./use-workflow-sync-lifetime";
import { useToast } from "@/components/toast-provider";
import { useRouter } from "@/lib/routing/client-router";
import { INTEGRATION_STATUS_REFRESH_MS } from "@/hooks/domains/integrations/use-integration-availability";
import {
  getWorkflowSyncConfig,
  setWorkflowSyncConfig,
  deleteWorkflowSyncConfig,
  forceWorkflowSync,
} from "@/lib/api/domains/workflow-sync-api";
import { archiveTask, fetchTask } from "@/lib/api/domains/kanban-api";
import { ApiError } from "@/lib/api/client";
import type {
  WorkflowSyncConfig,
  WorkflowSyncProvider,
  WorkflowSyncSetConfigRequest,
} from "@/lib/types/workflow-sync";
import { PUBLIC_GITHUB_HOST } from "@/lib/github/host";
import {
  DEFAULT_WORKFLOWS_PATH,
  displayUrl,
  formForProvider,
  formFromUrl,
  repoFormFromConfig,
  repoSyncPayload,
  repoUrlInvalid,
  type RepoSyncFormState,
} from "@/lib/settings/repo-sync-form";

export type WorkflowSyncFormState = RepoSyncFormState;

const DEFAULT_FORM: WorkflowSyncFormState = {
  github_host: PUBLIC_GITHUB_HOST,
  provider: "github",
  repo_owner: "",
  repo_name: "",
  project_path: "",
  repo_url: "",
  git_username: "",
  git_token: "",
  branch: "main",
  path: DEFAULT_WORKFLOWS_PATH,
  interval_seconds: 300,
  poll_enabled: true,
};

function configToForm(cfg: WorkflowSyncConfig | null): WorkflowSyncFormState {
  return cfg ? repoFormFromConfig(cfg) : DEFAULT_FORM;
}

// Config reads are fenced by a read epoch and by the mutation epoch they
// observed. A newer read invalidates older reads; a mutation invalidates every
// read that started before it. Mutation completions use their own epoch so a
// background poll can never suppress a save, sync, or removal followed by its
// required acknowledgement and refresh.
type ConfigReadTicket = { readEpoch: number; mutationEpoch: number };

function beginConfigRead(lifetime: WorkflowSyncLifetime): ConfigReadTicket | null {
  if (!lifetime.active) return null;
  lifetime.configEpoch += 1;
  return { readEpoch: lifetime.configEpoch, mutationEpoch: lifetime.mutationEpoch };
}

function canPublishConfigRead(
  lifetime: WorkflowSyncLifetime,
  ticket: ConfigReadTicket | null,
): boolean {
  return (
    ticket !== null &&
    lifetime.active &&
    lifetime.configEpoch === ticket.readEpoch &&
    lifetime.mutationEpoch === ticket.mutationEpoch
  );
}

function beginConfigMutation(lifetime: WorkflowSyncLifetime): number | null {
  if (!lifetime.active) return null;
  lifetime.mutationEpoch += 1;
  return lifetime.mutationEpoch;
}

function canPublishConfigMutation(lifetime: WorkflowSyncLifetime, epoch: number | null): boolean {
  return epoch !== null && lifetime.active && lifetime.mutationEpoch === epoch;
}

function invalidateConfigReads(lifetime: WorkflowSyncLifetime): void {
  if (lifetime.active) lifetime.mutationEpoch += 1;
}

// Background refresh so the status banner picks up new poller results
// (last_ok / last_error / last_warnings) without requiring a page reload. We
// re-fetch the config rather than the loud full `load()` to avoid flashing
// the form while the user is editing it.
function useWorkflowSyncConfigRefresh(
  workspaceId: string,
  setConfig: (cfg: WorkflowSyncConfig | null) => void,
  reset: (cfg: WorkflowSyncConfig | null) => void,
  lifetime: WorkflowSyncLifetime,
) {
  useEffect(() => {
    let cancelled = false;
    const id = setInterval(() => {
      if (!lifetime.active) return;
      const ticket = beginConfigRead(lifetime);
      getWorkflowSyncConfig({ workspaceId })
        .then((cfg) => {
          if (cancelled || !canPublishConfigRead(lifetime, ticket)) return;
          setConfig(cfg);
          if (cfg && !lifetime.formInitialized) {
            reset(cfg);
            lifetime.formInitialized = true;
          }
        })
        .catch(() => {
          /* transient failures are fine — next tick retries */
        });
    }, INTEGRATION_STATUS_REFRESH_MS);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [workspaceId, setConfig, reset, lifetime]);
}

// useWorkflowSyncForm owns the editable form state. The repository link is
// the primary input: owner/repo (GitHub), project path (GitLab), or clone
// URL (git), plus directory, only change through it (or a loaded config),
// while branch and interval remain individually editable via `update`.
// Branch and directory are only overwritten when the link actually carried
// them (/tree/... or /blob/... forms), so a bare repo reference keeps the
// current values.
type WorkflowSyncDraft = { form: WorkflowSyncFormState; url: string };

function draftsEqual(left: WorkflowSyncDraft, right: WorkflowSyncDraft): boolean {
  const fields = Object.keys(DEFAULT_FORM) as (keyof WorkflowSyncFormState)[];
  return (
    left.url === right.url && fields.every((key) => Object.is(left.form[key], right.form[key]))
  );
}

function draftFromConfig(cfg: WorkflowSyncConfig | null): WorkflowSyncDraft {
  const form = configToForm(cfg);
  return { form, url: displayUrl(form) };
}

function useWorkflowSyncForm(lifetime: WorkflowSyncLifetime, configuredHost?: string) {
  const [draft, setDraft] = useState<WorkflowSyncDraft>(() => draftFromConfig(null));
  const latest = useRef(draft);
  // Admitted edits and resets publish atomically, including before a batched render.
  const publish = useCallback((next: WorkflowSyncDraft) => {
    latest.current = next;
    setDraft(next);
  }, []);

  useEffect(() => {
    if (!configuredHost || !lifetime.active) return;
    const current = latest.current;
    const next = { ...current, form: formFromUrl(current.form, current.url, configuredHost) };
    if (!draftsEqual(current, next)) publish(next);
  }, [configuredHost, lifetime, publish]);

  const update = useCallback(
    <K extends keyof WorkflowSyncFormState>(key: K, value: WorkflowSyncFormState[K]) => {
      if (!lifetime.active) return;
      const current = latest.current;
      publish({ ...current, form: { ...current.form, [key]: value } });
    },
    [lifetime, publish],
  );

  const setUrlInput = useCallback(
    (value: string) => {
      if (!lifetime.active) return;
      publish({ form: formFromUrl(latest.current.form, value, configuredHost), url: value });
    },
    [configuredHost, lifetime, publish],
  );

  // Switching providers changes what the link/project-path field means, so
  // the field-set that belonged to the other provider is cleared — otherwise
  // a stale repo_owner would sit alongside a new project_path, and Normalize
  // on the backend rejects a request carrying both.
  const setProvider = useCallback(
    (provider: WorkflowSyncProvider) => {
      if (!lifetime.active) return;
      publish({ url: "", form: formForProvider(latest.current.form, provider, configuredHost) });
    },
    [configuredHost, lifetime, publish],
  );

  // reset re-derives both the structured form and the displayed link from a
  // loaded/saved config (or clears them when the config was removed).
  const reset = useCallback(
    (cfg: WorkflowSyncConfig | null) => publish(draftFromConfig(cfg)),
    [publish],
  );

  const acknowledgeSave = useCallback(
    (submitted: WorkflowSyncDraft, saved: WorkflowSyncConfig, onDraftAccepted?: () => void) => {
      if (!draftsEqual(latest.current, submitted)) return false;
      try {
        onDraftAccepted?.();
      } catch {
        // Presentation notification cannot change an accepted write's outcome.
      }
      reset(saved);
      return true;
    },
    [reset],
  );

  const { form, url } = draft;
  const urlInvalid = repoUrlInvalid(form, url, configuredHost);
  return { draft, form, url, urlInvalid, update, setUrlInput, setProvider, reset, acknowledgeSave };
}

type SyncToast = { description: string; variant?: "success" | "error" | "default" };

function syncOutcomeToast(error: string | undefined, warnings: string[] | undefined): SyncToast {
  if (error)
    return { description: t("workflows:syncFailedWithError", { error }), variant: "error" };
  if (warnings?.length) {
    return { description: t("workflows:syncCompletedWithWarnings"), variant: "default" };
  }
  return { description: t("workflows:workflowSyncCompleted"), variant: "success" };
}

type InitialLoadDeps = {
  setConfig: (cfg: WorkflowSyncConfig | null) => void;
  reset: (cfg: WorkflowSyncConfig | null) => void;
  setLoading: (loading: boolean) => void;
  toast: ReturnType<typeof useToast>["toast"];
};

// useWorkflowSyncInitialLoad fetches the stored config on mount / workspace
// change. It guards against stale responses: if the hook re-renders for a
// different workspace while a fetch is in flight, the old workspace's config
// must not populate the new one's form.
function useWorkflowSyncInitialLoad(
  workspaceId: string,
  { setConfig, reset, setLoading, toast }: InitialLoadDeps,
  lifetime: WorkflowSyncLifetime,
) {
  useEffect(() => {
    if (!lifetime.active) return;
    let cancelled = false;
    const ticket = Symbol();
    const readTicket = beginConfigRead(lifetime);
    lifetime.loading = ticket;
    setLoading(true);
    getWorkflowSyncConfig({ workspaceId })
      .then((cfg) => {
        if (cancelled || !canPublishConfigRead(lifetime, readTicket)) return;
        setConfig(cfg);
        reset(cfg);
        lifetime.formInitialized = true;
      })
      .catch((err) => {
        if (cancelled || !canPublishConfigRead(lifetime, readTicket)) return;
        toast({
          description: t("workflows:failedToLoadSyncConfig", { error: String(err) }),
          variant: "error",
        });
      })
      .finally(() => {
        if (!cancelled && lifetime.active && lifetime.loading === ticket) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [workspaceId, lifetime]);
}

export function useWorkflowSync(workspaceId: string) {
  const { status: githubStatus } = useGitHubStatus(workspaceId);
  const configuredHost = githubStatus?.automation?.github_host;
  const lifetime = useWorkflowSyncLifetime(workspaceId);
  const { toast } = useToast();
  const router = useRouter();
  const [config, setConfig] = useState<WorkflowSyncConfig | null>(null);
  const { draft, form, url, urlInvalid, update, setUrlInput, setProvider, reset, acknowledgeSave } =
    useWorkflowSyncForm(lifetime, configuredHost);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const [pendingBlockerTaskId, setPendingBlockerTaskId] = useState<string | null>(null);
  const [blockerErrorTaskId, setBlockerErrorTaskId] = useState<string | null>(null);

  useLayoutEffect(() => {
    if (!lifetime.active) return;
    setConfig(null);
    reset(null);
    setLoading(true);
    setSaving(false);
    setSyncing(false);
    setRefreshing(false);
    setRefreshFailed(false);
    setPendingBlockerTaskId(null);
    setBlockerErrorTaskId(null);
    lifetime.formInitialized = false;
  }, [lifetime, reset]);

  useWorkflowSyncInitialLoad(workspaceId, { setConfig, reset, setLoading, toast }, lifetime);

  useWorkflowSyncConfigRefresh(workspaceId, setConfig, reset, lifetime);

  const actions = useWorkflowSyncActions({
    workspaceId,
    draft,
    lifetime,
    setConfig,
    reset,
    acknowledgeSave,
    toast,
    router,
    setSaving,
    setSyncing,
    setRefreshFailed,
  });
  const blockerActions = useWorkflowSyncBlockerActions({
    workspaceId,
    lifetime,
    setConfig,
    toast,
    setRefreshing,
    setRefreshFailed,
    setPendingBlockerTaskId,
    setBlockerErrorTaskId,
  });

  return {
    lifetime: lifetime.identity,
    config,
    form,
    url,
    urlInvalid,
    loading,
    saving,
    syncing,
    refreshing,
    refreshFailed,
    pendingBlockerTaskId,
    blockerErrorTaskId,
    update,
    setUrlInput,
    setProvider,
    ...actions,
    ...blockerActions,
  };
}

export type WorkflowSyncController = ReturnType<typeof useWorkflowSync>;

type WorkflowSyncActionDeps = Omit<InitialLoadDeps, "setLoading"> & {
  workspaceId: string;
  draft: WorkflowSyncDraft;
  acknowledgeSave: (
    submitted: WorkflowSyncDraft,
    saved: WorkflowSyncConfig,
    onDraftAccepted?: () => void,
  ) => boolean;
  lifetime: WorkflowSyncLifetime;
  router: ReturnType<typeof useRouter>;
  setSaving: (value: boolean) => void;
  setSyncing: (value: boolean) => void;
  setRefreshFailed: (value: boolean) => void;
};

function useWorkflowSyncActions({
  workspaceId,
  draft,
  lifetime,
  setConfig,
  reset,
  acknowledgeSave,
  toast,
  router,
  setSaving,
  setSyncing,
  setRefreshFailed,
}: WorkflowSyncActionDeps) {
  const handleSave = useCallback(
    async (onDraftAccepted?: () => void) => {
      if (!lifetime.active) return false;
      const ticket = Symbol();
      const epoch = beginConfigMutation(lifetime);
      lifetime.saving = ticket;
      setSaving(true);
      try {
        const payload: WorkflowSyncSetConfigRequest = repoSyncPayload(draft.form);
        const saved = await setWorkflowSyncConfig(payload, { workspaceId });
        if (canPublishConfigMutation(lifetime, epoch)) {
          setConfig(saved);
          setRefreshFailed(false);
          acknowledgeSave(draft, saved, onDraftAccepted);
          toast({ description: t("workflows:syncConfigSaved"), variant: "success" });
        }
        return true;
      } catch (err) {
        if (canPublishConfigMutation(lifetime, epoch))
          toast({
            description: t("workflows:saveFailed", { error: String(err) }),
            variant: "error",
          });
        return false;
      } finally {
        if (lifetime.active && lifetime.saving === ticket) setSaving(false);
      }
    },
    [workspaceId, draft, toast, acknowledgeSave, lifetime],
  );

  const handleDelete = useCallback(
    async (beforeReset?: () => void) => {
      if (!lifetime.active) return false;
      const epoch = beginConfigMutation(lifetime);
      try {
        await deleteWorkflowSyncConfig({ workspaceId });
        if (!canPublishConfigMutation(lifetime, epoch)) return true;
        beforeReset?.();
        setConfig(null);
        setRefreshFailed(false);
        reset(null);
        toast({ description: t("workflows:syncRemoved") });
        // Released workflows lose their read-only state server-side; reload the
        // page data so the cards unlock without a manual refresh.
        router.refresh();
        return true;
      } catch (err) {
        if (!canPublishConfigMutation(lifetime, epoch)) return false;
        toast({
          description: t("workflows:syncRemoveFailed", { error: String(err) }),
          variant: "error",
        });
        return false;
      }
    },
    [workspaceId, toast, reset, router, lifetime],
  );

  const handleSyncNow = useCallback(async () => {
    if (!lifetime.active) return;
    const ticket = Symbol();
    const epoch = beginConfigMutation(lifetime);
    lifetime.syncing = ticket;
    setSyncing(true);
    try {
      const res = await forceWorkflowSync({ workspaceId });
      if (!canPublishConfigMutation(lifetime, epoch)) return;
      setConfig(res.config);
      setRefreshFailed(false);
      reset(res.config);
      toast(syncOutcomeToast(res.error, res.result?.warnings));
      // Reload the workflow list when the sync actually changed something so
      // created/updated/deleted workflows show up without a manual refresh.
      if (res.result && !res.result.unchanged) {
        router.refresh();
      }
    } catch (err) {
      if (!canPublishConfigMutation(lifetime, epoch)) return;
      toast({
        description: t("workflows:syncFailedWithError", { error: String(err) }),
        variant: "error",
      });
    } finally {
      if (lifetime.active && lifetime.syncing === ticket) setSyncing(false);
    }
  }, [workspaceId, toast, reset, router, lifetime]);

  return { handleSave, handleDelete, handleSyncNow };
}

type BlockerActionDeps = {
  workspaceId: string;
  lifetime: WorkflowSyncLifetime;
  setConfig: (cfg: WorkflowSyncConfig | null) => void;
  toast: ReturnType<typeof useToast>["toast"];
  setRefreshing: (value: boolean) => void;
  setRefreshFailed: (value: boolean) => void;
  setPendingBlockerTaskId: (value: string | null) => void;
  setBlockerErrorTaskId: (value: string | null) => void;
};

type RefreshedToastDeps = {
  refreshConfig: () => Promise<boolean>;
  toast: ReturnType<typeof useToast>["toast"];
  description: string;
};

async function refreshAfterStaleArchive({
  refreshConfig,
  toast,
  description,
}: RefreshedToastDeps): Promise<false> {
  const refreshed = await refreshConfig();
  if (refreshed) toast({ description, variant: "default" });
  return false;
}

type BlockerArchiveErrorDeps = RefreshedToastDeps & {
  error: unknown;
  taskId: string;
  setBlockerErrorTaskId: (value: string | null) => void;
  failureDescription: string;
};

async function handleBlockerArchiveError({
  error,
  taskId,
  refreshConfig,
  toast,
  setBlockerErrorTaskId,
  description,
  failureDescription,
}: BlockerArchiveErrorDeps): Promise<false> {
  if (error instanceof ApiError && error.status === 409) {
    return refreshAfterStaleArchive({ refreshConfig, toast, description });
  }
  setBlockerErrorTaskId(taskId);
  toast({ description: failureDescription, variant: "error" });
  return false;
}

// useWorkflowSyncBlockerActions owns the resolution actions shown beside a
// retained-workflow warning. Reads and results are fenced by the settings
// lifetime: a response from a retired workspace can never publish a config,
// pending row or toast into the active one. A task action re-reads the task
// before writing so a blocker moved elsewhere cannot be archived by a stale row.
function useWorkflowSyncBlockerActions({
  workspaceId,
  lifetime,
  setConfig,
  toast,
  setRefreshing,
  setRefreshFailed,
  setPendingBlockerTaskId,
  setBlockerErrorTaskId,
}: BlockerActionDeps) {
  const actionInFlight = useRef(false);

  const refreshConfig = useCallback(async () => {
    if (!lifetime.active) return false;
    const ticket = Symbol();
    const readTicket = beginConfigRead(lifetime);
    lifetime.refreshing = ticket;
    setRefreshing(true);
    setRefreshFailed(false);
    try {
      const cfg = await getWorkflowSyncConfig({ workspaceId });
      if (!canPublishConfigRead(lifetime, readTicket)) return false;
      setConfig(cfg);
      return true;
    } catch {
      if (canPublishConfigRead(lifetime, readTicket)) setRefreshFailed(true);
      return false;
    } finally {
      if (lifetime.active && lifetime.refreshing === ticket) setRefreshing(false);
    }
  }, [workspaceId, lifetime, setConfig, setRefreshing, setRefreshFailed]);

  const archiveBlocker = useCallback(
    async (taskId: string, workflowId: string, options?: { cascade?: boolean }) => {
      if (!lifetime.active || !taskId || !workflowId || actionInFlight.current) return false;
      actionInFlight.current = true;
      const ticket = Symbol();
      lifetime.blockerAction = ticket;
      invalidateConfigReads(lifetime);
      setPendingBlockerTaskId(taskId);
      setBlockerErrorTaskId(null);
      try {
        // Recheck live membership after the confirmation. A task that moved
        // elsewhere or was archived must be refreshed, never mutated by ID.
        const task = await fetchTask(taskId);
        if (!lifetime.active) return false;
        if (
          task.workspace_id !== workspaceId ||
          task.workflow_id !== workflowId ||
          task.archived_at
        ) {
          return refreshAfterStaleArchive({
            refreshConfig,
            toast,
            description: t("workflows:blockerChanged"),
          });
        }
        await archiveTask(taskId, {
          ...options,
          expectedWorkflowId: workflowId,
          expectedUpdatedAt: task.updated_at,
        });
        if (!lifetime.active) return true;
        toast({ description: t("workflows:blockerArchived"), variant: "success" });
        await refreshConfig();
        return true;
      } catch (error) {
        if (!lifetime.active) return false;
        return handleBlockerArchiveError({
          error,
          taskId,
          refreshConfig,
          toast,
          setBlockerErrorTaskId,
          description: t("workflows:blockerChanged"),
          failureDescription: t("workflows:blockerArchiveFailed"),
        });
      } finally {
        actionInFlight.current = false;
        if (lifetime.active && lifetime.blockerAction === ticket) setPendingBlockerTaskId(null);
      }
    },
    [workspaceId, lifetime, refreshConfig, toast, setPendingBlockerTaskId, setBlockerErrorTaskId],
  );

  const loadExecutorType = useCallback(
    async (taskId: string) => {
      if (!lifetime.active || !taskId) return null;
      try {
        const task = await fetchTask(taskId);
        return task.primary_executor_type ?? null;
      } catch {
        return null;
      }
    },
    [lifetime],
  );

  const clearBlockerError = useCallback(() => setBlockerErrorTaskId(null), [setBlockerErrorTaskId]);

  return { refreshConfig, archiveBlocker, loadExecutorType, clearBlockerError };
}
