"use client";

import { CanvasShareDialog } from "./canvas-share-dialog";
import { CanvasRenameDialog } from "./canvas-rename-dialog";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { IconPencil } from "@tabler/icons-react";
import { CanvasTaskViews } from "./canvas-task-views";
import { CanvasHostFrame } from "./canvas-host-frame";
import { useTranslation } from "react-i18next";
import {
  CanvasDesktopActions,
  CanvasDesktopOverflowActions,
  CanvasDesktopOverflowMenuItems,
  CanvasDesktopPrimaryAction,
  CanvasHostBody,
  CanvasHostDialogs,
  CanvasMobileActionsButton,
  MobileCanvasActions,
  type CanvasHostState,
} from "./canvas-host-components";
import type { WebAppStartupFailureReason } from "@/components/plugins/web-app-startup";
import { canvasDataScope, type Canvas } from "@/lib/api/domains/canvas-api";

type CanvasHostRouteViewProps = {
  canvasId: string;
  embedded: boolean;
  isMobile: boolean;
  canvas: Canvas | null;
  hostCanvases: Canvas[];
  runtimeUrl: string | null;
  state: CanvasHostState;
  error: string | null;
  runtimeFailureReason: WebAppStartupFailureReason | null;
  menuOpen: boolean;
  promotionOpen: boolean;
  workspaceDataOpen: boolean;
  releasesOpen: boolean;
  shareOpen: boolean;
  renameOpen: boolean;
  editing: boolean;
  setMenuOpen: (open: boolean) => void;
  setPromotionOpen: (open: boolean) => void;
  setWorkspaceDataOpen: (open: boolean) => void;
  setReleasesOpen: (open: boolean) => void;
  setShareOpen: (open: boolean) => void;
  setRenameOpen: (open: boolean) => void;
  onEdit: () => void;
  onPromote: () => void;
  onEnableWorkspaceData: () => void;
  onReleases: () => void;
  onShare: () => void;
  onRename: () => void;
  onSelectCanvas: (canvas: Canvas) => void;
  onRuntimeReady: () => void;
  onRuntimeError: (reason: WebAppStartupFailureReason) => void;
  onRetry: () => void;
  onPromotionCompleted: () => void;
  onChanged: () => void;
};

function CanvasHostRouteDialogs({
  canvas,
  promotionOpen,
  setPromotionOpen,
  workspaceDataOpen,
  setWorkspaceDataOpen,
  releasesOpen,
  setReleasesOpen,
  shareOpen,
  setShareOpen,
  renameOpen,
  setRenameOpen,
  onPromotionCompleted,
  onChanged,
}: Pick<
  CanvasHostRouteViewProps,
  | "canvas"
  | "promotionOpen"
  | "setPromotionOpen"
  | "workspaceDataOpen"
  | "setWorkspaceDataOpen"
  | "releasesOpen"
  | "setReleasesOpen"
  | "shareOpen"
  | "setShareOpen"
  | "renameOpen"
  | "setRenameOpen"
  | "onPromotionCompleted"
  | "onChanged"
>) {
  return (
    <>
      <CanvasHostDialogs
        canvas={canvas}
        promotionOpen={promotionOpen}
        onPromotionOpenChange={setPromotionOpen}
        workspaceDataOpen={workspaceDataOpen}
        onWorkspaceDataOpenChange={setWorkspaceDataOpen}
        releasesOpen={releasesOpen}
        onReleasesOpenChange={setReleasesOpen}
        onPromotionCompleted={onPromotionCompleted}
        onChanged={onChanged}
      />
      <CanvasShareDialog canvas={canvas} open={shareOpen} onOpenChange={setShareOpen} />
      <CanvasRenameDialog
        canvas={canvas}
        open={renameOpen}
        onOpenChange={setRenameOpen}
        onRenamed={onChanged}
      />
    </>
  );
}

function CanvasHostRouteBody({
  canvasId,
  title,
  state,
  runtimeUrl,
  error,
  runtimeFailureReason,
  onRuntimeReady,
  onRuntimeError,
  onRetry,
}: Pick<
  CanvasHostRouteViewProps,
  | "canvasId"
  | "runtimeUrl"
  | "state"
  | "error"
  | "runtimeFailureReason"
  | "onRuntimeReady"
  | "onRuntimeError"
  | "onRetry"
> & { title: string }) {
  return (
    <CanvasHostBody
      canvasId={canvasId}
      title={title}
      state={state}
      runtimeUrl={runtimeUrl}
      error={error}
      runtimeFailureReason={runtimeFailureReason}
      onRuntimeReady={onRuntimeReady}
      onRuntimeError={onRuntimeError}
      onRetry={onRetry}
    />
  );
}

function CanvasHostRouteMobileActions({
  canvas,
  menuOpen,
  setMenuOpen,
  onEdit,
  onPromote,
  onEnableWorkspaceData,
  onReleases,
  onShare,
  onRename,
  editing,
  hostCanvases,
  onSelectCanvas,
}: Pick<
  CanvasHostRouteViewProps,
  | "canvas"
  | "menuOpen"
  | "setMenuOpen"
  | "onEdit"
  | "onPromote"
  | "onEnableWorkspaceData"
  | "onReleases"
  | "onShare"
  | "onRename"
  | "editing"
  | "onSelectCanvas"
> & { hostCanvases: Canvas[] }) {
  return (
    <MobileCanvasActions
      canvas={canvas}
      open={menuOpen}
      onOpenChange={setMenuOpen}
      onEdit={onEdit}
      onPromote={onPromote}
      onEnableWorkspaceData={onEnableWorkspaceData}
      onReleases={onReleases}
      onShare={onShare}
      onRename={onRename}
      editing={editing}
      canvases={hostCanvases}
      onSelectCanvas={onSelectCanvas}
    />
  );
}

