"use client";

import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { Input } from "@kandev/ui/input";
import { Button } from "@kandev/ui/button";
import type { SidebarView, SidebarViewDraft } from "@/lib/state/slices/ui/sidebar-view-types";
import { useTranslation } from "react-i18next";
import { sidebarViewName } from "@/lib/state/slices/ui/sidebar-view-builtins";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

type HeaderMode = "view" | "rename" | "saveAs";

type HeaderProps = {
  activeView: SidebarView | undefined;
  hasDraft: boolean;
  draftOwner: Pick<SidebarViewDraft, "baseViewId" | "group"> | null;
  canDelete: boolean;
  savePending?: boolean;
  onSaveOverwrite: () => void;
  onSaveAs: (name: string, owner: Pick<SidebarViewDraft, "baseViewId" | "group">) => void;
  onRename: (id: string, name: string) => void;
  onDiscard: () => void;
  onDelete: () => void;
  deleteAnchorRef?: RefObject<HTMLButtonElement | null>;
  deleteDensity?: "compact" | "touch";
  deleteConfirmation?: ReactNode;
  renameRequestedViewId?: string | null;
  onRenameRequestHandled?: (viewId: string) => void;
  draftActionsPlacement?: "inline" | "external";
  saveAsRequestId?: number | null;
  onSaveAsRequestHandled?: (requestId: number) => void;
  onEditingChange?: (editing: boolean) => void;
  extraActions?: ReactNode;
};

function useViewNaming(props: HeaderProps) {
  const [mode, setMode] = useState<HeaderMode>("view");
  const [nameDraft, setNameDraft] = useState("");
  const [editingViewId, setEditingViewId] = useState<string | null>(null);
  const [editingGroup, setEditingGroup] = useState<SidebarViewDraft["group"] | null>(null);
  const activeViewId = props.activeView?.id;
  const activeViewName = props.activeView?.name;

  useEffect(() => {
    props.onEditingChange?.(mode !== "view");
  }, [mode, props.onEditingChange]);

  useEffect(() => {
    if (props.saveAsRequestId == null) return;
    if (props.draftOwner) {
      setEditingViewId(props.draftOwner.baseViewId);
      setEditingGroup(props.draftOwner.group);
      setNameDraft("");
      setMode("saveAs");
    }
    props.onSaveAsRequestHandled?.(props.saveAsRequestId);
  }, [props.onSaveAsRequestHandled, props.saveAsRequestId, props.draftOwner]);

  function enterRename() {
    if (!props.activeView) return;
    setNameDraft(props.activeView.name);
    setEditingViewId(props.activeView.id);
    setMode("rename");
  }
  function enterSaveAs() {
    if (!props.draftOwner) return;
    setEditingViewId(props.draftOwner.baseViewId);
    setEditingGroup(props.draftOwner.group);
    setNameDraft("");
    setMode("saveAs");
  }
  function exit() {
    setMode("view");
    setNameDraft("");
    setEditingViewId(null);
    setEditingGroup(null);
  }
  function submit() {
    if (
      mode === "saveAs" &&
      (props.savePending ||
        !props.draftOwner ||
        props.draftOwner.baseViewId !== editingViewId ||
        props.draftOwner.group !== editingGroup)
    )
      return;
    const trimmed = nameDraft.trim();
    if (!trimmed) return;
    if (mode === "rename" && props.activeView) props.onRename(props.activeView.id, trimmed);
    else if (mode === "saveAs" && props.draftOwner) props.onSaveAs(trimmed, props.draftOwner);
    exit();
  }

  useLayoutEffect(() => {
    const requestedViewId = props.renameRequestedViewId;
    if (!requestedViewId || activeViewId !== requestedViewId || activeViewName === undefined)
      return;
    setNameDraft(activeViewName);
    setEditingViewId(requestedViewId);
    setMode("rename");
    props.onRenameRequestHandled?.(requestedViewId);
  }, [activeViewId, activeViewName, props.onRenameRequestHandled, props.renameRequestedViewId]);

  useLayoutEffect(() => {
    if (mode === "view" || !editingViewId) return;
    const stale =
      mode === "rename"
        ? activeViewId !== editingViewId
        : props.draftOwner?.baseViewId !== editingViewId ||
          props.draftOwner?.group !== editingGroup;
    if (!stale) return;
    setMode("view");
    setNameDraft("");
    setEditingViewId(null);
    setEditingGroup(null);
  }, [
    activeViewId,
    editingViewId,
    editingGroup,
    mode,
    props.draftOwner?.baseViewId,
    props.draftOwner?.group,
  ]);
  return { mode, nameDraft, setNameDraft, enterRename, enterSaveAs, exit, submit };
}

