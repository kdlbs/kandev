"use client";

import { SymlinkIndicator } from "@/components/shared/symlink-indicator";

import {
  IconArrowBackUp,
  IconPlus,
  IconMinus,
  IconCheck,
  IconLoader2,
  IconPencil,
  IconCopy,
} from "@tabler/icons-react";

import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { LineStat } from "@/components/diff-stat";
import { FileStatusIcon } from "@/components/shared/file-status-icon";
import { FileIcon } from "@/components/ui/file-icon";
import { getFileCategory } from "@/lib/utils/file-types";
import { useCopyRepositoryPath } from "@/hooks/use-copy-repository-path";
import type { ChangedFile } from "./changes-panel-helpers";
import type { ChangedFileTarget } from "./changes-timeline-selection";
import type { OpenDiffOptions } from "@/lib/state/diff-target-types";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TouchFileRowContent } from "./changes-panel-touch-file-row";
import { ChangesPanelFileFolder, ChangesPanelFileName } from "./changes-panel-file-name";

const splitPath = (path: string) => {
  const lastSlash = path.lastIndexOf("/");
  if (lastSlash === -1) return { folder: "", file: path };
  return {
    folder: path.slice(0, lastSlash),
    file: path.slice(lastSlash + 1),
  };
};

export type FileRowProps = {
  file: ChangedFile;
  isPending: boolean;
  /** Historical commit files share the Changes row anatomy without mutation controls. */
  readOnly?: boolean;
  testId?: string;
  isSelected?: boolean;
  /** True when this file's diff/editor tab is the currently active dockview panel. */
  isActive?: boolean;
  onSelect?: (path: string, e: React.MouseEvent) => boolean;
  onOpenDiff: (path: string, options?: OpenDiffOptions) => void;
  // Multi-repo: handlers receive the file's repository_name so the per-file
  // staging op routes to the right git repo. Same-named files (e.g. README.md
  // in two repos) cannot be disambiguated by path alone.
  onStage: (path: string, repo?: string) => void;
  onUnstage: (path: string, repo?: string) => void;
  onDiscard: (path: string, repo?: string, anchor?: HTMLElement) => void;
  onEditFile: (path: string, repo?: string) => void;
  /**
   * Tree mode: skip the folder prefix, swap the left-side stage button for a
   * filetype icon, and surface the stage action only on row hover (VS Code-
   * style). The Unstaged / Staged section split keeps the staged state
   * visually obvious even without the always-on left chip.
   */
  treeMode?: boolean;
  /** Tree mode: left padding in pixels driven by depth. */
  indentPx?: number;
  /** Let the panel's logical row navigation focus this row without adding a Tab stop. */
  keyboardNavigable?: boolean;
};

export type FileRowContentProps = FileRowProps & {
  folder: string;
  name: string;
  onCopyPath: () => void;
};

function getFileRowClassName(props: FileRowProps, touchMode: boolean) {
  const selected = props.isSelected || props.isActive;
  return cn(
    "group flex items-center justify-between rounded-md border border-transparent -mx-1 text-sm cursor-pointer",
    touchMode ? "gap-1 px-1 py-0" : "gap-2 px-2 py-1.5 md:px-1 md:py-0.5",
    touchMode && "border-0",
    touchMode && selected && "ring-1 ring-primary/50",
    selected ? "border-primary/50 bg-card text-foreground hover:bg-muted/70" : "hover:bg-muted/60",
  );
}

function getFileRowPresentation(props: FileRowProps, touchMode: boolean) {
  const { file, readOnly, keyboardNavigable, onSelect } = props;
  return {
    "data-testid": props.testId ?? `file-row-${file.path.replace(/[/\\]/g, "-")}`,
    "data-changes-file": file.path,
    "data-commit-file-entry": readOnly ? "true" : undefined,
    "data-file-path": file.path,
    "aria-label": readOnly ? file.path : undefined,
    title: readOnly ? file.path : undefined,
    "data-changes-row-focus": keyboardNavigable || readOnly ? "" : undefined,
    tabIndex: keyboardNavigable || readOnly || onSelect ? -1 : undefined,
    "data-selected": props.isSelected ? "true" : "false",
    "data-active": props.isActive ? "true" : "false",
    className: getFileRowClassName(props, touchMode),
  };
}

function handleFileRowKeyDown(
  event: React.KeyboardEvent<HTMLLIElement>,
  keyboardNavigable?: boolean,
) {
  if (!keyboardNavigable || (event.key !== "Enter" && event.key !== " ")) return;
  if (event.target !== event.currentTarget) return;
  event.preventDefault();
  event.currentTarget.click();
}

