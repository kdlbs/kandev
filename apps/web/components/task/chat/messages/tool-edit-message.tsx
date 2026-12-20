"use client";

import { memo, type ReactNode } from "react";
import {
  IconArrowRight,
  IconCheck,
  IconChevronDown,
  IconChevronRight,
  IconEdit,
  IconFilePlus,
  IconTrash,
  IconX,
} from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { LineStat } from "@/components/diff-stat";
import { transformPathsInText } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import { DiffViewBlock } from "./diff-view-block";
import { ExpandableRow } from "./expandable-row";
import { transformFileMutation, type FileMutation } from "@/lib/diff";
import { useExpandState } from "./use-expand-state";
import { normalizeToolCallStatus } from "@/lib/utils/tool-call-status";
import { displayToolPath } from "./tool-file-path-display";
import { ToolFileActionButton } from "./tool-file-action-button";
import {
  actionPathForGroup,
  buildFileGroups,
  groupHasBody,
  groupNeedsDetailsFallback,
  verifiedDiffCounts,
  writeLineCount,
  type FileGroupOperation,
  type FileTargetGroup,
} from "./tool-edit-message-model";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

type ModifyFilePayload = {
  file_path?: string;
  mutations?: FileMutation[];
  omitted?: boolean;
  error?: string;
};

type ToolEditMetadata = {
  tool_call_id?: string;
  title?: string;
  status?: string;
  normalized?: { modify_file?: ModifyFilePayload };
};

const DETAILS_UNAVAILABLE_KEY = "task:toolFileDetailsUnavailable";

type ToolEditMessageProps = {
  comment: Message;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
};

function operationLabel(t: TFunction, operation: FileGroupOperation): string {
  switch (operation) {
    case "write":
      return t("task:toolActionWrite");
    case "rename":
      return t("task:rename");
    case "delete":
      return t("task:delete");
    default:
      return t("task:toolActionEdit");
  }
}

function OperationIcon({ operation }: { operation: FileGroupOperation }) {
  const className = "h-4 w-4 text-muted-foreground";
  if (operation === "write") return <IconFilePlus aria-hidden className={className} />;
  if (operation === "delete") return <IconTrash aria-hidden className={className} />;
  return <IconEdit aria-hidden className={className} />;
}

function EditStatusIndicator({ status, t }: { status: string | undefined; t: TFunction }) {
  if (status === "complete")
    return <IconCheck aria-label={t("task:completed")} className="h-3.5 w-3.5 text-green-500" />;
  if (status === "error") {
    return (
      <span className="inline-flex items-center gap-1 text-red-500">
        <IconX aria-hidden className="h-3.5 w-3.5" />
        <span>{t("task:turnChangesStatus_failed")}</span>
      </span>
    );
  }
  if (status === "cancelled") {
    return <span className="text-muted-foreground">{t("task:cancelled")}</span>;
  }
  if (status === "running") {
    return (
      <span className="inline-flex items-center gap-1 text-muted-foreground">
        <GridSpinner className="text-muted-foreground" />
        <span>{t("task:running")}</span>
      </span>
    );
  }
  return null;
}

function TargetLabel({
  group,
  status,
  worktreePath,
  t,
}: {
  group: FileTargetGroup;
  status: string | undefined;
  worktreePath?: string;
  t: TFunction;
}) {
  const action = operationLabel(t, group.operation);
  if (group.operation === "rename") {
    const source = displayToolPath(group.path, worktreePath);
    const destination = group.destinationPath
      ? displayToolPath(group.destinationPath, worktreePath)
      : "";
    return (
      <span className="inline-flex min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5 font-mono text-xs text-muted-foreground">
        <span>{action}</span>
        {source && (
          <span title={group.path} className="wrap-anywhere">
            {source}
          </span>
        )}
        {destination && (
          <>
            <IconArrowRight aria-hidden className="inline h-3.5 w-3.5 shrink-0 self-center" />
            <span title={group.destinationPath} className="wrap-anywhere">
              {destination}
            </span>
          </>
        )}
      </span>
    );
  }
  const target = displayToolPath(group.path, worktreePath);
  const base = target ? `${action} ${target}` : action;
  const lineCount = writeLineCount(group, status);
  if (lineCount !== null) {
    return (
      <span className="font-mono text-xs text-muted-foreground wrap-anywhere">
        {t("task:editSummaryLines", { summary: base, count: lineCount })}
      </span>
    );
  }
  return <span className="font-mono text-xs text-muted-foreground wrap-anywhere">{base}</span>;
}

