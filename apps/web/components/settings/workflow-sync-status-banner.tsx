"use client";

import { Trans, useTranslation } from "react-i18next";
import { useEffect, useState, type Dispatch, type SetStateAction } from "react";
import {
  IconAlertTriangle,
  IconCheck,
  IconClock,
  IconLoader2,
  IconRefresh,
} from "@tabler/icons-react";
import { Alert, AlertDescription } from "@kandev/ui/alert";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import TaskLink from "@/components/routing/task-link";
import { TaskArchiveConfirmDialog } from "@/components/task/task-archive-confirm-dialog";
import { ChangeWorkflowDialog } from "@/components/task/change-workflow-dialog";
import { useTick } from "@/components/integrations/auth-status-banner";
import type { TFunction } from "i18next";
import { formatRelative } from "@/lib/i18n/formats";
import { isBuiltInSyncProvider } from "@/lib/settings/repo-sync-form";
import type { ReactNode } from "react";
import type {
  WorkflowSyncBlockerGroup,
  WorkflowSyncBlockerTask,
  WorkflowSyncConfig,
} from "@/lib/types/workflow-sync";

/** The status fields this card reads; Workflow Sync and Prompt Sync share them. */
type RepoSyncStatus = Pick<
  WorkflowSyncConfig,
  | "provider"
  | "repo_owner"
  | "repo_name"
  | "project_path"
  | "git_remote"
  | "branch"
  | "path"
  | "interval_seconds"
  | "poll_enabled"
  | "last_synced_at"
  | "last_ok"
  | "last_error"
  | "last_warnings"
  | "last_blocked_workflows"
>;

type SyncState = "waiting" | "ok" | "failed";

function syncState(config: RepoSyncStatus): SyncState {
  if (!config.last_synced_at) return "waiting";
  return config.last_ok ? "ok" : "failed";
}

// syncSourceLabel is the human-readable sync source: "owner/repo" for GitHub,
// the namespace path (already "group/project" shaped) for GitLab, the Git
// remote for a plugin-contributed source.
function syncSourceLabel(config: RepoSyncStatus): string {
  if (!isBuiltInSyncProvider(config.provider)) return config.git_remote ?? "";
  return config.provider === "gitlab"
    ? config.project_path
    : `${config.repo_owner}/${config.repo_name}`;
}

function StateIcon({ state }: { state: SyncState }) {
  if (state === "ok") return <IconCheck className="h-4 w-4 text-green-600 dark:text-green-400" />;
  if (state === "failed") return <IconAlertTriangle className="h-4 w-4 text-destructive" />;
  return <IconClock className="h-4 w-4 text-muted-foreground" />;
}

function lastSyncedLabel(t: TFunction, config: RepoSyncStatus): string {
  if (config.last_synced_at) {
    // `formatRelative` routes its buckets through i18next; date-fns'
    // `formatDistanceToNow` would render English inside a translated sentence.
    const when = formatRelative(config.last_synced_at);
    return config.last_ok
      ? t("workflows:lastSynced", { when })
      : t("workflows:lastAttempt", { when });
  }
  return config.poll_enabled ? t("workflows:waitingForFirstSync") : t("workflows:notSyncedYet");
}

function MetadataLine({ config }: { config: RepoSyncStatus }) {
  const { t } = useTranslation();
  useTick(30_000);
  const parts = [
    t("workflows:directoryLine", { path: config.path || t("workflows:repositoryRoot") }),
    config.poll_enabled
      ? t("workflows:everySeconds", { count: config.interval_seconds })
      : t("workflows:autoSyncOff"),
    lastSyncedLabel(t, config),
  ];
  return <p className="text-xs text-muted-foreground">{parts.join(" · ")}</p>;
}

function shortWorkflowID(workflowID: string): string {
  return `#${workflowID.slice(0, 4)}`;
}

type WorkflowSyncBlockerTarget = {
  group: WorkflowSyncBlockerGroup;
  task: WorkflowSyncBlockerTask;
};