function FileRowDeviceContent({
  props,
  folder,
  name,
  touchMode,
  onCopyPath,
}: {
  props: FileRowProps;
  folder: string;
  name: string;
  touchMode: boolean;
  onCopyPath: () => void;
}) {
  if (touchMode) {
    return <TouchFileRowContent {...props} folder={folder} name={name} onCopyPath={onCopyPath} />;
  }
  return <DesktopFileRowContent {...props} folder={folder} name={name} onCopyPath={onCopyPath} />;
}

function handleFileRowClick(props: FileRowProps, event: React.MouseEvent<HTMLLIElement>) {
  if (event.button === 2) return;
  if (props.readOnly) {
    props.onOpenDiff(props.file.path);
    return;
  }
  handleChangedFileClick(props, event);
}

function handleChangedFileClick(props: FileRowProps, event: React.MouseEvent<HTMLLIElement>) {
  const { file, onSelect, onOpenDiff, onEditFile } = props;
  if (onSelect?.(file.path, event)) {
    event.currentTarget.focus({ preventScroll: true });
    return;
  }
  if (getFileCategory(file.path) === "image") {
    onEditFile(file.path, file.repositoryName);
    return;
  }
  onOpenDiff(file.path, {
    source: "uncommitted",
    repositoryName: file.repositoryName,
    ...(file.changeLayer ? { changeLayer: file.changeLayer } : {}),
  });
}

export function FileRow(props: FileRowProps) {
  const { file } = props;
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const copyRepositoryPath = useCopyRepositoryPath();
  const touchMode = isMobile || !isFinePointer;
  const { folder, file: name } = splitPath(file.path);

  const handleCopyPath = () => {
    void copyRepositoryPath(file.path);
  };

  return (
    <li
      {...getFileRowPresentation(props, touchMode)}
      onClick={(event) => handleFileRowClick(props, event)}
      onKeyDown={(event) => handleFileRowKeyDown(event, props.keyboardNavigable)}
    >
      <FileRowDeviceContent
        props={props}
        folder={folder}
        name={name}
        touchMode={touchMode}
        onCopyPath={handleCopyPath}
      />
    </li>
  );
}

function DesktopFileRowContent({
  file,
  isPending,
  onStage,
  onUnstage,
  onDiscard,
  onEditFile,
  treeMode,
  indentPx,
  folder,
  name,
  onCopyPath,
  readOnly,
}: FileRowContentProps) {
  const showFolder = !treeMode && folder;
  return (
    <>
      <div
        className="flex items-center gap-2 min-w-0"
        style={indentPx ? { paddingLeft: indentPx } : undefined}
      >
        {readOnly && <FileIcon fileName={name} className="size-4 shrink-0" />}
        {!readOnly && treeMode && (
          <TreeModeFileActionSlot
            name={name}
            isPending={isPending}
            staged={file.staged}
            path={file.path}
            repo={file.repositoryName}
            onStage={onStage}
            onUnstage={onUnstage}
          />
        )}
        {!readOnly && !treeMode && (
          <StageButton
            isPending={isPending}
            staged={file.staged}
            path={file.path}
            repo={file.repositoryName}
            onStage={onStage}
            onUnstage={onUnstage}
          />
        )}
        <SymlinkIndicator isSymlink={file.isSymlink} />
        <button type="button" className="min-w-0 text-left cursor-pointer" title={file.path}>
          <p className="flex text-foreground text-xs min-w-0">
            {showFolder && <ChangesPanelFileFolder folder={folder} trailingSlash />}
            <ChangesPanelFileName name={name} />
          </p>
        </button>
      </div>
      <div className="grid items-center shrink-0 pointer-events-none [&>*]:col-start-1 [&>*]:row-start-1">
        <FileRowStats file={file} readOnly={readOnly} />
        {!readOnly && (
          <FileRowActions
            path={file.path}
            repo={file.repositoryName}
            onCopyPath={onCopyPath}
            onDiscard={onDiscard}
            onEditFile={onEditFile}
          />
        )}
      </div>
    </>
  );
}

function FileRowStats({ file, readOnly }: { file: ChangedFile; readOnly?: boolean }) {
  const { t } = useTranslation();
  const hasRetainedStats =
    file.displayStale && (file.plus !== undefined || file.minus !== undefined);
  const detailStateLabel =
    file.diffState === "unavailable" && !hasRetainedStats ? t("task:gitDiffUnavailable") : null;
  return (
    <div
      className={cn(
        "flex items-center gap-2 justify-end pointer-events-none",
        !readOnly && "transition-opacity group-hover:opacity-0 group-focus-within:opacity-0",
      )}
    >
      {(file.diffState !== "pending" || hasRetainedStats) &&
        (detailStateLabel ? (
          <span className="text-[10px] text-muted-foreground">{detailStateLabel}</span>
        ) : (
          <LineStat added={file.plus} removed={file.minus} />
        ))}
      <FileStatusIcon status={file.status} oldPath={file.oldPath} />
    </div>
  );
}

