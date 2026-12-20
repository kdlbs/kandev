"use client";

import { useRef, useState } from "react";
import { createPortal } from "react-dom";
import { IconArrowLeft, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import {
  DesktopWorkspaceSourceMenu,
  WorkspaceSourceMenuContent,
  type WorkspaceSourceMenuProps,
} from "@/components/task-create-dialog-workspace-source-menu";
import { useTranslation } from "react-i18next";

type MobileMixedRepositoryChipsProps = WorkspaceSourceMenuProps & {
  selectionsCount: number;
  selectionRows: React.ReactNode;
  sourceActionPlacement?: "inline" | "toolbar";
  sourceActionTarget?: HTMLElement | null;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryCreationOpen?: boolean;
};

export function MobileMixedRepositoryChips({
  selectionsCount,
  selectionRows,
  freshBranchToggle,
  branchLocked,
  repositoryLocked,
  repositoryCreationOpen,
  sourceActionPlacement = "inline",
  sourceActionTarget,
  ...sourceProps
}: MobileMixedRepositoryChipsProps) {
  const { t } = useTranslation();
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
  const trigger = (
    <button
      ref={triggerRef}
      type="button"
      onClick={openSheet}
      aria-haspopup="dialog"
      aria-label={
        hasManagement
          ? t("task:repositoriesSelected", { count: selectionsCount })
          : t("task:addRepositoryFolder")
      }
      data-testid="mobile-repository-manager"
      data-size="icon"
      className="phone-action inline-flex h-11 min-h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-md text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
    >
      <IconPlus className="h-4 w-4" aria-hidden />
      <span className="sr-only">
        {hasManagement
          ? t("task:repositoriesSelected", { count: selectionsCount })
          : t("task:addRepositoryFolder")}
      </span>
    </button>
  );
  const triggerForSheet =
    sourceActionPlacement === "toolbar" && !sourceActionTarget ? undefined : trigger;
  const triggerPortalTarget = sourceActionPlacement === "toolbar" ? sourceActionTarget : undefined;
  return (
    <MobileRepositorySheet
      open={open}
      onOpenChange={(nextOpen) => (nextOpen ? setOpen(true) : close())}
      view={view}
      hasManagement={hasManagement}
      selectionsCount={selectionsCount}
      selectionRows={selectionRows}
      freshBranchToggle={freshBranchToggle}
      branchLocked={branchLocked}
      repositoryLocked={repositoryLocked}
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
  hasManagement: boolean;
  selectionsCount: number;
  selectionRows: React.ReactNode;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryLocked?: boolean;
  repositoryCreationOpen?: boolean;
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
  hasManagement,
  selectionsCount,
  selectionRows,
  freshBranchToggle,
  branchLocked,
  repositoryLocked,
  repositoryCreationOpen,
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
      title={mobileSourceTitle(t, view, selectionsCount)}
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
      bodyClassName={view === "add" ? "flex flex-col" : undefined}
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
          selectionsCount={selectionsCount}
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
  selectionsCount,
  onAdd,
}: {
  selectionRows: React.ReactNode;
  freshBranchToggle?: React.ReactNode;
  branchLocked?: boolean;
  repositoryLocked?: boolean;
  selectionsCount: number;
  onAdd: () => void;
}) {
  const { t } = useTranslation();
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
};

export function DesktopMixedRepositoryChips({
  selectionRows,
  freshBranchToggle,
  branchLocked,
  compact,
  sourceActionPlacement = "inline",
  sourceActionTarget,
  ...sourceProps
}: DesktopMixedRepositoryChipsProps) {
  const sourceMenu = (
    <DesktopWorkspaceSourceMenu {...sourceProps} iconOnly={sourceActionPlacement === "toolbar"} />
  );
  return (
    <>
      <div
        className={`flex min-h-9 flex-wrap items-center gap-2 ${compact ? "w-auto" : "w-full"}`}
        data-testid="mixed-repository-chips"
      >
        {selectionRows}
        {branchLocked ? null : freshBranchToggle}
        {sourceProps.repositoryLocked || sourceActionPlacement === "toolbar" ? null : sourceMenu}
      </div>
      {!sourceProps.repositoryLocked && sourceActionPlacement === "toolbar" && sourceActionTarget
        ? createPortal(sourceMenu, sourceActionTarget)
        : null}
    </>
  );
}

function mobileSourceTitle(
  t: (key: string, options?: { count: number }) => string,
  view: "manage" | "add",
  count: number,
) {
  if (view === "manage") return t("task:repositoriesSelected", { count });
  return t("task:addToWorkspace");
}

function sourceAddLabel(t: (key: string, options?: { count: number }) => string, count: number) {
  return count === 0 ? t("task:addRepositoryFolder") : t("task:add");
}