function BlockerTaskRow({
  group,
  task,
  actions,
}: {
  group: WorkflowSyncBlockerGroup;
  task: WorkflowSyncBlockerTask;
  actions: WorkflowSyncBlockerActions;
}) {
  const { t } = useTranslation();
  const pending = actions.pendingTaskId === task.id;
  const busy = actions.pendingTaskId !== null || actions.dialogOpen;
  const failed = actions.errorTaskId === task.id;
  return (
    <li
      className="flex flex-wrap items-center gap-x-3 gap-y-2 py-1"
      data-testid={`workflow-sync-blocker-task-${task.id}`}
    >
      <TaskLink
        taskId={task.id}
        className="min-w-0 flex-1 break-words text-sm underline underline-offset-2"
      >
        {task.title}
      </TaskLink>
      {failed && (
        <span
          role="alert"
          className="basis-full text-xs text-destructive"
          data-testid={`workflow-sync-blocker-error-${task.id}`}
        >
          {t("workflows:blockerActionFailed")}
        </span>
      )}
      <span className="flex flex-wrap items-center gap-2 max-md:basis-full">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={() => actions.onMove(group, task)}
          data-testid={`workflow-sync-blocker-move-${task.id}`}
        >
          {t("workflows:blockerMove")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={() => actions.onArchive(group, task)}
          data-testid={`workflow-sync-blocker-archive-${task.id}`}
        >
          {pending && <IconLoader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />}
          {pending ? t("workflows:blockerArchiving") : t("workflows:blockerArchive")}
        </Button>
      </span>
    </li>
  );
}

function BlockerWarning({
  group,
  actions,
}: {
  group: WorkflowSyncBlockerGroup;
  actions: WorkflowSyncBlockerActions;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-1" data-testid={`workflow-sync-blocker-${group.workflow_id}`}>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs font-medium">
        <span className="break-words">{group.name}</span>
        <span aria-hidden="true">|</span>
        <span className="break-all">{group.source_path}</span>
        <span aria-hidden="true">|</span>
        <span className="font-mono">{shortWorkflowID(group.workflow_id)}</span>
      </div>
      {group.tasks.length > 0 && <p>{t("workflows:blockerInstructions")}</p>}
      {group.tasks.length === 0 ? (
        <div
          className="flex flex-wrap items-center gap-2 text-sm"
          data-testid={`workflow-sync-blocker-resolved-${group.workflow_id}`}
        >
          <span>{t("workflows:blockerResolved")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onClick={actions.onSyncNow}
            disabled={actions.syncing}
            data-testid={`workflow-sync-blocker-sync-${group.workflow_id}`}
          >
            {t("workflows:syncNow")}
          </Button>
        </div>
      ) : (
        <ul className="space-y-1">
          {group.tasks.map((task) => (
            <BlockerTaskRow key={task.id} group={group} task={task} actions={actions} />
          ))}
        </ul>
      )}
    </div>
  );
}

export type WorkflowSyncBlockerActions = {
  onMove: (group: WorkflowSyncBlockerGroup, task: WorkflowSyncBlockerTask) => void;
  onArchive: (group: WorkflowSyncBlockerGroup, task: WorkflowSyncBlockerTask) => void;
  onRefresh: () => void;
  onSyncNow: () => void;
  syncing: boolean;
  refreshing: boolean;
  refreshFailed: boolean;
  pendingTaskId: string | null;
  errorTaskId: string | null;
  dialogOpen: boolean;
};

/** Hook-owned blocker state; the card binds row clicks to its own dialogs. */
export type WorkflowSyncBlockerController = {
  archive: (
    taskId: string,
    workflowId: string,
    options?: { cascade?: boolean },
  ) => Promise<boolean> | void;
  refresh: () => void;
  loadExecutorType: (taskId: string) => Promise<string | null>;
  refreshing: boolean;
  refreshFailed: boolean;
  pendingTaskId: string | null;
  errorTaskId: string | null;
};

function BlockerWarnings({
  warnings,
  groups,
  actions,
}: {
  warnings: string[];
  groups: WorkflowSyncBlockerGroup[];
  actions: WorkflowSyncBlockerActions;
}) {
  const { t } = useTranslation();
  const byIndex = new Map(groups.map((group) => [group.warning_index, group]));
  return (
    <>
      {warnings.map((warning, index) => {
        const group = byIndex.get(index);
        return (
          <li
            key={`${index}-${warning}`}
            className={group ? "-ml-4 list-none text-foreground" : undefined}
          >
            {group ? <BlockerWarning group={group} actions={actions} /> : warning}
          </li>
        );
      })}
      {actions.refreshFailed && (
        <li className="list-none pt-1" data-testid="workflow-sync-blockers-refresh-error">
          <div role="alert" className="flex flex-wrap items-center gap-2 text-sm">
            <span>{t("workflows:blockerRefreshFailed")}</span>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              onClick={actions.onRefresh}
              disabled={actions.refreshing}
              data-testid="workflow-sync-blockers-refresh"
            >
              {actions.refreshing && (
                <IconLoader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />
              )}
              {t("workflows:blockerRetry")}
            </Button>
          </div>
        </li>
      )}
    </>
  );
}

function BlockerDialogs({
  controller,
  workspaceId,
  moveTarget,
  archiveTarget,
  setMoveTarget,
  setArchiveTarget,
}: {
  controller: WorkflowSyncBlockerController;
  workspaceId: string;
  moveTarget: WorkflowSyncBlockerTarget | null;
  archiveTarget: WorkflowSyncBlockerTarget | null;
  setMoveTarget: Dispatch<SetStateAction<WorkflowSyncBlockerTarget | null>>;
  setArchiveTarget: Dispatch<SetStateAction<WorkflowSyncBlockerTarget | null>>;
}) {
  const [archiveExecutorType, setArchiveExecutorType] = useState<string | null>(null);
  const archiveTaskId = archiveTarget?.task.id;
  useEffect(() => {
    setArchiveExecutorType(null);
    if (!archiveTaskId) return;
    let cancelled = false;
    controller.loadExecutorType(archiveTaskId).then((executorType) => {
      if (!cancelled) setArchiveExecutorType(executorType);
    });
    return () => {
      cancelled = true;
    };
  }, [archiveTaskId, controller.loadExecutorType]);
  return (
    <>
      {archiveTarget && (
        <TaskArchiveConfirmDialog
          open
          onOpenChange={(open) => {
            if (open) return;
            setArchiveTarget((current) =>
              current?.task.id === archiveTarget.task.id ? null : current,
            );
          }}
          taskTitle={archiveTarget.task.title}
          taskId={archiveTarget.task.id}
          isArchiving={controller.pendingTaskId === archiveTarget.task.id}
          executorType={archiveExecutorType}
          onConfirm={async ({ cascade }) => {
            await controller.archive(archiveTarget.task.id, archiveTarget.group.workflow_id, {
              cascade,
            });
          }}
          confirmTestId={`workflow-sync-blocker-archive-confirm-${archiveTarget.task.id}`}
        />
      )}
      <ChangeWorkflowDialog
        open={moveTarget !== null}
        onOpenChange={(open) => {
          if (open) return;
          setMoveTarget((current) => (current?.task.id === moveTarget?.task.id ? null : current));
        }}
        taskId={moveTarget?.task.id ?? null}
        workspaceId={workspaceId}
        expectedSourceWorkflowId={moveTarget?.group.workflow_id}
        onStaleSource={() => {
          setMoveTarget((current) => (current?.task.id === moveTarget?.task.id ? null : current));
          controller.refresh();
        }}
        onSuccess={() => {
          setMoveTarget((current) => (current?.task.id === moveTarget?.task.id ? null : current));
          controller.refresh();
        }}
        defaultSkipStepPrompt
      />
    </>
  );
}

function WarningsAlert({
  warnings,
  groups,
  controller,
  onSyncNow,
  syncing,
  workspaceId,
  testIdPrefix,
}: {
  warnings: string[];
  groups: WorkflowSyncBlockerGroup[];
  controller?: WorkflowSyncBlockerController;
  onSyncNow: () => void;
  syncing: boolean;
  workspaceId?: string;
  testIdPrefix: string;
}) {
  const [moveTarget, setMoveTarget] = useState<WorkflowSyncBlockerTarget | null>(null);
  const [archiveTarget, setArchiveTarget] = useState<WorkflowSyncBlockerTarget | null>(null);

  // A refresh can remove a row while its dialog is open. Close the dialog
  // rather than letting a stale target mutate the task later.
  useEffect(() => {
    const contains = (target: WorkflowSyncBlockerTarget | null) =>
      target !== null &&
      groups.some(
        (group) =>
          group.workflow_id === target.group.workflow_id &&
          group.tasks.some((task) => task.id === target.task.id),
      );
    if (!contains(moveTarget)) setMoveTarget(null);
    if (!contains(archiveTarget)) setArchiveTarget(null);
  }, [groups, moveTarget, archiveTarget]);

  if (warnings.length === 0) return null;
  const structuredActions =
    controller && workspaceId
      ? {
          ...controller,
          onMove: (group: WorkflowSyncBlockerGroup, task: WorkflowSyncBlockerTask) =>
            setMoveTarget({ group, task }),
          onArchive: (group: WorkflowSyncBlockerGroup, task: WorkflowSyncBlockerTask) =>
            setArchiveTarget({ group, task }),
          onRefresh: controller.refresh,
          onSyncNow,
          syncing,
          dialogOpen: moveTarget !== null || archiveTarget !== null,
        }
      : undefined;
  return (
    <>
      <Alert
        data-testid={`${testIdPrefix}-warnings`}
        className="border-amber-500/40 bg-amber-500/10 dark:border-amber-400/30 dark:bg-amber-400/10"
      >
        <IconAlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertDescription className="text-sm">
          <ul className="list-disc space-y-1 pl-4">
            {structuredActions ? (
              <BlockerWarnings warnings={warnings} groups={groups} actions={structuredActions} />
            ) : (
              warnings.map((warning, index) => (
                // Warnings are free-form backend sentences with no stable id;
                // include the index so repeated sentences keep unique keys.
                <li key={`${index}-${warning}`}>{warning}</li>
              ))
            )}
          </ul>
        </AlertDescription>
      </Alert>
      {controller && workspaceId && (
        <BlockerDialogs
          controller={controller}
          workspaceId={workspaceId}
          moveTarget={moveTarget}
          archiveTarget={archiveTarget}
          setMoveTarget={setMoveTarget}
          setArchiveTarget={setArchiveTarget}
        />
      )}
    </>
  );
}

type WorkflowSyncStatusCardProps = {
  config: RepoSyncStatus;
  syncing: boolean;
  onSyncNow: () => void;
  /** A domain-specific localized error for the shared status card. */
  errorMessage?: string;
  /** Prefix for test IDs; Prompt Sync reuses this card. */
  testIdPrefix?: string;
  /** Extra actions rendered beside Sync now. */
  actions?: ReactNode;
  /** Workspace needed by the blocker move/archive surfaces. */
  workspaceId?: string;
  /** Structured blocker controls for Workflow Sync's retained workflows. */
  blockerController?: WorkflowSyncBlockerController;
};

// WorkflowSyncStatusCard is the compact always-visible summary of an active
// GitHub sync (mirrors the GitHub integration's connection-status card):
// headline with state icon, repo and branch, a muted metadata line, the last
// error when failing, and any warnings from the most recent attempt —
// warnings can be present even when last_ok is true (e.g. one file failed to
// parse but the rest synced).
export function WorkflowSyncStatusCard({
  config,
  syncing,
  onSyncNow,
  errorMessage,
  testIdPrefix = "workflow-sync",
  actions,
  workspaceId,
  blockerController,
}: WorkflowSyncStatusCardProps) {
  const { t } = useTranslation();
  const state = syncState(config);
  return (
    <div
      className="rounded-lg border bg-card p-4 space-y-2"
      data-testid={`${testIdPrefix}-status`}
      data-state={state}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm">
          <StateIcon state={state} />
          <span>
            <Trans
              i18nKey="workflows:syncingFromRepository"
              values={{ repository: syncSourceLabel(config) }}
            >
              Syncing from <span className="font-semibold" />
            </Trans>
          </span>
          <Badge variant="secondary">{config.branch}</Badge>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {actions}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={onSyncNow}
            disabled={syncing}
            className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            data-testid={`${testIdPrefix}-now`}
          >
            {syncing ? (
              <IconLoader2 className="h-4 w-4 mr-2 animate-spin" />
            ) : (
              <IconRefresh className="h-4 w-4 mr-2" />
            )}
            {t("workflows:syncNow")}
          </Button>
        </div>
      </div>
      <MetadataLine config={config} />
      {state === "failed" && (
        <p className="text-xs text-destructive">
          {errorMessage || config.last_error || t("workflows:syncFailed")}
        </p>
      )}
      <WarningsAlert
        warnings={config.last_warnings ?? []}
        groups={config.last_blocked_workflows ?? []}
        controller={blockerController}
        onSyncNow={onSyncNow}
        syncing={syncing}
        workspaceId={workspaceId}
        testIdPrefix={testIdPrefix}
      />
    </div>
  );
}
