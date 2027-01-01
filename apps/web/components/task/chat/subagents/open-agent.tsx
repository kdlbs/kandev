"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { cn } from "@/lib/utils";
import { AgentDetailPanel } from "./agent-detail-panel";

export type OpenAgentTarget = {
  sessionId: string;
  callId: string;
  title: string;
};

type OpenAgentContextValue = {
  usesDrawer: boolean;
  open: (target: OpenAgentTarget, returnFocus?: HTMLElement | null) => void;
};

const OpenAgentContext = createContext<OpenAgentContextValue | null>(null);

function drawerOpenTargets(stack: OpenAgentTarget[], last: OpenAgentTarget | null) {
  return stack.at(-1) ?? last;
}

function OpenAgentDrawer({
  open,
  target,
  isMobile,
  onBack,
  onClose,
  onClosed,
  onShowInChat,
  onOpenFile,
}: {
  open: boolean;
  target: OpenAgentTarget | null;
  isMobile: boolean;
  onBack: () => void;
  onClose: () => void;
  onClosed: () => void;
  onShowInChat?: (messageId: string) => void;
  onOpenFile?: (path: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <Drawer
      autoFocus
      direction={isMobile ? "bottom" : "right"}
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) onClose();
      }}
    >
      {target && (
        <DrawerContent
          data-testid="subagent-drawer"
          style={{ height: "100dvh", maxHeight: "100dvh", marginTop: 0 }}
          className={cn(
            "h-dvh max-h-dvh gap-0 overflow-hidden p-0 pb-[env(safe-area-inset-bottom)]",
            !isMobile && "data-[vaul-drawer-direction=right]:sm:max-w-xl",
          )}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            onClosed();
          }}
        >
          <DrawerHeader className="sr-only">
            <DrawerTitle>{target.title || t("task:agent")}</DrawerTitle>
            <DrawerDescription>{t("task:agentDetailsDescription")}</DrawerDescription>
          </DrawerHeader>
          <AgentDetailPanel
            key={`${target.sessionId}:${target.callId}`}
            variant="drawer"
            sessionId={target.sessionId}
            callId={target.callId}
            fallbackTitle={target.title}
            onBack={onBack}
            onClose={onClose}
            onShowInChat={onShowInChat}
            onOpenFile={onOpenFile}
          />
        </DrawerContent>
      )}
    </Drawer>
  );
}

type OpenAgentProviderProps = {
  children: ReactNode;
  /** Whether the chat sits in a Dockview workspace that can hold agent tabs. */
  dockviewHosted?: boolean;
  onShowInChat?: (messageId: string) => void;
  onOpenFile?: (path: string) => void;
};

export function OpenAgentProvider({
  children,
  dockviewHosted = true,
  onShowInChat,
  onOpenFile,
}: OpenAgentProviderProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const usesDrawer = isMobile || !isFinePointer || !dockviewHosted;
  const [stack, setStack] = useState<OpenAgentTarget[]>([]);
  const [lastTarget, setLastTarget] = useState<OpenAgentTarget | null>(null);
  const restoreRef = useRef<HTMLElement | null>(null);

  const open = useCallback((target: OpenAgentTarget, returnFocus?: HTMLElement | null) => {
    if (!target.sessionId || !target.callId) return;
    setStack((previous) => {
      if (previous.length === 0) {
        restoreRef.current =
          returnFocus ??
          (document.activeElement instanceof HTMLElement ? document.activeElement : null);
      }
      return [...previous, target];
    });
    setLastTarget(target);
  }, []);

  useEffect(() => {
    if (!usesDrawer) setStack([]);
  }, [usesDrawer]);

  const finishClose = useCallback(() => {
    const target = restoreRef.current;
    restoreRef.current = null;
    setLastTarget(null);
    if (!target) return;
    window.setTimeout(() => {
      if (target.isConnected) target.focus();
    }, 0);
  }, []);

  const handleBack = useCallback(() => {
    if (stack.length <= 1) {
      setStack([]);
      finishClose();
      return;
    }
    setStack((previous) => previous.slice(0, -1));
  }, [finishClose, stack.length]);

  const handleClose = useCallback(() => {
    setStack([]);
    finishClose();
  }, [finishClose]);

  const handleOpenFile = useCallback(
    (path: string) => {
      // The opened file takes over, so focus must not return to the chat row.
      restoreRef.current = null;
      setStack([]);
      onOpenFile?.(path);
    },
    [onOpenFile],
  );

  const contextValue = useMemo(() => ({ open, usesDrawer }), [open, usesDrawer]);
  const top = drawerOpenTargets(stack, lastTarget);

  return (
    <OpenAgentContext.Provider value={contextValue}>
      {children}
      <OpenAgentDrawer
        open={stack.length > 0}
        target={top}
        isMobile={isMobile}
        onBack={handleBack}
        onClose={handleClose}
        onClosed={finishClose}
        onShowInChat={onShowInChat}
        onOpenFile={onOpenFile && handleOpenFile}
      />
    </OpenAgentContext.Provider>
  );
}

/** Whether agents open in a drawer because the chat cannot hold panels. */
export function useAgentsUseDrawer(): boolean {
  return useContext(OpenAgentContext)?.usesDrawer ?? false;
}

export function useOpenAgent() {
  const context = useContext(OpenAgentContext);

  return useCallback(
    (target: OpenAgentTarget, returnFocus?: HTMLElement | null) => {
      if (!target.sessionId || !target.callId) return;
      if (context?.usesDrawer) {
        context.open(target, returnFocus);
        return;
      }
      useDockviewStore.getState().addSubagentPanel?.({
        sessionId: target.sessionId,
        callId: target.callId,
        title: target.title,
      });
    },
    [context],
  );
}