function GroupBody({ group }: { group: FileTargetGroup }) {
  return (
    <div className="space-y-2">
      {group.mutations.map((mutation, index) => {
        const hasDiff =
          (mutation.diff && mutation.diff.trim() !== "") ||
          (mutation.type === "create" && typeof mutation.content === "string");
        const diffData = hasDiff ? transformFileMutation(group.path, mutation) : null;
        if (diffData?.diff) {
          return (
            <DiffViewBlock
              key={`${group.path}-${index}`}
              data={diffData}
              className="mt-0 border-0 px-0"
            />
          );
        }
        if (typeof mutation.content === "string" && mutation.content !== "") {
          return (
            <div key={`${group.path}-${index}`} className="pl-4 border-l-2 border-border/30">
              <pre className="text-xs bg-muted/30 rounded p-2 overflow-x-auto max-h-[300px] overflow-y-auto whitespace-pre-wrap">
                {mutation.content}
              </pre>
            </div>
          );
        }
        return null;
      })}
    </div>
  );
}

function GroupSummaryRow({
  group,
  status,
  worktreePath,
  sessionId,
  onOpenFile,
  t,
  showAction,
}: {
  group: FileTargetGroup;
  status: string | undefined;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
  t: TFunction;
  showAction: boolean;
}) {
  const counts = verifiedDiffCounts(group, status);
  const actionPath = actionPathForGroup(group);
  const startLine = group.mutations[0]?.start_line;
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
      <TargetLabel group={group} status={status} worktreePath={worktreePath} t={t} />
      {counts && (
        <LineStat
          added={counts.additions}
          removed={counts.deletions}
          className="shrink-0 font-normal"
        />
      )}
      {showAction && actionPath && (
        <ToolFileActionButton
          filePath={actionPath}
          worktreePath={worktreePath}
          onOpenFile={onOpenFile}
          startLine={startLine}
          sessionId={sessionId}
        />
      )}
    </div>
  );
}

function SingleFileRow({
  group,
  modify,
  status,
  worktreePath,
  sessionId,
  onOpenFile,
  t,
}: {
  group: FileTargetGroup;
  modify: ModifyFilePayload | undefined;
  status: string | undefined;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
  t: TFunction;
}) {
  const autoExpanded = status === "running";
  const { isExpanded, handleToggle } = useExpandState(status, autoExpanded);
  const bodyAvailable = groupHasBody(group);
  const fallbackVisible =
    groupNeedsDetailsFallback(group) && (status === "complete" || status === undefined);
  const errorText = modify?.error?.trim();
  const showOmitted = modify?.omitted === true && !fallbackVisible;

  return (
    <ExpandableRow
      icon={<OperationIcon operation={group.operation} />}
      hasExpandableContent={bodyAvailable}
      isExpanded={isExpanded}
      onToggle={handleToggle}
      header={
        <div className="min-w-0 space-y-0.5">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
            <GroupSummaryRow
              group={group}
              status={status}
              worktreePath={worktreePath}
              sessionId={sessionId}
              onOpenFile={onOpenFile}
              t={t}
              showAction
            />
            <EditStatusIndicator status={status} t={t} />
          </div>
          {errorText && <p className="wrap-anywhere text-xs text-red-500">{errorText}</p>}
          {(fallbackVisible || showOmitted) && (
            <p className="text-xs text-muted-foreground">{t(DETAILS_UNAVAILABLE_KEY)}</p>
          )}
        </div>
      }
    >
      <GroupBody group={group} />
    </ExpandableRow>
  );
}

function FileGroupRow({
  group,
  status,
  worktreePath,
  sessionId,
  onOpenFile,
  t,
}: {
  group: FileTargetGroup;
  status: string | undefined;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
  t: TFunction;
}) {
  const { isExpanded, handleToggle } = useExpandState(
    status,
    false,
    "file-" + encodeURIComponent(group.path),
  );
  const bodyAvailable = groupHasBody(group);
  const fallbackVisible =
    groupNeedsDetailsFallback(group) && (status === "complete" || status === undefined);
  const toggleLabel = isExpanded ? t("task:hideDetails") : t("task:showDetails");
  return (
    <div className="rounded" data-testid="tool-file-row" data-file-path={group.path}>
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 px-1 py-0.5 text-xs">
        {bodyAvailable ? (
          <button
            type="button"
            aria-expanded={isExpanded}
            aria-label={toggleLabel}
            title={toggleLabel}
            onClick={handleToggle}
            className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          >
            {isExpanded ? (
              <IconChevronDown aria-hidden className="h-4 w-4" />
            ) : (
              <IconChevronRight aria-hidden className="h-4 w-4" />
            )}
          </button>
        ) : (
          <span className="h-7 w-7 shrink-0 max-md:h-11 max-md:w-11" aria-hidden />
        )}
        <GroupSummaryRow
          group={group}
          status={status}
          worktreePath={worktreePath}
          sessionId={sessionId}
          onOpenFile={onOpenFile}
          t={t}
          showAction
        />
      </div>
      {fallbackVisible && (
        <p className="wrap-anywhere pl-9 text-xs text-muted-foreground">
          {t(DETAILS_UNAVAILABLE_KEY)}
        </p>
      )}
      {isExpanded && bodyAvailable && (
        <div className="mt-1 ml-9 min-w-0">
          <GroupBody group={group} />
        </div>
      )}
    </div>
  );
}