function TreeModeFileActionSlot({
  name,
  isPending,
  staged,
  path,
  repo,
  onStage,
  onUnstage,
}: {
  name: string;
  isPending: boolean;
  staged: boolean;
  path: string;
  repo?: string;
  onStage: (path: string, repo?: string) => void;
  onUnstage: (path: string, repo?: string) => void;
}) {
  return (
    <div
      data-testid="file-row-icon-action-slot"
      className="grid size-4 shrink-0 items-center justify-center [&>*]:col-start-1 [&>*]:row-start-1"
    >
      <FileIcon
        fileName={name}
        className={cn(
          "size-4 transition-opacity pointer-events-none",
          isPending ? "opacity-0" : "group-hover:opacity-0",
        )}
      />
      <div
        className={cn(
          !isPending &&
            "opacity-0 transition-opacity pointer-events-none group-hover:opacity-100 group-hover:pointer-events-auto",
        )}
      >
        <StageButton
          isPending={isPending}
          staged={staged}
          path={path}
          repo={repo}
          onStage={onStage}
          onUnstage={onUnstage}
        />
      </div>
    </div>
  );
}

function StageButton({
  isPending,
  staged,
  path,
  repo,
  onStage,
  onUnstage,
}: {
  isPending: boolean;
  staged: boolean;
  path: string;
  repo?: string;
  onStage: (path: string, repo?: string) => void;
  onUnstage: (path: string, repo?: string) => void;
}) {
  const { t } = useTranslation();
  if (isPending) {
    return (
      <div className="flex-shrink-0 flex items-center justify-center size-4">
        <IconLoader2 className="h-3 w-3 animate-spin text-muted-foreground" />
      </div>
    );
  }
  if (staged) {
    return (
      <button
        type="button"
        title={t("task:unstageFile")}
        className="group/unstage flex-shrink-0 flex items-center justify-center size-4 rounded bg-emerald-500/20 text-emerald-600 hover:bg-rose-500/20 hover:text-rose-600 cursor-pointer"
        onClick={(e) => {
          e.stopPropagation();
          onUnstage(path, repo);
        }}
      >
        <IconCheck className="h-3 w-3 group-hover/unstage:hidden" />
        <IconMinus className="h-2.5 w-2.5 hidden group-hover/unstage:block" />
      </button>
    );
  }
  return (
    <button
      type="button"
      title={t("task:stageFile")}
      className="flex-shrink-0 flex items-center justify-center size-4 rounded border border-dashed border-muted-foreground/50 text-muted-foreground hover:border-emerald-500 hover:text-emerald-500 hover:bg-emerald-500/10 cursor-pointer"
      onClick={(e) => {
        e.stopPropagation();
        onStage(path, repo);
      }}
    >
      <IconPlus className="h-2.5 w-2.5" />
    </button>
  );
}

function FileRowActions({
  path,
  repo,
  onCopyPath,
  onDiscard,
  onEditFile,
}: {
  path: string;
  repo?: string;
  onCopyPath: () => void;
  onDiscard: (path: string, repo?: string, anchor?: HTMLElement) => void;
  onEditFile: (path: string, repo?: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="file-row-hover-actions"
      className="flex items-center gap-1 justify-end transition-opacity opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 pointer-events-none group-hover:pointer-events-auto group-focus-within:pointer-events-auto"
    >
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            type="button"
            aria-label={t("task:discardChanges2")}
            className="text-muted-foreground hover:text-foreground cursor-pointer"
            onClick={(e) => {
              e.stopPropagation();
              onDiscard(path, repo, e.currentTarget);
            }}
          >
            <IconArrowBackUp className="h-3.5 w-3.5" />
          </button>
        </TooltipTrigger>
        <TooltipContent>{t("task:discardChanges2")}</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            type="button"
            aria-label={t("common:edit")}
            className="text-muted-foreground hover:text-foreground cursor-pointer"
            onClick={(e) => {
              e.stopPropagation();
              onEditFile(path, repo);
            }}
          >
            <IconPencil className="h-3.5 w-3.5" />
          </button>
        </TooltipTrigger>
        <TooltipContent>{t("common:edit")}</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            type="button"
            aria-label={t("task:copyPath")}
            className="text-muted-foreground hover:text-foreground cursor-pointer"
            onClick={(e) => {
              e.stopPropagation();
              onCopyPath();
            }}
          >
            <IconCopy className="h-3.5 w-3.5" />
          </button>
        </TooltipTrigger>
        <TooltipContent>{t("task:copyPath")}</TooltipContent>
      </Tooltip>
    </div>
  );
}

// --- Bulk action components (used by FileListSection) ---

export function DefaultActionButtons({
  actionLabel,
  isActionLoading,
  onAction,
  secondaryActionLabel,
  isSecondaryActionLoading,
  onSecondaryAction,
}: {
  actionLabel: string;
  isActionLoading?: boolean;
  onAction: () => void;
  secondaryActionLabel?: string;
  isSecondaryActionLoading?: boolean;
  onSecondaryAction?: () => void;
}) {
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="h-6 text-[11px] px-2.5 gap-1 cursor-pointer"
        onClick={onAction}
        disabled={isActionLoading}
      >
        {isActionLoading && <IconLoader2 className="h-3 w-3 animate-spin" />}
        {actionLabel}
      </Button>
      {onSecondaryAction && secondaryActionLabel && (
        <Button
          size="sm"
          variant="outline"
          className="h-6 text-[11px] px-2.5 gap-1 cursor-pointer"
          onClick={onSecondaryAction}
          disabled={isSecondaryActionLoading}
        >
          {isSecondaryActionLoading && <IconLoader2 className="h-3 w-3 animate-spin" />}
          {secondaryActionLabel}
        </Button>
      )}
    </>
  );
}