function createCanvasDesktopActions(canvas: Canvas | null, props: CanvasHostRouteViewProps) {
  if (!canvas) {
    return {
      actions: null,
      overflowActions: null,
      overflowMenuItems: null,
      overflowPrimaryAction: null,
    };
  }

  const actionProps = {
    canvas,
    editing: props.editing,
    onEdit: props.onEdit,
    onPromote: props.onPromote,
    onReleases: props.onReleases,
    onShare: props.onShare,
    onEnableWorkspaceData: props.onEnableWorkspaceData,
  };
  return {
    actions: <CanvasDesktopActions {...actionProps} />,
    overflowActions: <CanvasDesktopOverflowActions {...actionProps} />,
    overflowMenuItems: <CanvasDesktopOverflowMenuItems {...actionProps} omitPrimaryAction />,
    overflowPrimaryAction: <CanvasDesktopPrimaryAction {...actionProps} />,
  };
}

function useCanvasHeaderPresentation(canvas: Canvas | null, isMobile: boolean) {
  const { t } = useTranslation();
  const title = canvas?.title || t("canvases:canvas");
  const dataScopeLabel = canvas
    ? t(
        canvasDataScope(canvas) === "workspace"
          ? "canvases:workspaceDataScope"
          : "canvases:taskDataScope",
      )
    : undefined;
  const mobileTitleSlot =
    isMobile && dataScopeLabel ? (
      <span className="flex min-w-0 items-center gap-1.5">
        <span className="truncate text-sm font-medium">{title}</span>
        <span
          className="max-w-[45%] truncate text-xs font-normal text-muted-foreground"
          data-testid="canvas-data-scope"
        >
          {dataScopeLabel}
        </span>
      </span>
    ) : undefined;
  return { title, dataScopeLabel, mobileTitleSlot };
}

export function CanvasHostRouteView(props: CanvasHostRouteViewProps) {
  const { canvas, isMobile, menuOpen, setMenuOpen } = props;
  const { t } = useTranslation();
  const { title, dataScopeLabel, mobileTitleSlot } = useCanvasHeaderPresentation(canvas, isMobile);
  const desktopActions = createCanvasDesktopActions(canvas, props);
  const renameAction = canvas ? (
    <Button
      variant="ghost"
      size="icon"
      className={controlSizingClassName("icon")}
      aria-label={t("canvases:renameCanvas")}
      title={t("canvases:renameCanvas")}
      onClick={props.onRename}
      data-testid="canvas-rename-action"
    >
      <IconPencil className="size-4" />
    </Button>
  ) : null;
  const taskViews =
    isMobile && !props.embedded && canvas?.scope_kind === "task" && canvas.task_id ? (
      <CanvasTaskViews
        canvas={canvas}
        taskId={canvas.task_id}
        canvases={props.hostCanvases}
        onSelectCanvas={props.onSelectCanvas}
      />
    ) : null;
  const mobileActionsButton = isMobile ? (
    <>
      {taskViews}
      <CanvasMobileActionsButton menuOpen={menuOpen} onOpenActions={() => setMenuOpen(true)} />
    </>
  ) : null;
  const canvasBody = (
    <CanvasHostRouteBody
      canvasId={props.canvasId}
      title={title}
      state={props.state}
      runtimeUrl={props.runtimeUrl}
      error={props.error}
      runtimeFailureReason={props.runtimeFailureReason}
      onRuntimeReady={props.onRuntimeReady}
      onRuntimeError={props.onRuntimeError}
      onRetry={props.onRetry}
    />
  );
  const mobileActions = (
    <CanvasHostRouteMobileActions
      canvas={canvas}
      menuOpen={menuOpen}
      setMenuOpen={setMenuOpen}
      onEdit={props.onEdit}
      onPromote={props.onPromote}
      onEnableWorkspaceData={props.onEnableWorkspaceData}
      onReleases={props.onReleases}
      onShare={props.onShare}
      onRename={props.onRename}
      editing={props.editing}
      hostCanvases={taskViews ? [] : props.hostCanvases}
      onSelectCanvas={props.onSelectCanvas}
    />
  );
  const dialogs = (
    <CanvasHostRouteDialogs
      canvas={canvas}
      promotionOpen={props.promotionOpen}
      setPromotionOpen={props.setPromotionOpen}
      workspaceDataOpen={props.workspaceDataOpen}
      setWorkspaceDataOpen={props.setWorkspaceDataOpen}
      releasesOpen={props.releasesOpen}
      setReleasesOpen={props.setReleasesOpen}
      shareOpen={props.shareOpen}
      setShareOpen={props.setShareOpen}
      renameOpen={props.renameOpen}
      setRenameOpen={props.setRenameOpen}
      onPromotionCompleted={props.onPromotionCompleted}
      onChanged={props.onChanged}
    />
  );

  return (
    <CanvasHostFrame
      embedded={props.embedded}
      isMobile={isMobile}
      title={title}
      mobileTitleSlot={mobileTitleSlot}
      dataScopeLabel={dataScopeLabel}
      menuOpen={menuOpen}
      setMenuOpen={setMenuOpen}
      desktopActions={desktopActions.actions}
      renameAction={renameAction}
      desktopOverflowActions={desktopActions.overflowActions}
      desktopOverflowMenuItems={desktopActions.overflowMenuItems}
      desktopOverflowPrimaryAction={desktopActions.overflowPrimaryAction}
      mobileActionsButton={mobileActionsButton}
      canvasBody={canvasBody}
      mobileActions={mobileActions}
      dialogs={dialogs}
    />
  );
}
