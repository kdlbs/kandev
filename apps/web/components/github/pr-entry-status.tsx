"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { CHANGE_REQUEST_STATUS_CHIP_CLASS } from "@/components/integrations/change-request-status-chrome";
import { useAppStore } from "@/components/state-provider";
import { useScopedTaskPRResult } from "@/hooks/domains/github/scoped-task-pr-context";
import { taskPRInfoFromSummary, type TaskPRInfo } from "@/lib/task-pr-info";
import type { AppState } from "@/lib/state/store";
import { selectTaskStatusSummary } from "@/lib/task-status-summary";
import type { TaskPR } from "@/lib/types/github";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import { cn } from "@/lib/utils";
import { PRStatusGlyph } from "./pr-status-glyph";
import { getPRAggregateStatusColor } from "./pr-task-icon";
import {
  getCompactPRStatusAccessibleLabels,
  getTaskPRIconCIState,
  getTaskPRIconCornerHasProgress,
} from "./pr-task-workflow-projection";

const NO_FULL_PRS: TaskPR[] = [];

export type PREntryStatus = {
  info: TaskPRInfo;
  /** Total linked PRs, including terminal siblings. */
  count: number;
  /** Lower-case lifecycle state from the summary. */
  state: string;
  terminal: boolean;
  /** The composer shows this as a chip; terminal single PRs use their notice. */
  showComposerChip: boolean;
};

function entryCount(info: TaskPRInfo): number {
  return typeof info.count === "number" && info.count > 0 ? info.count : 1;
}

function hasTaskPRDeletion(state: AppState, taskId: string): boolean {
  const deleted = state.taskPRs.deletedAssociationIdsByTaskId?.[taskId];
  if (!deleted || Object.keys(deleted).length === 0) return false;
  return (
    state.taskPRs.workspaceId === state.workspaces.activeId &&
    state.taskPRs.workspaceContextGeneration === state.workspaceContextGeneration
  );
}

/** Maps a bounded status summary to the compact entry presentation. */
export function taskPREntryStatus(
  summary: AppState["taskOverview"]["byId"][string]["statusSummary"],
): PREntryStatus | undefined {
  const info = taskPRInfoFromSummary(summary);
  if (!info) return undefined;
  const pullRequest = summary?.pull_request;
  const declaredState = pullRequest?.state?.toLowerCase();
  const state = declaredState || info.state.toLowerCase();
  const count = entryCount(info);
  const terminal = state === "merged" || state === "closed";
  const openCount = pullRequest?.open_count ?? 0;
  const openQualified = declaredState
    ? declaredState === "open" || declaredState === "draft"
    : openCount > 0;
  return {
    info,
    count,
    state,
    terminal,
    showComposerChip: count > 1 || (!terminal && openQualified),
  };
}

/**
 * Selects the selected task's summary for the compact entry indicator. The
 * summary must belong to the active workspace; a deletion tombstone from the
 * same workspace and generation suppresses it until the full list settles.
 * The canonical task record and the independently retained summary projection
 * are merged by revision, and one of their stored references is returned so
 * subscriptions stay stable.
 */
export function selectTaskPREntrySummary(
  state: AppState,
  taskId: string | null,
): TaskStatusSummary | null | undefined {
  if (!taskId) return undefined;
  const task = state.taskOverview.byId[taskId];
  if (!task || task.isArchived) return undefined;
  if (task.workspaceId !== state.workspaces.activeId) return undefined;
  if (hasTaskPRDeletion(state, taskId)) return undefined;
  return selectTaskStatusSummary(task.statusSummary, [
    state.taskOverview.statusSummariesById[taskId],
  ]);
}

/**
 * Reads the compact summary for surfaces that already own a `useTaskPR`
 * subscription. Full records and a settled detail read always win. A scoped
 * provider owns cross-workspace detail and never falls back to this
 * workspace's overview.
 */
export function useTaskPREntryStatus(
  taskId: string | null,
  prs: TaskPR[],
  loaded: boolean,
): PREntryStatus | undefined {
  const scopedActive = useScopedTaskPRResult(taskId) !== null;
  const summary = useAppStore((state) => selectTaskPREntrySummary(state, taskId));
  const hasFullRecords = prs.length > 0;

  return useMemo(() => {
    if (!taskId || scopedActive || hasFullRecords || loaded) return undefined;
    return taskPREntryStatus(summary);
  }, [hasFullRecords, loaded, scopedActive, summary, taskId]);
}