export function BulkActionBar({
  variant,
  selectionCount,
  selectedPaths,
  onBulkStage,
  onBulkUnstage,
  onBulkDiscard,
}: {
  variant: "unstaged" | "staged";
  selectionCount: number;
  selectedPaths: Set<string>;
  onBulkStage?: (paths: string[]) => void;
  onBulkUnstage?: (paths: string[]) => void;
  onBulkDiscard?: (paths: string[], anchor?: HTMLElement) => void;
}) {
  const paths = [...selectedPaths];
  return (
    <BulkActionBarContent
      variant={variant}
      selectionCount={selectionCount}
      onStage={onBulkStage ? () => onBulkStage(paths) : undefined}
      onUnstage={onBulkUnstage ? () => onBulkUnstage(paths) : undefined}
      onDiscard={onBulkDiscard ? (anchor) => onBulkDiscard(paths, anchor) : undefined}
    />
  );
}

export function BulkActionTargetBar({
  variant,
  selectionCount,
  selectedFiles,
  onBulkStage,
  onBulkUnstage,
  onBulkDiscard,
}: {
  variant: "unstaged" | "staged";
  selectionCount: number;
  selectedFiles: ChangedFileTarget[];
  onBulkStage?: (files: ChangedFileTarget[]) => void;
  onBulkUnstage?: (files: ChangedFileTarget[]) => void;
  onBulkDiscard?: (files: ChangedFileTarget[], anchor?: HTMLElement) => void;
}) {
  return (
    <BulkActionBarContent
      variant={variant}
      selectionCount={selectionCount}
      onStage={onBulkStage ? () => onBulkStage(selectedFiles) : undefined}
      onUnstage={onBulkUnstage ? () => onBulkUnstage(selectedFiles) : undefined}
      onDiscard={onBulkDiscard ? (anchor) => onBulkDiscard(selectedFiles, anchor) : undefined}
    />
  );
}

function BulkActionBarContent({
  variant,
  selectionCount,
  onStage,
  onUnstage,
  onDiscard,
}: {
  variant: "unstaged" | "staged";
  selectionCount: number;
  onStage?: () => void;
  onUnstage?: () => void;
  onDiscard?: (anchor?: HTMLElement) => void;
}) {
  const { t } = useTranslation();

  return (
    <div data-testid={`bulk-actions-${variant}`} className="flex items-center gap-1.5">
      <span className="text-[11px] text-muted-foreground">{selectionCount} selected</span>
      {variant === "unstaged" && onStage && (
        <Button
          data-testid="bulk-stage"
          size="sm"
          variant="outline"
          className="h-6 min-h-6 [@media(pointer:coarse)]:min-h-11 text-[11px] px-2.5 gap-1 cursor-pointer"
          onClick={onStage}
        >
          {t("task:stageCount", { selectionCount })}
        </Button>
      )}
      {variant === "staged" && onUnstage && (
        <Button
          data-testid={`bulk-unstage-${variant}`}
          size="sm"
          variant="outline"
          className="h-6 min-h-6 [@media(pointer:coarse)]:min-h-11 text-[11px] px-2.5 gap-1 cursor-pointer"
          onClick={onUnstage}
        >
          {t("task:unstageCount", { selectionCount })}
        </Button>
      )}
      {onDiscard && (
        <Button
          data-testid={`bulk-discard-${variant}`}
          size="sm"
          variant="outline"
          className="h-6 min-h-6 [@media(pointer:coarse)]:min-h-11 text-[11px] px-2.5 gap-1 cursor-pointer text-destructive hover:text-destructive"
          onClick={(e) => onDiscard(e.currentTarget)}
        >
          {t("task:discardCount", { selectionCount })}
        </Button>
      )}
    </div>
  );
}