function MultiFileCall({
  groups,
  modify,
  status,
  worktreePath,
  sessionId,
  onOpenFile,
  t,
}: {
  groups: FileTargetGroup[];
  modify: ModifyFilePayload | undefined;
  status: string | undefined;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
  t: TFunction;
}) {
  const { isExpanded, handleToggle } = useExpandState(status, true);
  const errorText = modify?.error?.trim();
  return (
    <ExpandableRow
      icon={<IconEdit aria-hidden className="h-4 w-4 text-muted-foreground" />}
      hasExpandableContent={groups.length > 0}
      isExpanded={isExpanded}
      onToggle={handleToggle}
      header={
        <div className="min-w-0 space-y-0.5">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
            <span className="font-mono text-xs text-muted-foreground">
              {t("task:fileCountLabel", { count: groups.length })}
            </span>
            <EditStatusIndicator status={status} t={t} />
          </div>
          {errorText && <p className="wrap-anywhere text-xs text-red-500">{errorText}</p>}
          {modify?.omitted && (
            <p className="text-xs text-muted-foreground">{t(DETAILS_UNAVAILABLE_KEY)}</p>
          )}
        </div>
      }
    >
      <div className="space-y-1">
        {groups.map((group, index) => (
          <FileGroupRow
            key={`${group.path}-${group.destinationPath ?? ""}-${index}`}
            group={group}
            status={status}
            worktreePath={worktreePath}
            sessionId={sessionId}
            onOpenFile={onOpenFile}
            t={t}
          />
        ))}
      </div>
    </ExpandableRow>
  );
}

function EmptyEditRow({
  title,
  omitted,
  status,
  t,
}: {
  title: string;
  omitted: boolean;
  status: string | undefined;
  t: TFunction;
}): ReactNode {
  return (
    <ExpandableRow
      icon={<IconEdit aria-hidden className="h-4 w-4 text-muted-foreground" />}
      hasExpandableContent={false}
      isExpanded={false}
      onToggle={() => undefined}
      header={
        <div className="min-w-0 space-y-0.5 text-xs">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <span className="font-mono text-muted-foreground wrap-anywhere">{title}</span>
            <EditStatusIndicator status={status} t={t} />
          </div>
          {omitted && <p className="text-muted-foreground">{t(DETAILS_UNAVAILABLE_KEY)}</p>}
        </div>
      }
    />
  );
}

// Edit/write tool call: localized action, target, verified counts and per-file diffs.
export const ToolEditMessage = memo(function ToolEditMessage({
  comment,
  worktreePath,
  sessionId,
  onOpenFile,
}: ToolEditMessageProps) {
  const { t } = useTranslation();
  const metadata = comment.metadata as ToolEditMetadata | undefined;
  const status = normalizeToolCallStatus(metadata?.status);
  const modify = metadata?.normalized?.modify_file;
  const groups = buildFileGroups(modify);

  if (groups.length === 0) {
    const fallbackTitle = transformPathsInText(
      metadata?.title || comment.content || t("task:toolCall"),
      worktreePath,
    );
    return (
      <EmptyEditRow
        title={fallbackTitle}
        omitted={modify?.omitted === true}
        status={status}
        t={t}
      />
    );
  }
  if (groups.length === 1) {
    return (
      <SingleFileRow
        group={groups[0]}
        modify={modify}
        status={status}
        worktreePath={worktreePath}
        sessionId={sessionId}
        onOpenFile={onOpenFile}
        t={t}
      />
    );
  }
  return (
    <MultiFileCall
      groups={groups}
      modify={modify}
      status={status}
      worktreePath={worktreePath}
      sessionId={sessionId}
      onOpenFile={onOpenFile}
      t={t}
    />
  );
});