export function preEntryStatusColor(status: PREntryStatus): string {
  return getPRAggregateStatusColor(status.info.aggregateState ?? status.info.state);
}

function entryStatusGlyphMargin(
  cornerHasProgress: boolean,
  size: "task" | "topbar",
): string | undefined {
  if (!cornerHasProgress) return undefined;
  return size === "topbar" ? "mr-[8px]" : "mr-[11px]";
}

/** Shares the sidebar's compact glyph, color mapping, and status labels. */
export function PREntryStatusGlyph({
  status,
  size = "task",
}: {
  status: PREntryStatus;
  size?: "task" | "topbar";
}) {
  const cornerHasProgress = getTaskPRIconCornerHasProgress(NO_FULL_PRS, status.info, false);
  return (
    <PRStatusGlyph
      size={size}
      colorClassName={preEntryStatusColor(status)}
      hasMergeConflicts={status.info.hasMergeConflicts === true}
      ciState={getTaskPRIconCIState(NO_FULL_PRS, status.info, false)}
      cornerHasProgress={cornerHasProgress}
      className={entryStatusGlyphMargin(cornerHasProgress, size)}
      autoFixEnabled={status.info.autoFixEnabled === true}
      autoMergeEnabled={status.info.autoMergeEnabled === true}
    />
  );
}

export function preEntryStatusAccessibleLabel(
  status: PREntryStatus,
  t: TFunction,
  variant: "topbar" | "chip",
): string {
  const base =
    variant === "chip" ? chipAccessibleLabel(status, t) : topbarAccessibleLabel(status, t);
  const labels = getCompactPRStatusAccessibleLabels(status.info, t);
  if (status.info.hasMergeConflicts) labels.push(t("github:conflicts"));
  return [base, ...labels].join(", ");
}

function chipAccessibleLabel(status: PREntryStatus, t: TFunction): string {
  if (status.count === 1) {
    return t("github:pullRequestCiStatusAria", {
      number: status.info.number,
      automation: "",
    });
  }
  return t("github:pullRequestCountCiStatusAria", {
    count: status.count,
    automation: "",
  });
}

function topbarAccessibleLabel(status: PREntryStatus, t: TFunction): string {
  if (status.count === 1) {
    return t("github:pullRequestStatus", { number: status.info.number });
  }
  return `${status.count} ${t("github:prs")}`;
}

function entryStatusLabel(status: PREntryStatus, t: TFunction): string {
  if (status.count > 1) return `${status.count} ${t("github:prs")}`;
  return `#${status.info.number}`;
}

/**
 * Read-only top-bar position for the known summary. The full button replaces
 * it as soon as the shared detail store supplies records.
 */
export function PRTopbarEntryStatus({ status }: { status: PREntryStatus }) {
  const { t } = useTranslation();
  return (
    <span
      data-testid="pr-topbar-button"
      data-pr-entry-status="true"
      data-pr-number={status.info.number}
      data-pr-count={status.count > 1 ? status.count : undefined}
      data-pr-state={status.info.state}
      role="img"
      aria-label={preEntryStatusAccessibleLabel(status, t, "topbar")}
      className="inline-flex h-7 shrink-0 cursor-default items-center justify-center gap-1.5 whitespace-nowrap rounded-md border border-border bg-background px-2 text-xs/relaxed font-medium dark:bg-input/30"
    >
      <PREntryStatusGlyph status={status} size="topbar" />
      <span className="text-xs font-medium">{entryStatusLabel(status, t)}</span>
    </span>
  );
}

/**
 * Read-only composer chip for the known summary. It occupies the full chip's
 * position and is replaced by the existing interactive chip on detail
 * receipt.
 */
export function PRComposerEntryChip({ status }: { status: PREntryStatus }) {
  const { t } = useTranslation();
  return (
    <span
      data-slot="change-request-status-chip"
      data-testid="pr-status-chip"
      data-pr-entry-status="true"
      data-pr-number={status.info.number}
      data-pr-count={status.count > 1 ? status.count : undefined}
      data-pr-state={status.info.state}
      data-pr-ready-to-merge="false"
      role="img"
      aria-label={preEntryStatusAccessibleLabel(status, t, "chip")}
      className={cn(CHANGE_REQUEST_STATUS_CHIP_CLASS, "cursor-default")}
    >
      <PREntryStatusGlyph status={status} />
      {status.count > 1 && (
        <span className="text-[9px] font-semibold leading-none tabular-nums">{status.count}</span>
      )}
    </span>
  );
}