export function ViewHeaderRow(props: HeaderProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const { t } = useTranslation();
  const { mode, nameDraft, setNameDraft, enterRename, enterSaveAs, exit, submit } =
    useViewNaming(props);
  const isEditing = mode !== "view";
  const showActions = !props.hasDraft || props.draftActionsPlacement !== "external";

  if (props.deleteConfirmation && !isMobile) {
    return <div className="min-w-0 p-1">{props.deleteConfirmation}</div>;
  }

  return (
    <>
      <div className="flex items-center justify-between gap-2" data-testid="sidebar-view-header">
        <div className="flex min-w-0 flex-1 items-center gap-2 text-xs">
          <span className="shrink-0 text-muted-foreground">
            {mode === "saveAs" ? t("task:saveAs") : t("task:view")}
          </span>
          {isEditing ? (
            <NameInput
              mode={mode}
              value={nameDraft}
              onChange={setNameDraft}
              onSubmit={submit}
              onCancel={exit}
            />
          ) : (
            <NameDisplay activeView={props.activeView} hasDraft={props.hasDraft} />
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {isEditing ? (
            <EditingActions
              mode={mode}
              canSubmit={!!nameDraft.trim() && !(mode === "saveAs" && props.savePending)}
              onSubmit={submit}
              onCancel={exit}
            />
          ) : (
            showActions && <ViewActions {...props} onRename={enterRename} onSaveAs={enterSaveAs} />
          )}
          {!isEditing && props.extraActions}
        </div>
      </div>
      {isMobile ? props.deleteConfirmation : null}
    </>
  );
}

function NameDisplay({
  activeView,
  hasDraft,
}: {
  activeView: SidebarView | undefined;
  hasDraft: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      <span className="truncate font-medium" data-testid="sidebar-filter-active-view-name">
        {activeView ? sidebarViewName(activeView, t) : t("task:none")}
      </span>
      {hasDraft && (
        <span
          className="h-1.5 w-1.5 rounded-full bg-amber-500"
          data-testid="sidebar-filter-dirty-indicator"
          title={t("common:unsavedChanges")}
        />
      )}
    </>
  );
}

function NameInput({
  mode,
  value,
  onChange,
  onSubmit,
  onCancel,
}: {
  mode: HeaderMode;
  value: string;
  onChange: (v: string) => void;
  onSubmit: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const inputRef = useRef<HTMLInputElement>(null);

  useLayoutEffect(() => {
    inputRef.current?.focus();
    inputRef.current?.select();
  }, []);

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      inputRef.current?.focus();
      inputRef.current?.select();
    });
    return () => cancelAnimationFrame(frame);
  }, []);

  return (
    <Input
      ref={inputRef}
      controlSize="none"
      autoFocus
      aria-label={mode === "rename" ? t("task:viewName") : t("task:newViewName")}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onKeyDown={(e) => {
        if (e.key === "Enter") onSubmit();
        if (e.key === "Escape") onCancel();
      }}
      placeholder={mode === "saveAs" ? t("task:newViewName") : undefined}
      className="h-6 flex-1 text-xs"
      data-testid={mode === "rename" ? "view-rename-input" : "view-save-as-name-input"}
    />
  );
}

function EditingActions({
  mode,
  canSubmit,
  onSubmit,
  onCancel,
}: {
  mode: HeaderMode;
  canSubmit: boolean;
  onSubmit: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        size="sm"
        className="h-6 cursor-pointer text-xs"
        onClick={onSubmit}
        disabled={!canSubmit}
        data-testid={mode === "rename" ? "view-rename-confirm" : "view-save-as-confirm"}
      >
        {mode === "rename" ? t("common:save") : t("task:create")}
      </Button>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className="h-6 cursor-pointer text-xs"
        onClick={onCancel}
      >
        {t("common:cancel")}
      </Button>
    </>
  );
}

function ViewActions({
  activeView,
  hasDraft,
  canDelete,
  savePending = false,
  onSaveOverwrite,
  onSaveAs,
  onRename,
  onDiscard,
  onDelete,
  deleteAnchorRef,
  deleteDensity = "compact",
}: {
  activeView: SidebarView | undefined;
  hasDraft: boolean;
  canDelete: boolean;
  savePending?: boolean;
  onSaveOverwrite: () => void;
  onSaveAs: () => void;
  onRename: () => void;
  onDiscard: () => void;
  onDelete: () => void;
  deleteAnchorRef?: RefObject<HTMLButtonElement | null>;
  deleteDensity?: "compact" | "touch";
}) {
  const { t } = useTranslation();
  const canOverwrite = hasDraft && !!activeView;
  return (
    <>
      {canOverwrite && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-6 cursor-pointer text-xs"
          onClick={onSaveOverwrite}
          data-testid="view-save-button"
          disabled={savePending}
          aria-busy={savePending || undefined}
        >
          {t("common:save")}
        </Button>
      )}
      {hasDraft && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-6 cursor-pointer text-xs"
          onClick={onSaveAs}
          data-testid="view-save-as-button"
          disabled={savePending}
          aria-busy={savePending || undefined}
        >
          {t("task:saveAs2")}
        </Button>
      )}
      {hasDraft && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-6 cursor-pointer text-xs"
          onClick={onDiscard}
          data-testid="view-discard-button"
        >
          {t("task:discard")}
        </Button>
      )}
      {!hasDraft && activeView && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-6 cursor-pointer text-xs"
          onClick={onRename}
          data-testid="view-rename-button"
        >
          {t("task:rename")}
        </Button>
      )}
      {!hasDraft && activeView && canDelete && (
        <Button
          ref={deleteAnchorRef}
          type="button"
          size="sm"
          variant="ghost"
          className={`${deleteDensity === "touch" ? "min-h-11" : "h-6"} cursor-pointer text-xs text-destructive`}
          onClick={onDelete}
          data-testid="view-delete-button"
        >
          {t("task:delete")}
        </Button>
      )}
    </>
  );
}
