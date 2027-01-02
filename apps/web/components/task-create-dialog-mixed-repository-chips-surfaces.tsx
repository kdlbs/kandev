"use client";

import "./task-create-dialog-mobile-sources.css";
import { useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  IconArrowLeft,
  IconEraser,
  IconPlus,
  IconChevronRight,
  IconChevronDown,
  IconCode,
  IconFolder,
  IconGitBranch,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { TaskPickerDrawerContext } from "@/hooks/use-compact-task-chrome";
import {
  DesktopWorkspaceSourceMenu,
  WorkspaceSourceMenuContent,
  type WorkspaceSourceMenuProps,
} from "@/components/task-create-dialog-workspace-source-menu";
import { ClearRepositoriesButton } from "@/components/task-create-dialog-clear-repositories-button";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import {
  computeRepoChipDisplay,
  leafSegment,
} from "@/components/task-create-dialog-repo-chip-utils";
import { useTranslation } from "react-i18next";

type MobileMixedRepositoryChipsProps = WorkspaceSourceMenuProps & {
  selections: TaskWorkspaceSelection[];
  isLocalExecutor: boolean;
  selectionRows: React.ReactNode;
  sourceActionPlacement?: "inline" | "toolbar";
  sourceActionTarget?: HTMLElement | null;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryCreationOpen?: boolean;
  onClearAll?: () => void;
};

function selectionSummary(
  row: TaskWorkspaceSelection | undefined,
  props: Pick<WorkspaceSourceMenuProps, "repositories" | "discoveredRepositories">,
  isLocalExecutor: boolean,
  t: (key: string) => string,
) {
  if (!row) return { icon: IconPlus, name: t("task:addRepositoryOrFolder"), type: "", branch: "" };
  if (row.kind === "folder") {
    const type = t("task:folder");
    return {
      icon: IconFolder,
      name: row.displayName || leafSegment(row.localPath) || type,
      type,
      branch: "",
    };
  }
  if (row.kind === "remote") {
    const type = t("task:remoteRepository");
    return {
      icon: IconCode,
      name: row.fullName || row.providerName || type,
      type,
      branch: row.branch,
    };
  }
  const type = t("common:repository");
  const { repoLabel } = computeRepoChipDisplay(
    row,
    props.repositories,
    props.discoveredRepositories,
  );
  return {
    icon: IconCode,
    name: repoLabel || leafSegment(row.localPath ?? "") || type,
    type,
    branch: isLocalExecutor ? row.branch : row.baseBranch || row.branch,
  };
}

function RepositorySummary({
  summary: { icon: Icon, name, branch },
  count,
}: {
  summary: ReturnType<typeof selectionSummary>;
  count: number;
}) {
  return (
    <>
      <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      <span className={count ? "truncate" : "min-w-0 text-left wrap-anywhere"}>{name}</span>
      {count === 1 && branch && (
        <span className="flex min-w-0 max-w-[42%] items-center gap-1 text-muted-foreground">
          <IconGitBranch className="size-3.5 shrink-0" aria-hidden />
          <span className="truncate">{branch}</span>
        </span>
      )}
      {count > 1 && (
        <span className="shrink-0 rounded bg-foreground/10 px-1.5 tabular-nums">+{count - 1}</span>
      )}
      <IconChevronDown className="ml-auto size-4 shrink-0 text-muted-foreground" aria-hidden />
    </>
  );
}

function summaryLabel(
  summary: ReturnType<typeof selectionSummary>,
  count: number,
  title: string,
  branchLabel: string,
) {
  if (!count) return summary.name;
  const labels = [summary.name];
  if (summary.type !== summary.name) labels.push(summary.type);
  if (count === 1 && summary.branch) labels.push(branchLabel, summary.branch);
  return [...labels, title].join(", ");
}

export function MobileMixedRepositoryChips({
  selections,
  isLocalExecutor,
  selectionRows,
  freshBranchToggle,
  branchLocked,
  repositoryLocked,
  repositoryCreationOpen,
  sourceActionPlacement = "inline",
  sourceActionTarget,
  onClearAll,
  ...sourceProps
}: MobileMixedRepositoryChipsProps) {
  const { t } = useTranslation();
  const selectionsCount = selections.length;
  const inline = sourceActionPlacement === "inline";
  const title =
    inline && selections.some((row) => row.kind === "folder")
      ? t("task:workspaceContentsCount", { count: selectionsCount })
      : t("task:repositoriesSelected", { count: selectionsCount });
  const summary = selectionSummary(selections[0], sourceProps, isLocalExecutor, t);
  const [open, setOpen] = useState(false);
  const [view, setView] = useState<"manage" | "add">(selectionsCount > 0 ? "manage" : "add");
  const triggerRef = useRef<HTMLButtonElement>(null);
  const hasManagement = selectionsCount > 0;
  const close = () => {
    setOpen(false);
    setView(hasManagement ? "manage" : "add");
  };
  const openSheet = () => {
    if (!hasManagement) {
      sourceProps.onOpenRepositoryPicker?.();
      sourceProps.onRefreshRepositories?.();
    }
    setView(hasManagement ? "manage" : "add");
    setOpen(true);
  };
  const triggerLabel = hasManagement ? title : t("task:addRepositoryFolder");
  const trigger = (
    <button
      ref={triggerRef}
      type="button"
      onClick={openSheet}
      aria-haspopup="dialog"
      aria-expanded={open}
      data-variant={inline ? "outline" : undefined}
      aria-label={
        inline ? summaryLabel(summary, selectionsCount, title, t("task:branch")) : triggerLabel
      }
      data-testid="mobile-repository-manager"
      data-size={inline ? undefined : "icon"}
      className={
        inline
          ? "phone-action inline-flex h-11 min-h-11 w-full min-w-0 max-w-full cursor-pointer items-center gap-2 rounded-md border border-input bg-muted/50 px-2.5 text-sm font-medium hover:bg-muted active:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
          : "phone-action inline-flex h-11 min-h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-md text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
      }
    >
      {inline ? (
        <RepositorySummary summary={summary} count={selectionsCount} />
      ) : (
        <>
          <IconPlus className="h-4 w-4" aria-hidden />
          <span className="sr-only">{triggerLabel}</span>
        </>
      )}
    </button>
  );
  const triggerForSheet = inline || sourceActionTarget ? trigger : undefined;
  const triggerPortalTarget = inline ? undefined : sourceActionTarget;
  return (
    <MobileRepositorySheet
      open={open}
      onOpenChange={(nextOpen) => (nextOpen ? setOpen(true) : close())}
      view={view}
      title={title}
      inline={inline}
      hasManagement={hasManagement}
      selectionsCount={selectionsCount}
      selectionRows={selectionRows}
      freshBranchToggle={freshBranchToggle}
      branchLocked={branchLocked}
      repositoryLocked={repositoryLocked}
      onClearAll={onClearAll}
      repositoryCreationOpen={repositoryCreationOpen}
      sourceProps={sourceProps}
      trigger={triggerForSheet}
      triggerPortalTarget={triggerPortalTarget}
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        window.requestAnimationFrame(() => {
          const trigger = triggerRef.current;
          if (trigger?.isConnected) trigger.focus();
        });
      }}
      onClose={close}
      onViewChange={setView}
    />
  );
}

type MobileRepositorySheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  view: "manage" | "add";
  title: string;
  inline: boolean;
  hasManagement: boolean;
  selectionsCount: number;
  selectionRows: React.ReactNode;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryLocked?: boolean;
  repositoryCreationOpen?: boolean;
  onClearAll?: () => void;
  sourceProps: WorkspaceSourceMenuProps;
  trigger?: React.ReactElement;
  triggerPortalTarget?: HTMLElement | null;
  onCloseAutoFocus: (event: Event) => void;
  onClose: () => void;
  onViewChange: (view: "manage" | "add") => void;
};

function MobileRepositorySheet({
  open,
  onOpenChange,
  view,
  title,
  inline,
  hasManagement,
  selectionsCount,
  selectionRows,
  freshBranchToggle,
  branchLocked,
  repositoryLocked,
  repositoryCreationOpen,
  onClearAll,
  sourceProps,
  trigger,
  triggerPortalTarget,
  onCloseAutoFocus,
  onClose,
  onViewChange,
}: MobileRepositorySheetProps) {
  const { t } = useTranslation();

  return (
    <MobilePickerSheet
      open={open}
      onOpenChange={onOpenChange}
      title={view === "manage" ? title : t("task:addToWorkspace")}
      trigger={trigger}
      triggerPortalTarget={triggerPortalTarget}
      onCloseAutoFocus={onCloseAutoFocus}
      headerAction={
        view === "manage" || !hasManagement ? (
          <Button
            type="button"
            variant="ghost"
            onClick={onClose}
            data-testid="mobile-repository-done"
            className="min-h-11 cursor-pointer px-2 text-xs"
          >
            {t("task:done")}
          </Button>
        ) : (
          <Button
            type="button"
            variant="ghost"
            onClick={() => onViewChange("manage")}
            data-testid="mobile-repository-back"
            className="min-h-11 cursor-pointer px-2 text-xs"
          >
            <IconArrowLeft className="mr-1 size-4" aria-hidden="true" />
            {t("common:back")}
          </Button>
        )
      }
      contentTestId="mobile-repository-sheet-content"
      bodyClassName={
        view === "add"
          ? "mobile-source-picker flex flex-[1_1_70dvh] flex-col overscroll-contain"
          : "overscroll-contain"
      }
      compactShort={view === "add"}
      onEscapeKeyDown={(event) => {
        if (
          repositoryCreationOpen ||
          document.querySelector('[data-testid="create-local-repository-drawer"]')
        ) {
          event.preventDefault();
        }
      }}
      onPointerDownOutside={repositoryCreationOpen ? (event) => event.preventDefault() : undefined}
      onFocusOutside={open ? (event) => event.preventDefault() : undefined}
    >
      {view === "manage" ? (
        <MobileRepositoryManagement
          selectionRows={selectionRows}
          freshBranchToggle={freshBranchToggle}
          branchLocked={branchLocked}
          repositoryLocked={repositoryLocked}
          inline={inline}
          selectionsCount={selectionsCount}
          onClearAll={onClearAll}
          onAdd={() => {
            sourceProps.onOpenRepositoryPicker?.();
            sourceProps.onRefreshRepositories?.();
            onViewChange("add");
          }}
        />
      ) : (
        open && <WorkspaceSourceMenuContent {...sourceProps} onClose={onClose} fillHeight />
      )}
    </MobilePickerSheet>
  );
}

