"use client";

import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Dialog, DialogContent, DialogTrigger } from "@kandev/ui/dialog";
import { Drawer, DrawerContent, DrawerTrigger } from "@kandev/ui/drawer";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { MCPAttachmentServer } from "@/lib/state/slices/session-runtime/types";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { McpComposerProgress } from "./mcp-composer-progress";
import { BuiltinSessionEvidenceProvider } from "./builtin-session-evidence";
import { builtinEvidence, ExplorerViews, type ExplorerViewsProps } from "./mcp-explorer-views";
import { McpExplorerHeader } from "./mcp-explorer-header";
import type { PolicyExclusion } from "./mcp-explorer-view-model";
import { McpServerList } from "./mcp-server-list";
import { McpStatusTooltip } from "./mcp-status-presentation";
import { McpToolDetail } from "./mcp-tool-detail";
import { McpToolList } from "./mcp-tool-list";
import { useMcpExplorerNavigation } from "./use-mcp-explorer-navigation";

import type { TaskSessionMCPSelection } from "@/hooks/domains/session/use-task-session-mcp-selection";
import { isHandledApiError } from "@/lib/api/client";
import { mcpSelectionInitialView } from "./mcp-selection-presentation";
import { useBuiltinMCPManagement } from "@/hooks/domains/workspace/use-builtin-mcp-management";
import { useBuiltinMCPSession } from "@/hooks/domains/session/use-builtin-mcp-session";
import type { BuiltinMCPPackage } from "@/lib/types/builtin-mcp";

import { providerAwareServers } from "./builtin-provider-binding";

type Navigation = ReturnType<typeof useMcpExplorerNavigation>;

function ToolPages({ navigation, touch }: { navigation: Navigation; touch: boolean }) {
  const { t } = useTranslation();
  if (!navigation.server) {
    return (
      <div className="flex h-full items-center justify-center text-[13px] text-muted-foreground">
        {t("task:mcpNoServers")}
      </div>
    );
  }
  if (navigation.page === "tool" && navigation.tool) {
    return <McpToolDetail tool={navigation.tool} onBack={navigation.backToTools} />;
  }
  return (
    <McpToolList
      server={navigation.server}
      scrollRef={navigation.listScrollRef}
      onSelect={(name) => navigation.selectTool(name)}
      onBack={touch ? navigation.backToServers : undefined}
    />
  );
}

function ExplorerBody({
  servers,
  navigation,
  touch,
}: {
  servers: MCPAttachmentServer[];
  navigation: Navigation;
  touch: boolean;
}) {
  if (touch && navigation.page === "servers") {
    return (
      <div className="h-full min-h-0 overflow-hidden">
        <McpServerList
          servers={servers}
          selectedName={navigation.selectedName}
          onSelect={navigation.selectServer}
        />
      </div>
    );
  }
  if (touch) return <ToolPages navigation={navigation} touch />;
  return (
    <div className="grid h-full min-h-0 grid-cols-[15rem_minmax(0,1fr)] gap-4">
      <div className="min-h-0 overflow-hidden border-r border-border/70 pr-3">
        <McpServerList
          servers={servers}
          selectedName={navigation.selectedName}
          onSelect={navigation.selectServer}
        />
      </div>
      <div className="min-h-0 overflow-hidden pr-1">
        <ToolPages navigation={navigation} touch={false} />
      </div>
    </div>
  );
}

type ExplorerFrameProps = {
  trigger: ReactNode;
  servers: MCPAttachmentServer[];
  open: boolean;
  setOpen: (open: boolean) => void;
  navigation: Navigation;
  views: ExplorerViewsProps;
};
type PhoneLauncherProps = {
  phoneFocusRef?: React.RefObject<HTMLButtonElement | null>;
  phoneLauncher?: (launch: () => void, open: boolean) => ReactNode;
};

