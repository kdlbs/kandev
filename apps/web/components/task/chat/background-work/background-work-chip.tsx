"use client";

import { useLayoutEffect, useRef, useState } from "react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { BackgroundWorkMobileSurface } from "./background-work-mobile-surface";
import { RunningWorkSummary } from "./background-work-summary";

type BackgroundWorkChipProps = {
  sessionId: string | null;
  detailActive?: boolean;
  onRequestComposerFocus?: () => void;
};

export function BackgroundWorkChip(props: BackgroundWorkChipProps) {
  return <SessionBackgroundWork key={props.sessionId} {...props} />;
}

function SessionBackgroundWork({
  sessionId,
  detailActive = true,
  onRequestComposerFocus,
}: BackgroundWorkChipProps) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const work = useBackgroundWork(sessionId, { detailActive });
  const count = work.runningWorkloads.length;
  const [expanded, setExpanded] = useState(false);
  const [inspection, setInspection] = useState<{ workId?: string } | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const ownsFocus = useRef(false);
  const restore = useRef<HTMLElement | null>(null);
  const focusTrigger = useRef(false);

  useLayoutEffect(() => {
    if (!count) {
      setExpanded(false);
      if (ownsFocus.current && !inspection) onRequestComposerFocus?.();
      ownsFocus.current = false;
    }
    if (focusTrigger.current) {
      trigger.current?.focus();
      focusTrigger.current = false;
    }
  }, [count, expanded, inspection, onRequestComposerFocus]);

  const close = () => {
    focusTrigger.current = true;
    setExpanded(false);
  };
  const inspect = (workId?: string, title?: string) => {
    if (isMobile || !isFinePointer) {
      restore.current = document.activeElement as HTMLElement;
      setInspection({ workId });
      return;
    }
    setExpanded(false);
    useDockviewStore.getState().addBackgroundWorkPanel?.({
      sessionId: sessionId ?? undefined,
      workId,
      title,
      inCenter: true,
    });
  };
  const focusProps = {
    onFocus: () => {
      ownsFocus.current = true;
    },
    onBlur: () => {
      ownsFocus.current = false;
    },
  };
  return (
    <>
      {count > 0 &&
        (expanded ? (
          <RunningWorkSummary
            workloads={work.runningWorkloads}
            onOpenWorkload={inspect}
            onOpenAll={() => inspect()}
            onClose={close}
            {...focusProps}
          />
        ) : (
          <button
            ref={trigger}
            type="button"
            data-testid="background-work-chip"
            aria-label={t("task:backgroundJobs", { count })}
            aria-expanded={false}
            onClick={() => setExpanded(true)}
            {...focusProps}
            className="inline-flex h-7 min-w-0 max-w-full cursor-pointer items-center gap-1.5 rounded-full border border-foreground/20 px-3 text-xs text-foreground hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <span className="truncate">{t("task:backgroundPill")}</span>{" "}
            <span className="text-muted-foreground tabular-nums">{count}</span>
          </button>
        ))}
      {inspection && (
        <InspectionDrawer
          sessionId={sessionId}
          work={work}
          initialWorkId={inspection.workId}
          onClose={() => setInspection(null)}
          onReturnFocus={() => {
            if (restore.current?.isConnected) restore.current.focus();
            else onRequestComposerFocus?.();
          }}
        />
      )}
    </>
  );
}

function InspectionDrawer({
  sessionId,
  work,
  initialWorkId,
  onClose,
  onReturnFocus,
}: {
  sessionId: string | null;
  work: ReturnType<typeof useBackgroundWork>;
  initialWorkId?: string;
  onClose: () => void;
  onReturnFocus: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Drawer
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DrawerContent
        data-testid="background-work-drawer-content"
        style={{ height: "100dvh", maxHeight: "100dvh", marginTop: 0 }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onReturnFocus();
        }}
      >
        <DrawerHeader className="sr-only">
          <DrawerTitle>{t("task:backgroundWorkOverview")}</DrawerTitle>
          <DrawerDescription>{t("task:backgroundWorkDetailsDescription")}</DrawerDescription>
        </DrawerHeader>
        <BackgroundWorkMobileSurface
          sessionId={sessionId}
          workloads={work.workloads}
          isLoading={work.isLoading || work.isInitialLoading}
          loadError={work.loadError}
          onRetry={work.fetchWorkloads}
          onAction={work.executeAction}
          initialWorkId={initialWorkId}
          onClose={onClose}
        />
      </DrawerContent>
    </Drawer>
  );
}