function MobileRepositoryManagement({
  selectionRows,
  freshBranchToggle,
  branchLocked,
  repositoryLocked,
  inline,
  selectionsCount,
  onClearAll,
  onAdd,
}: {
  selectionRows: React.ReactNode;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryLocked?: boolean;
  inline: boolean;
  selectionsCount: number;
  onClearAll?: () => void;
  onAdd: () => void;
}) {
  const { t } = useTranslation();
  const managementRef = useRef<HTMLDivElement>(null);
  const handleClearAll = () => {
    onClearAll?.();
    // The clear click removes the control from this list; keep keyboard focus
    // on the Add row that takes its place.
    managementRef.current
      ?.querySelector<HTMLElement>('[data-testid="mobile-repository-add"]')
      ?.focus();
  };
  if (inline) {
    return (
      <div
        ref={managementRef}
        className="flex flex-col gap-2"
        data-testid="mobile-repository-management"
      >
        <div className="mobile-source-list flex flex-col divide-y divide-border/70 rounded-lg border bg-muted/40">
          <TaskPickerDrawerContext.Provider value>{selectionRows}</TaskPickerDrawerContext.Provider>
          {onClearAll ? (
            <button
              type="button"
              onClick={handleClearAll}
              data-testid="mobile-repository-clear-all"
              className="flex min-h-11 w-full cursor-pointer items-center gap-2 px-2.5 py-2 text-left text-sm font-medium text-muted-foreground hover:bg-muted hover:text-foreground active:bg-muted focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
            >
              <IconEraser className="size-4 shrink-0" aria-hidden />
              <span className="min-w-0 flex-1 wrap-anywhere">{t("task:clearAll")}</span>
            </button>
          ) : null}
          {!repositoryLocked && (
            <button
              type="button"
              onClick={onAdd}
              data-testid="mobile-repository-add"
              className="flex min-h-12 w-full cursor-pointer items-center gap-2 rounded-b-lg px-2.5 py-2 text-left text-sm font-medium text-primary dark:text-blue-300 hover:bg-muted active:bg-muted focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
            >
              <IconPlus className="size-4 shrink-0" aria-hidden />
              <span className="min-w-0 flex-1 wrap-anywhere">
                {t("task:addRepositoryOrFolder")}
              </span>
              <IconChevronRight
                className="mx-1 size-4 shrink-0 text-muted-foreground rtl:rotate-180"
                aria-hidden
              />
            </button>
          )}
        </div>
        {branchLocked ? null : freshBranchToggle}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-3" data-testid="mobile-repository-management">
      <div className="flex flex-col gap-2">{selectionRows}</div>
      {branchLocked ? null : freshBranchToggle}
      {repositoryLocked ? null : (
        <button
          type="button"
          onClick={onAdd}
          data-testid="mobile-repository-add"
          className="inline-flex min-h-11 items-center justify-center self-start rounded-md px-2 text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
        >
          {sourceAddLabel(t, selectionsCount)}
        </button>
      )}
    </div>
  );
}

type DesktopMixedRepositoryChipsProps = WorkspaceSourceMenuProps & {
  selectionRows: React.ReactNode;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  compact?: boolean;
  sourceActionPlacement?: "inline" | "toolbar";
  sourceActionTarget?: HTMLElement | null;
  onClearAll?: () => void;
};

export function DesktopMixedRepositoryChips({
  selectionRows,
  freshBranchToggle,
  branchLocked,
  compact,
  sourceActionPlacement = "inline",
  sourceActionTarget,
  onClearAll,
  ...sourceProps
}: DesktopMixedRepositoryChipsProps) {
  const chipsContainerRef = useRef<HTMLDivElement>(null);
  const sourceMenu = (
    <DesktopWorkspaceSourceMenu {...sourceProps} iconOnly={sourceActionPlacement === "toolbar"} />
  );
  const handleClearAll = () => {
    onClearAll?.();
    // The clear click removes the control from this row; keep keyboard focus
    // on the Add control that takes its place.
    chipsContainerRef.current
      ?.querySelector<HTMLElement>('[data-testid="add-repository"]')
      ?.focus();
  };
  return (
    <>
      <div
        ref={chipsContainerRef}
        className={`flex min-h-9 flex-wrap items-center gap-2 ${compact ? "w-auto" : "w-full"}`}
        data-testid="mixed-repository-chips"
      >
        {selectionRows}
        {branchLocked ? null : freshBranchToggle}
        {onClearAll ? <ClearRepositoriesButton onClear={handleClearAll} /> : null}
        {sourceProps.repositoryLocked || sourceActionPlacement === "toolbar" ? null : sourceMenu}
      </div>
      {!sourceProps.repositoryLocked && sourceActionPlacement === "toolbar" && sourceActionTarget
        ? createPortal(sourceMenu, sourceActionTarget)
        : null}
    </>
  );
}

function sourceAddLabel(t: (key: string, options?: { count: number }) => string, count: number) {
  return count === 0 ? t("task:addRepositoryFolder") : t("task:add");
}