function DesktopExplorer({
  onTooltipOpenChange,
  trigger,
  servers,
  open,
  setOpen,
  navigation,
  views,
}: ExplorerFrameProps & {
  onTooltipOpenChange: (open: boolean) => void;
}) {
  const restoringFocus = useRef(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Tooltip onOpenChange={onTooltipOpenChange}>
        <TooltipTrigger
          asChild
          onFocus={(event) => {
            if (restoringFocus.current) event.preventDefault();
          }}
        >
          <DialogTrigger asChild>{trigger}</DialogTrigger>
        </TooltipTrigger>
        <TooltipContent>
          <McpStatusTooltip servers={servers} selectionState={views.selection?.state} />
        </TooltipContent>
      </Tooltip>
      <DialogContent
        onCloseAutoFocus={() => {
          // Radix returns focus to the trigger. Its tooltip would cover the composer.
          restoringFocus.current = true;
          queueMicrotask(() => {
            restoringFocus.current = false;
          });
        }}
        data-testid="mcp-server-explorer"
        enterConfirms={false}
        showCloseButton={false}
        className="grid max-h-[85dvh] min-h-[min(34rem,85dvh)] grid-rows-[auto_minmax(0,1fr)] overflow-hidden sm:max-w-4xl"
      >
        <McpExplorerHeader onClose={() => setOpen(false)} mobile={false} />
        <div className="min-h-0 overflow-hidden text-[13px] leading-5">
          <ExplorerViews {...views} touch={false}>
            <ExplorerBody servers={servers} navigation={navigation} touch={false} />
          </ExplorerViews>
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function McpServerExplorer({
  phoneFocusRef,
  phoneLauncher,
  trigger,
  servers: observedServers,
  exclusions,
  selection,
}: PhoneLauncherProps & {
  trigger: ReactNode;
  servers: MCPAttachmentServer[];
  exclusions: PolicyExclusion[];
  selection?: TaskSessionMCPSelection | null;
}) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const [open, setOpen] = useState(false);
  const [tooltipOpen, setTooltipOpen] = useState(false);
  const [view, setView] = useState<"connections" | "customize">("connections");
  const [query, setQuery] = useState("");
  const { builtin, builtinSession, setBuiltinSelected } = useBuiltinExplorer(
    selection,
    open,
    !touch && tooltipOpen,
  );
  const servers = useMemo(
    () => providerAwareServers(observedServers, builtinSession.view),
    [observedServers, builtinSession.view],
  );
  const handled = isHandledApiError(selection?.error);
  useEffect(() => {
    setOpen(false);
    setQuery("");
    setView("connections");
    setBuiltinSelected(null);
  }, [selection?.contextKey]);
  useEffect(() => {
    if (handled) setOpen(false);
  }, [handled]);
  const changeOpen = (next: boolean) => {
    if (next && handled) return;
    if (next) setView(mcpSelectionInitialView(selection?.state));
    setOpen(next);
  };
  const views = {
    exclusions,
    selection,
    builtin,
    builtinSession: builtinSession.view,
    view,
    onViewChange: setView,
    query,
    onQueryChange: setQuery,
  };
  const navigation = useMcpExplorerNavigation({ servers, open, touch });
  const frame = { trigger, open, servers, navigation, views, setOpen: changeOpen };
  const content = !touch ? (
    <DesktopExplorer {...frame} onTooltipOpenChange={setTooltipOpen} />
  ) : (
    <TouchExplorer
      {...frame}
      isMobile={isMobile}
      phoneLauncher={phoneLauncher}
      phoneFocusRef={phoneFocusRef}
    />
  );
  return (
    <BuiltinSessionEvidenceProvider value={builtinEvidence(builtin, builtinSession.view, setView)}>
      <McpComposerProgress
        owner={builtinSession.owner}
        sessionId={selection?.sessionId}
        view={builtinSession.view}
        saving={!!builtin?.editor.dirty && builtin.editor.pending}
        saveFailed={!!builtin?.editor.dirty && !!builtin.editor.error}
        awaitingReceipt={builtinSession.awaitingReceipt}
        onOpen={(customize) => {
          if (handled) return;
          setView(customize ? "customize" : "connections");
          setOpen(true);
        }}
      >
        {content}
      </McpComposerProgress>
    </BuiltinSessionEvidenceProvider>
  );
}

function useBuiltinExplorer(
  selection: TaskSessionMCPSelection | null | undefined,
  open: boolean,
  tooltipOpen: boolean,
) {
  const { taskId = null, sessionId = null, workspaceId } = selection ?? {};
  const builtinEditor = useBuiltinMCPManagement("tasks", taskId, workspaceId ?? "", open);
  const [receipt, setReceipt] = useState<{ owner: string }>();
  const owner = JSON.stringify([builtinEditor.key, sessionId]);
  const saved = receipt?.owner === owner ? receipt : undefined;
  const follow = saved || builtinEditor.view?.preferences?.revision;
  const builtinSession = useBuiltinMCPSession(
    taskId,
    sessionId,
    workspaceId ?? "",
    open || tooltipOpen || (follow ? "background" : false),
    saved,
  );
  const [builtinSelected, setBuiltinSelected] = useState<BuiltinMCPPackage | null>(null);
  const builtin = taskId
    ? {
        editor: builtinEditor,
        selected: builtinSelected,
        select: setBuiltinSelected,
        onSaved: () => setReceipt({ owner }),
        refresh: () => void builtinSession.refresh(),
      }
    : undefined;
  return { builtin, builtinSession, setBuiltinSelected };
}

function TouchExplorer({
  phoneLauncher,
  phoneFocusRef,
  trigger,
  open,
  isMobile,
  views,
  servers,
  navigation,
  setOpen,
}: ExplorerFrameProps & PhoneLauncherProps & { isMobile: boolean }) {
  return (
    <>
      {phoneLauncher?.(() => setOpen(true), open)}
      <Drawer open={open} onOpenChange={setOpen}>
        {trigger && <DrawerTrigger asChild>{trigger}</DrawerTrigger>}
        <DrawerContent
          onCloseAutoFocus={
            phoneFocusRef
              ? (event) => {
                  event.preventDefault();
                  phoneFocusRef.current?.focus({ preventScroll: true });
                }
              : undefined
          }
          data-testid="mcp-server-explorer"
          className={cn(
            "flex flex-col overflow-hidden pb-[env(safe-area-inset-bottom)]",
            isMobile ? "h-[100dvh] !max-h-[100dvh]" : "h-[80dvh] !max-h-[80dvh]",
          )}
        >
          <McpExplorerHeader onClose={() => setOpen(false)} mobile />
          <div className="min-h-0 flex-1 overflow-hidden px-4 pb-4 text-[13px] leading-5">
            <ExplorerViews {...views} touch>
              <ExplorerBody servers={servers} navigation={navigation} touch />
            </ExplorerViews>
          </div>
        </DrawerContent>
      </Drawer>
    </>
  );
}
